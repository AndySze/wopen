package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type targetKind int

const (
	kindFile targetKind = iota
	kindDir
	kindURL
)

// targetInfo is a resolved command-line target: either an absolute local path
// or a normalised URL.
type targetInfo struct {
	kind targetKind
	path string
}

type actionKind int

const (
	actShell  actionKind = iota // ShellExecuteW(verb, file, params, show)
	actReveal                   // explorer.exe /select,<file>
)

// action is one launch operation. Building actions is kept separate from
// executing them so --dry-run and unit tests can inspect the plan.
type action struct {
	kind   actionKind
	verb   string
	file   string
	params string
	show   int
	label  string // human-readable description, also used by --dry-run
}

// step is either a prepared action or an error for one target. Steps keep the
// order of the command line so output stays predictable.
type step struct {
	act *action
	err error
}

type appResolver func(name, cwd, home string) (string, error)

func quote(s string) string { return `"` + s + `"` }

// expandTilde expands a leading "~", "~/" or "~\". Unlike shells it does not
// expand "~user".
func expandTilde(p, home string) string {
	if home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, `~\`) || strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// resolvePath turns a user-supplied path into a clean absolute path relative
// to cwd, expanding a leading tilde.
func resolvePath(p, cwd, home string) string {
	p = expandTilde(p, home)
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(cwd, p)
}

// classifyTarget decides what a single command-line argument refers to.
// Order of precedence: forced URL (-u) > existing local path > URL-like string
// > error.
func classifyTarget(arg string, o options, cwd, home string) (targetInfo, error) {
	if arg == "" {
		return targetInfo{}, errors.New(tr("target must not be empty", "目标不能为空"))
	}
	if o.forceURL {
		u := normalizeURL(arg)
		if u == "https://" || u == "http://" {
			return targetInfo{}, fmt.Errorf(tr("%s is not a valid URL", "%s 不是有效的网址"), quote(arg))
		}
		return targetInfo{kind: kindURL, path: u}, nil
	}

	p := resolvePath(arg, cwd, home)
	fi, statErr := os.Stat(p)
	if statErr == nil {
		if fi.IsDir() {
			return targetInfo{kind: kindDir, path: p}, nil
		}
		return targetInfo{kind: kindFile, path: p}, nil
	}

	// A URL is never an existing path, so URL detection is only consulted now.
	// This is also what makes "open https://x.com/?a=1" work even though the
	// string is not a valid Windows file name.
	if u, ok := detectURL(arg); ok {
		return targetInfo{kind: kindURL, path: u}, nil
	}
	if errors.Is(statErr, fs.ErrNotExist) {
		return targetInfo{}, fmt.Errorf(tr("%s: no such file or directory", "%s: 文件或目录不存在"), arg)
	}
	return targetInfo{}, fmt.Errorf(tr("%s: cannot access: %v", "%s: 无法访问: %v"), arg, statErr)
}

// buildPlan converts parsed options and targets into the list of actions to
// run. Invalid targets become error steps without preventing other targets
// from being opened.
func buildPlan(o options, targets []string, cwd, home string, resolveAppFn appResolver) []step {
	show := swShowNormal
	if o.background {
		show = swShowNoActivate
	}
	switch {
	case o.appSet:
		return planWithApp(o, targets, cwd, home, show, resolveAppFn)
	case o.reveal:
		return planReveal(o, targets, cwd, home)
	case o.edit:
		return planEdit(o, targets, cwd, home, show)
	default:
		return planDefault(o, targets, cwd, home, show)
	}
}

// planDefault implements plain "open <target>": ShellExecuteW "open" lets
// Windows pick the handler: Explorer for directories, the default associated
// program for files, and the default browser for URLs.
func planDefault(o options, targets []string, cwd, home string, show int) []step {
	steps := make([]step, 0, len(targets))
	for _, arg := range targets {
		ti, err := classifyTarget(arg, o, cwd, home)
		if err != nil {
			steps = append(steps, step{err: err})
			continue
		}
		a := action{kind: actShell, verb: "open", file: ti.path, show: show}
		switch ti.kind {
		case kindURL:
			a.label = tr("open "+ti.path+" in default browser", "默认浏览器打开 "+ti.path)
		case kindDir:
			a.label = tr("open directory "+quote(ti.path), "打开目录 "+quote(ti.path))
		default:
			a.label = tr("open "+quote(ti.path)+" with default program", "用默认程序打开 "+quote(ti.path))
		}
		steps = append(steps, step{act: &a})
	}
	return steps
}

// planReveal implements -R: select each target in File Explorer.
func planReveal(o options, targets []string, cwd, home string) []step {
	steps := make([]step, 0, len(targets))
	for _, arg := range targets {
		ti, err := classifyTarget(arg, o, cwd, home)
		if err != nil {
			steps = append(steps, step{err: err})
			continue
		}
		if ti.kind == kindURL {
			steps = append(steps, step{err: fmt.Errorf(tr("%s: -R/--reveal only works with local files and directories, not URLs (%s)", "%s: -R/--reveal 只能用于本地文件或目录，不能用于网址 %s"), arg, ti.path)})
			continue
		}
		steps = append(steps, step{act: &action{
			kind:  actReveal,
			file:  ti.path,
			label: tr("reveal "+quote(ti.path)+" in File Explorer", "在资源管理器中定位 "+quote(ti.path)),
		}})
	}
	return steps
}

// planEdit implements -e: open each file in Notepad. One action per file is
// used because the classic notepad.exe reliably handles only one argument.
func planEdit(o options, targets []string, cwd, home string, show int) []step {
	editor, err := notepadPath()
	if err != nil {
		return []step{{err: err}}
	}
	steps := make([]step, 0, len(targets))
	for _, arg := range targets {
		ti, err := classifyTarget(arg, o, cwd, home)
		if err != nil {
			steps = append(steps, step{err: err})
			continue
		}
		switch ti.kind {
		case kindURL:
			steps = append(steps, step{err: fmt.Errorf(tr("%s: -e/--edit only works with local files, not URLs (%s)", "%s: -e/--edit 只能用于本地文件，不能用于网址 %s"), arg, ti.path)})
		case kindDir:
			steps = append(steps, step{err: fmt.Errorf(tr("%s: -e/--edit only works with files, not directories", "%s: -e/--edit 只能用于文件，不能用于目录"), arg)})
		default:
			steps = append(steps, step{act: &action{
				kind:   actShell,
				verb:   "open",
				file:   editor,
				params: syscall.EscapeArg(ti.path),
				show:   show,
				label:  tr("open "+quote(ti.path)+" in Notepad", "用记事本打开 "+quote(ti.path)),
			}})
		}
	}
	return steps
}

// planWithApp implements -a: launch the resolved application once, passing
// every resolved target as an argument. Without targets the application is
// simply started.
func planWithApp(o options, targets []string, cwd, home string, show int, resolveAppFn appResolver) []step {
	exe, err := resolveAppFn(o.app, cwd, home)
	if err != nil {
		return []step{{err: err}}
	}
	if len(targets) == 0 {
		return []step{{act: &action{
			kind:  actShell,
			verb:  "open",
			file:  exe,
			show:  show,
			label: tr("launch "+quote(exe), "启动应用 "+quote(exe)),
		}}}
	}

	var steps []step
	var params, shown []string
	for _, arg := range targets {
		ti, err := classifyTarget(arg, o, cwd, home)
		if err != nil {
			steps = append(steps, step{err: err})
			continue
		}
		params = append(params, syscall.EscapeArg(ti.path))
		shown = append(shown, quote(ti.path))
	}
	if len(params) > 0 {
		steps = append(steps, step{act: &action{
			kind:   actShell,
			verb:   "open",
			file:   exe,
			params: strings.Join(params, " "),
			show:   show,
			label:  tr("launch "+quote(exe)+" "+strings.Join(shown, " "), "启动应用 "+quote(exe)+" "+strings.Join(shown, " ")),
		}})
	}
	return steps
}
