package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func mustWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}

func TestResolvePath(t *testing.T) {
	cwd := `D:\work\proj`
	home := `C:\Users\me`
	cases := map[string]string{
		".":               filepath.Clean(cwd),
		"..":              filepath.Clean(filepath.Join(cwd, "..")),
		`sub\a.txt`:       filepath.Join(cwd, `sub\a.txt`),
		"~/a.txt":         filepath.Join(home, "a.txt"),
		`~\a.txt`:         filepath.Join(home, "a.txt"),
		"~":               home,
		"~other":          filepath.Join(cwd, "~other"),
		`D:\abs\a.txt`:    `D:\abs\a.txt`,
		`D:\abs\..\b.txt`: `D:\b.txt`,
	}
	for in, want := range cases {
		if got := resolvePath(in, cwd, home); got != want {
			t.Errorf("resolvePath(%q) = %q, want %q", in, got, want)
		}
	}
	if got := resolvePath("~", `D:\work`, ""); got != `D:\work\~` {
		t.Errorf("resolvePath with empty home = %q", got)
	}
}

func TestClassifyTarget(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	mustMkdir(t, home)
	mustWrite(t, filepath.Join(dir, "test.pdf"))
	mustWrite(t, filepath.Join(dir, "test.jpg"))
	mustWrite(t, filepath.Join(dir, "baidu.com")) // a real file whose name looks like a URL
	mustWrite(t, filepath.Join(home, "note.txt"))
	mustMkdir(t, filepath.Join(dir, "sub"))

	tests := []struct {
		name     string
		arg      string
		opts     options
		wantKind targetKind
		wantPath string
		wantErr  string // substring; "" means no error
	}{
		{name: "dot is dir", arg: ".", wantKind: kindDir, wantPath: dir},
		{name: "existing pdf", arg: "test.pdf", wantKind: kindFile, wantPath: filepath.Join(dir, "test.pdf")},
		{name: "existing jpg", arg: "test.jpg", wantKind: kindFile, wantPath: filepath.Join(dir, "test.jpg")},
		{name: "sub dir", arg: "sub", wantKind: kindDir, wantPath: filepath.Join(dir, "sub")},
		{name: "bare url", arg: "baidu.com/x?y=1", wantKind: kindURL, wantPath: "https://baidu.com/x?y=1"},
		{name: "existing file wins over url", arg: "baidu.com", wantKind: kindFile, wantPath: filepath.Join(dir, "baidu.com")},
		{name: "explicit url", arg: "https://example.com/a?b=1", wantKind: kindURL, wantPath: "https://example.com/a?b=1"},
		{name: "localhost", arg: "localhost:3000", wantKind: kindURL, wantPath: "http://localhost:3000"},
		{name: "tilde file", arg: "~/note.txt", wantKind: kindFile, wantPath: filepath.Join(home, "note.txt")},
		{name: "tilde backslash", arg: `~\note.txt`, wantKind: kindFile, wantPath: filepath.Join(home, "note.txt")},
		{name: "forced url on existing file", arg: "test.pdf", opts: options{forceURL: true}, wantKind: kindURL, wantPath: "https://test.pdf"},
		{name: "forced url keeps scheme", arg: "https://x.com", opts: options{forceURL: true}, wantKind: kindURL, wantPath: "https://x.com"},
		{name: "forced url blank", arg: "  ", opts: options{forceURL: true}, wantErr: "不是有效的网址"},
		{name: "empty target", arg: "", wantErr: "目标不能为空"},
		{name: "missing pdf", arg: "missing.pdf", wantErr: "文件或目录不存在"},
		{name: "missing plain word", arg: "nosuchfile", wantErr: "文件或目录不存在"},
		{name: "missing with space", arg: "my file.pdf", wantErr: "文件或目录不存在"},
		{name: "missing md file", arg: "notes.md", wantErr: "文件或目录不存在"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := classifyTarget(tc.arg, tc.opts, dir, home)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("classifyTarget(%q) error = %v, want substring %q", tc.arg, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("classifyTarget(%q) unexpected error: %v", tc.arg, err)
			}
			if got.kind != tc.wantKind || got.path != tc.wantPath {
				t.Errorf("classifyTarget(%q) = {%v %q}, want {%v %q}", tc.arg, got.kind, got.path, tc.wantKind, tc.wantPath)
			}
		})
	}

	if _, err := classifyTarget("bad?.txt", options{}, dir, home); err == nil {
		t.Errorf("classifyTarget with invalid file name characters should fail")
	}
}

// planFixture creates a temp working directory with a few files and returns
// (dir, home).
func planFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	mustMkdir(t, home)
	mustWrite(t, filepath.Join(dir, "test.pdf"))
	mustWrite(t, filepath.Join(dir, "test.jpg"))
	mustWrite(t, filepath.Join(dir, "hello world.txt"))
	mustMkdir(t, filepath.Join(dir, "sub"))
	return dir, home
}

func TestPlanDefault(t *testing.T) {
	dir, home := planFixture(t)
	pdf := filepath.Join(dir, "test.pdf")
	jpg := filepath.Join(dir, "test.jpg")

	steps := buildPlan(options{}, []string{"test.pdf", "test.jpg", "baidu.com", ".", "missing.txt", "notes.md"}, dir, home, nil)
	if len(steps) != 6 {
		t.Fatalf("got %d steps, want 6", len(steps))
	}

	checkShell := func(i int, file, label, params string) {
		t.Helper()
		st := steps[i]
		if st.err != nil || st.act == nil {
			t.Fatalf("step %d: want action, got err=%v", i, st.err)
		}
		a := st.act
		if a.kind != actShell || a.verb != "open" || a.file != file || a.params != params || a.show != swShowNormal {
			t.Errorf("step %d: action = %+v, want shell open %q params %q show normal", i, a, file, params)
		}
		if a.label != label {
			t.Errorf("step %d: label = %q, want %q", i, a.label, label)
		}
	}
	checkShell(0, pdf, `用默认程序打开 "`+pdf+`"`, "")
	checkShell(1, jpg, `用默认程序打开 "`+jpg+`"`, "")
	checkShell(2, "https://baidu.com", "默认浏览器打开 https://baidu.com", "")
	checkShell(3, dir, `打开目录 "`+dir+`"`, "")

	if steps[4].err == nil || !strings.Contains(steps[4].err.Error(), "missing.txt") || !strings.Contains(steps[4].err.Error(), "文件或目录不存在") {
		t.Errorf("step 4 error = %v, want missing.txt not found", steps[4].err)
	}
	if steps[5].err == nil || !strings.Contains(steps[5].err.Error(), "notes.md") {
		t.Errorf("step 5 error = %v, want notes.md not found", steps[5].err)
	}

	bg := buildPlan(options{background: true}, []string{"test.pdf"}, dir, home, nil)
	if bg[0].act == nil || bg[0].act.show != swShowNoActivate {
		t.Errorf("background plan show = %+v, want swShowNoActivate", bg[0])
	}
}

func TestPlanReveal(t *testing.T) {
	dir, home := planFixture(t)
	pdf := filepath.Join(dir, "test.pdf")
	sub := filepath.Join(dir, "sub")

	steps := buildPlan(options{reveal: true}, []string{"test.pdf", "baidu.com", "sub", "missing.txt"}, dir, home, nil)
	if len(steps) != 4 {
		t.Fatalf("got %d steps, want 4", len(steps))
	}
	if a := steps[0].act; a == nil || a.kind != actReveal || a.file != pdf || a.label != `在资源管理器中定位 "`+pdf+`"` {
		t.Errorf("step 0 = %+v, want reveal of test.pdf", steps[0])
	}
	if steps[1].err == nil || !strings.Contains(steps[1].err.Error(), "-R/--reveal") || !strings.Contains(steps[1].err.Error(), "https://baidu.com") {
		t.Errorf("step 1 error = %v, want reveal-rejects-URL error", steps[1].err)
	}
	if a := steps[2].act; a == nil || a.kind != actReveal || a.file != sub {
		t.Errorf("step 2 = %+v, want reveal of sub", steps[2])
	}
	if steps[3].err == nil || !strings.Contains(steps[3].err.Error(), "文件或目录不存在") {
		t.Errorf("step 3 error = %v, want not-found error", steps[3].err)
	}
}

func TestPlanEdit(t *testing.T) {
	editor, err := notepadPath()
	if err != nil {
		t.Skipf("notepad.exe not available: %v", err)
	}
	dir, home := planFixture(t)
	pdf := filepath.Join(dir, "test.pdf")
	txt := filepath.Join(dir, "hello world.txt")

	steps := buildPlan(options{edit: true}, []string{"test.pdf", "hello world.txt", "baidu.com", "sub", "missing.txt"}, dir, home, nil)
	if len(steps) != 5 {
		t.Fatalf("got %d steps, want 5", len(steps))
	}
	if a := steps[0].act; a == nil || a.kind != actShell || a.verb != "open" || a.file != editor || a.params != syscall.EscapeArg(pdf) || a.label != `用记事本打开 "`+pdf+`"` {
		t.Errorf("step 0 = %+v, want notepad with escaped pdf path", steps[0])
	}
	if a := steps[1].act; a == nil || a.file != editor || a.params != syscall.EscapeArg(txt) || a.label != `用记事本打开 "`+txt+`"` {
		t.Errorf("step 1 = %+v, want notepad with escaped txt path", steps[1])
	}
	if !strings.Contains(steps[1].act.params, `"`) {
		t.Errorf("expected escaped params for path with space, got %q", steps[1].act.params)
	}
	if steps[2].err == nil || !strings.Contains(steps[2].err.Error(), "-e/--edit") {
		t.Errorf("step 2 error = %v, want edit-rejects-URL error", steps[2].err)
	}
	if steps[3].err == nil || !strings.Contains(steps[3].err.Error(), "不能用于目录") {
		t.Errorf("step 3 error = %v, want edit-rejects-directory error", steps[3].err)
	}
	if steps[4].err == nil || !strings.Contains(steps[4].err.Error(), "文件或目录不存在") {
		t.Errorf("step 4 error = %v, want not-found error", steps[4].err)
	}
}

func TestPlanWithApp(t *testing.T) {
	dir, home := planFixture(t)
	const exe = `C:\Apps\My App\app.exe`
	pdf := filepath.Join(dir, "test.pdf")
	txt := filepath.Join(dir, "hello world.txt")

	var gotName, gotCwd, gotHome string
	resolver := func(name, cwd, h string) (string, error) {
		gotName, gotCwd, gotHome = name, cwd, h
		if name == "missing-app" {
			return "", errors.New("找不到应用程序")
		}
		return exe, nil
	}

	// One launch with all valid targets as arguments; invalid target is reported.
	steps := buildPlan(options{app: "myapp", appSet: true}, []string{"test.pdf", "baidu.com", "hello world.txt", ".", "missing.txt"}, dir, home, resolver)
	if gotName != "myapp" || gotCwd != dir || gotHome != home {
		t.Errorf("resolver called with (%q, %q, %q), want (%q, %q, %q)", gotName, gotCwd, gotHome, "myapp", dir, home)
	}
	if len(steps) != 2 {
		t.Fatalf("got %d steps, want 2 (1 error + 1 launch)", len(steps))
	}
	if steps[0].err == nil || !strings.Contains(steps[0].err.Error(), "missing.txt") {
		t.Errorf("step 0 error = %v, want missing.txt error", steps[0].err)
	}
	a := steps[1].act
	if a == nil {
		t.Fatalf("step 1: want launch action, got err=%v", steps[1].err)
	}
	wantParams := strings.Join([]string{
		syscall.EscapeArg(pdf),
		"https://baidu.com",
		syscall.EscapeArg(txt),
		syscall.EscapeArg(dir),
	}, " ")
	if a.kind != actShell || a.verb != "open" || a.file != exe || a.params != wantParams || a.show != swShowNormal {
		t.Errorf("launch action = %+v, want params %q", a, wantParams)
	}
	wantLabel := `启动应用 "` + exe + `" "` + pdf + `" "https://baidu.com" "` + txt + `" "` + dir + `"`
	if a.label != wantLabel {
		t.Errorf("launch label = %q, want %q", a.label, wantLabel)
	}

	// No targets: launch the application only.
	steps = buildPlan(options{app: "myapp", appSet: true, background: true}, nil, dir, home, resolver)
	if len(steps) != 1 || steps[0].act == nil {
		t.Fatalf("no-target app plan = %+v, want one launch action", steps)
	}
	if a := steps[0].act; a.file != exe || a.params != "" || a.label != `启动应用 "`+exe+`"` || a.show != swShowNoActivate {
		t.Errorf("no-target launch = %+v", a)
	}

	// Forced URL applies to app targets as well.
	steps = buildPlan(options{app: "myapp", appSet: true, forceURL: true}, []string{"test.pdf"}, dir, home, resolver)
	if len(steps) != 1 || steps[0].act == nil || steps[0].act.params != "https://test.pdf" {
		t.Errorf("forced-url app plan = %+v", steps)
	}

	// Application resolution failure is a single error step.
	steps = buildPlan(options{app: "missing-app", appSet: true}, []string{"test.pdf"}, dir, home, resolver)
	if len(steps) != 1 || steps[0].err == nil || steps[0].act != nil {
		t.Errorf("missing app plan = %+v, want single error step", steps)
	}
}
