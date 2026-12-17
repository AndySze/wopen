package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unsafe"
)

// Window show states passed to ShellExecuteW.
const (
	swShowNormal     = 1 // SW_SHOWNORMAL
	swShowNoActivate = 4 // SW_SHOWNOACTIVATE: open in the background (-b)
)

// Registry constants (declared locally so the code does not depend on which
// of them the syscall package happens to re-export).
const (
	hkeyCurrentUser  = syscall.Handle(0x80000001)
	hkeyLocalMachine = syscall.Handle(0x80000002)
	keyRead          = 0x20019
	regSZ            = 1
	regExpandSZ      = 2
	errMoreData      = syscall.Errno(234)
)

var (
	shell32          = syscall.NewLazyDLL("shell32.dll")
	procShellExecute = shell32.NewProc("ShellExecuteW")

	ole32              = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx = ole32.NewProc("CoInitializeEx")
	procCoUninitialize = ole32.NewProc("CoUninitialize")
)

// initCOM initialises COM as an STA for the current thread, which ShellExecute
// recommends because some shell extensions and file-association handlers need
// it. The returned function releases the initialisation.
func initCOM() func() {
	const (
		coinitApartmentThreaded = 0x2
		coinitDisableOLE1DDE    = 0x4
	)
	r, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOLE1DDE)
	if r == 0 || r == 1 { // S_OK or S_FALSE (already initialised; still needs uninit)
		return func() { procCoUninitialize.Call() }
	}
	return func() {}
}

// shellExecute asks the Windows shell to perform verb on file. It never goes
// through cmd.exe, so spaces, quotes, "&" and other shell metacharacters in
// paths and URLs are passed through literally and cannot be injected.
func shellExecute(verb, file, params string, show int) error {
	verbPtr, err := syscall.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	filePtr, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	var paramsPtr *uint16
	if params != "" {
		paramsPtr, err = syscall.UTF16PtrFromString(params)
		if err != nil {
			return err
		}
	}
	r, _, _ := procShellExecute.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		uintptr(unsafe.Pointer(paramsPtr)),
		0,
		uintptr(show),
	)
	if r <= 32 {
		return fmt.Errorf(tr("%s (ShellExecute error code %d)", "%s (ShellExecute 错误码 %d)"), shellExecuteErrorText(r), r)
	}
	return nil
}

func shellExecuteErrorText(code uintptr) string {
	switch code {
	case 0, 8:
		return tr("out of memory", "内存不足")
	case 2:
		return tr("file not found", "找不到指定的文件")
	case 3:
		return tr("path not found", "找不到指定的路径")
	case 5:
		return tr("access denied", "拒绝访问")
	case 26:
		return tr("sharing violation", "共享冲突")
	case 27:
		return tr("incomplete file association", "文件关联不完整")
	case 28:
		return tr("DDE wait timeout", "DDE 等待超时")
	case 29:
		return tr("DDE transaction failed", "DDE 事务失败")
	case 30:
		return tr("DDE transaction busy", "DDE 事务繁忙")
	case 31:
		return tr("no program is associated with this file type", "没有为该文件类型关联任何程序")
	case 32:
		return tr("required DLL not found", "找不到所需的 DLL")
	default:
		return tr("launch failed", "启动失败")
	}
}

func executeAction(a *action) error {
	switch a.kind {
	case actShell:
		return shellExecute(a.verb, a.file, a.params, a.show)
	case actReveal:
		return revealInExplorer(a.file)
	default:
		return errors.New(tr("unknown action", "未知操作"))
	}
}

// revealInExplorer opens File Explorer with parent directory shown and path
// selected. explorer.exe's /select, switch has its own quoting rules, so the
// command line is passed verbatim instead of relying on Go's argument quoting.
func revealInExplorer(path string) error {
	exe, err := explorerPath()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: quote(exe) + ` /select,` + quote(path),
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func explorerPath() (string, error) {
	if p, err := exec.LookPath("explorer.exe"); err == nil {
		if abs, aerr := filepath.Abs(p); aerr == nil {
			return abs, nil
		}
		return p, nil
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	p := filepath.Join(root, "explorer.exe")
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	return "", errors.New(tr("explorer.exe not found", "找不到 explorer.exe"))
}

func notepadPath() (string, error) {
	if p, err := exec.LookPath("notepad.exe"); err == nil {
		if abs, aerr := filepath.Abs(p); aerr == nil {
			return abs, nil
		}
		return p, nil
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	p := filepath.Join(root, "System32", "notepad.exe")
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	return "", errors.New(tr("notepad.exe not found", "找不到 notepad.exe"))
}

// resolveApp resolves -a/--app to the path of an executable.
//
// Resolution order:
//  1. explicit path (absolute, relative, or containing a separator, or a file
//     present in the current directory);
//  2. the "App Paths" registry keys that installers use to register GUI apps
//     (so "code", "chrome", "msedge", "wt" work without being on PATH);
//  3. the PATH environment variable.
func resolveApp(name, cwd, home string) (string, error) {
	orig := strings.TrimSpace(name)
	if orig == "" {
		return "", errors.New(tr("application name must not be empty", "应用名称不能为空"))
	}
	name = strings.TrimSpace(expandEnv(orig))
	name = expandTilde(name, home)

	looksLikePath := strings.ContainsAny(name, `/\`) ||
		filepath.IsAbs(name) ||
		filepath.VolumeName(name) != "" ||
		name == "." || name == ".."
	if looksLikePath {
		p := name
		if !filepath.IsAbs(p) {
			p = filepath.Join(cwd, p)
		}
		p = filepath.Clean(p)
		fi, err := os.Stat(p)
		if err != nil || fi.IsDir() {
			return "", fmt.Errorf(tr("application not found: %s", "找不到应用程序 %s"), quote(orig))
		}
		return p, nil
	}

	// A file in the current directory, e.g. "open -a myapp.exe file".
	local := filepath.Join(cwd, name)
	if fi, err := os.Stat(local); err == nil && !fi.IsDir() {
		return local, nil
	}

	if p := lookupAppPaths(name); p != "" {
		return p, nil
	}
	if p, err := exec.LookPath(name); err == nil {
		if abs, aerr := filepath.Abs(p); aerr == nil {
			p = abs
		}
		return filepath.Clean(p), nil
	}
	return "", fmt.Errorf(tr("application not found: %s (try a full path, or a registered app name such as chrome, msedge, notepad, explorer, wps)", "找不到应用程序 %s（可尝试完整路径，或已注册的应用名，如 chrome、msedge、notepad、explorer、wps）"), quote(orig))
}

var pctEnvRe = regexp.MustCompile(`%([^%]+)%`)

// expandEnv expands both Unix-style ($VAR, ${VAR}) and Windows-style
// (%VAR%) environment variable references. Unknown references are left as-is.
func expandEnv(s string) string {
	s = os.ExpandEnv(s)
	if !strings.Contains(s, "%") {
		return s
	}
	return pctEnvRe.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := os.LookupEnv(m[1 : len(m)-1]); ok {
			return v
		}
		return m
	})
}

// lookupAppPaths searches HKCU/HKLM App Paths for name. Both "name" and
// "name.exe" (or the name without ".exe") are tried because some installers
// register only one spelling.
func lookupAppPaths(name string) string {
	candidates := []string{name}
	if strings.HasSuffix(strings.ToLower(name), ".exe") {
		candidates = append(candidates, name[:len(name)-len(".exe")])
	} else {
		candidates = append(candidates, name+".exe")
	}

	const (
		appPathsKey  = `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`
		appPathsKey2 = `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\App Paths\`
	)
	roots := []struct {
		h      syscall.Handle
		prefix string
	}{
		{hkeyCurrentUser, appPathsKey},
		{hkeyLocalMachine, appPathsKey},
		{hkeyLocalMachine, appPathsKey2},
	}
	for _, root := range roots {
		for _, key := range candidates {
			if key == "" {
				continue
			}
			raw, ok := readRegDefaultString(root.h, root.prefix+key)
			if !ok {
				continue
			}
			p := strings.TrimSpace(raw)
			p = strings.TrimSpace(strings.Trim(p, `"`))
			p = strings.TrimSpace(expandEnv(p))
			if p == "" || !filepath.IsAbs(p) {
				continue
			}
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return filepath.Clean(p)
			}
		}
	}
	return ""
}

// readRegDefaultString reads the default (unnamed) string value of subkey.
func readRegDefaultString(root syscall.Handle, subkey string) (string, bool) {
	path, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return "", false
	}
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(root, path, 0, keyRead, &h); err != nil {
		return "", false
	}
	defer syscall.RegCloseKey(h)

	buf := make([]byte, 1024)
	for {
		var typ uint32
		n := uint32(len(buf))
		err := syscall.RegQueryValueEx(h, nil, nil, &typ, &buf[0], &n)
		if err == errMoreData {
			if n > 1<<20 { // sanity limit
				return "", false
			}
			buf = make([]byte, n+2)
			continue
		}
		if err != nil || n == 0 {
			return "", false
		}
		if typ != regSZ && typ != regExpandSZ {
			return "", false
		}
		u16 := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[0])), len(buf)/2)
		return syscall.UTF16ToString(u16), true
	}
}
