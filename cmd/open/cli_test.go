package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildCLI compiles the real command so the tests cover argument parsing,
// planning and output formatting end to end.
func buildCLI(t *testing.T) string {
	t.Helper()
	goExe, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not in PATH")
	}
	exe := filepath.Join(t.TempDir(), "open.exe")
	cmd := exec.Command(goExe, "build", "-o", exe, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return exe
}

func runCLI(t *testing.T, exe, dir string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	// Pin the message language so assertions do not depend on the display
	// language of the machine running the tests.
	return runCLIEnv(t, exe, dir, []string{"WOPEN_LANG=zh"}, args...)
}

func runCLIEnv(t *testing.T, exe, dir string, extraEnv []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)
	var out, errBuf strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running %s %q: %v", exe, args, err)
		}
		code = exitErr.ExitCode()
	}
	return out.String(), errBuf.String(), code
}

func TestCLIVersionAndHelp(t *testing.T) {
	exe := buildCLI(t)
	dir := t.TempDir()

	out, errOut, code := runCLI(t, exe, dir, "--version")
	if code != 0 || out != "open "+version+"\n" || errOut != "" {
		t.Errorf("--version = (%q, %q, %d), want (open %s, empty, 0)", out, errOut, code, version)
	}
	out, _, code = runCLI(t, exe, dir, "-v")
	if code != 0 || out != "open "+version+"\n" {
		t.Errorf("-v = (%q, %d), want version output", out, code)
	}

	for _, flag := range []string{"--help", "-h", "/?"} {
		out, errOut, code = runCLI(t, exe, dir, flag)
		if code != 0 || errOut != "" {
			t.Errorf("%s = (%d, stderr %q), want success", flag, code, errOut)
		}
		for _, want := range []string{"用法:", "open baidu.com", "-a, --app", "--dry-run"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s output missing %q", flag, want)
			}
		}
	}
}

func TestCLIDryRun(t *testing.T) {
	exe := buildCLI(t)
	dir := t.TempDir()
	work := filepath.Join(dir, "work")
	mustMkdir(t, work)
	pdf := filepath.Join(work, "test.pdf")
	jpg := filepath.Join(work, "test.jpg")
	txt := filepath.Join(work, "hello world.txt")
	mustWrite(t, pdf)
	mustWrite(t, jpg)
	mustWrite(t, txt)
	mustMkdir(t, filepath.Join(work, "sub"))
	helper := buildHelper(t, dir)

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantOut    string // exact stdout
		wantErrSub string // substring expected on stderr
	}{
		{name: "dot", args: []string{"--dry-run", "."}, wantOut: `[dry-run] 打开目录 "` + work + `"` + "\n"},
		{name: "parent", args: []string{"--dry-run", ".."}, wantOut: `[dry-run] 打开目录 "` + dir + `"` + "\n"},
		{name: "bare domain", args: []string{"--dry-run", "baidu.com"}, wantOut: "[dry-run] 默认浏览器打开 https://baidu.com\n"},
		{name: "www url", args: []string{"--dry-run", "www.baidu.com/s?wd=go"}, wantOut: "[dry-run] 默认浏览器打开 https://www.baidu.com/s?wd=go\n"},
		{name: "full url", args: []string{"--dry-run", "https://example.com/a?b=1&c=2"}, wantOut: "[dry-run] 默认浏览器打开 https://example.com/a?b=1&c=2\n"},
		{name: "localhost", args: []string{"--dry-run", "localhost:3000/api"}, wantOut: "[dry-run] 默认浏览器打开 http://localhost:3000/api\n"},
		{name: "ip port", args: []string{"--dry-run", "127.0.0.1:8080"}, wantOut: "[dry-run] 默认浏览器打开 http://127.0.0.1:8080\n"},
		{name: "pdf", args: []string{"--dry-run", "test.pdf"}, wantOut: `[dry-run] 用默认程序打开 "` + pdf + `"` + "\n"},
		{name: "jpg", args: []string{"--dry-run", "test.jpg"}, wantOut: `[dry-run] 用默认程序打开 "` + jpg + `"` + "\n"},
		{name: "space in name", args: []string{"--dry-run", "hello world.txt"}, wantOut: `[dry-run] 用默认程序打开 "` + txt + `"` + "\n"},
		{name: "sub dir", args: []string{"--dry-run", "sub"}, wantOut: `[dry-run] 打开目录 "` + filepath.Join(work, "sub") + `"` + "\n"},
		{name: "flags after target", args: []string{"test.pdf", "--dry-run", "-R"}, wantOut: `[dry-run] 在资源管理器中定位 "` + pdf + `"` + "\n"},
		{name: "reveal", args: []string{"--dry-run", "-R", "test.pdf"}, wantOut: `[dry-run] 在资源管理器中定位 "` + pdf + `"` + "\n"},
		{name: "edit", args: []string{"--dry-run", "-e", "hello world.txt"}, wantOut: `[dry-run] 用记事本打开 "` + txt + `"` + "\n"},
		{name: "forced url", args: []string{"--dry-run", "-u", "baidu.com"}, wantOut: "[dry-run] 默认浏览器打开 https://baidu.com\n"},
		{name: "forced url localhost", args: []string{"--dry-run", "-u", "localhost:3000"}, wantOut: "[dry-run] 默认浏览器打开 http://localhost:3000\n"},
		{name: "app with dir", args: []string{"--dry-run", "-a", helper, "."}, wantOut: `[dry-run] 启动应用 "` + helper + `" "` + work + `"` + "\n"},
		{name: "app alone", args: []string{"--dry-run", "-a", helper}, wantOut: `[dry-run] 启动应用 "` + helper + `"` + "\n"},
		{name: "app with several targets", args: []string{"--dry-run", "-a", helper, "test.pdf", "baidu.com"}, wantOut: `[dry-run] 启动应用 "` + helper + `" "` + pdf + `" "https://baidu.com"` + "\n"},
		{name: "attached app flag", args: []string{"--dry-run", "-a" + helper, "test.pdf"}, wantOut: `[dry-run] 启动应用 "` + helper + `" "` + pdf + `"` + "\n"},

		// Error cases.
		{name: "missing file", args: []string{"--dry-run", "nofile.pdf"}, wantCode: 1, wantErrSub: "open: nofile.pdf: 文件或目录不存在"},
		{name: "empty target", args: []string{"--dry-run", ""}, wantCode: 1, wantErrSub: "目标不能为空"},
		{name: "missing md is not a url", args: []string{"--dry-run", "README.md"}, wantCode: 1, wantErrSub: "文件或目录不存在"},
		{name: "partial failure", args: []string{"--dry-run", "test.pdf", "baidu.com", "nofile.txt"}, wantCode: 1,
			wantOut:    `[dry-run] 用默认程序打开 "` + pdf + `"` + "\n[dry-run] 默认浏览器打开 https://baidu.com\n",
			wantErrSub: "open: nofile.txt: 文件或目录不存在"},
		{name: "reveal url", args: []string{"--dry-run", "-R", "baidu.com"}, wantCode: 1, wantErrSub: "-R/--reveal 只能用于本地文件或目录"},
		{name: "edit dir", args: []string{"--dry-run", "-e", "."}, wantCode: 1, wantErrSub: "-e/--edit 只能用于文件"},
		{name: "unknown app", args: []string{"--dry-run", "-a", "no-such-app-xyz", "."}, wantCode: 1, wantErrSub: "找不到应用程序"},
		{name: "no args", args: nil, wantCode: 2, wantErrSub: "缺少要打开的目标"},
		{name: "unknown option", args: []string{"--bogus"}, wantCode: 2, wantErrSub: "未知选项"},
		{name: "conflicting options", args: []string{"-R", "-a", helper, "."}, wantCode: 2, wantErrSub: "不能与"},
		{name: "app without value", args: []string{"-a"}, wantCode: 2, wantErrSub: "需要一个应用名称或路径"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, errOut, code := runCLI(t, exe, work, tc.args...)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stdout %q, stderr %q)", code, tc.wantCode, out, errOut)
			}
			if out != tc.wantOut {
				t.Errorf("stdout = %q, want %q", out, tc.wantOut)
			}
			if tc.wantErrSub == "" {
				if errOut != "" {
					t.Errorf("stderr = %q, want empty", errOut)
				}
			} else if !strings.Contains(errOut, tc.wantErrSub) {
				t.Errorf("stderr = %q, want substring %q", errOut, tc.wantErrSub)
			}
		})
	}
}

func TestCLILanguageSelection(t *testing.T) {
	exe := buildCLI(t)
	work := t.TempDir()
	pdf := filepath.Join(work, "test.pdf")
	mustWrite(t, pdf)

	// WOPEN_LANG=en switches help, dry-run labels and errors to English.
	out, errOut, code := runCLIEnv(t, exe, work, []string{"WOPEN_LANG=en"}, "--dry-run", "test.pdf", "baidu.com")
	wantOut := `[dry-run] open "` + pdf + `" with default program` + "\n[dry-run] open https://baidu.com in default browser\n"
	if code != 0 || out != wantOut || errOut != "" {
		t.Errorf("en dry-run = (%q, %q, %d), want (%q, empty, 0)", out, errOut, code, wantOut)
	}

	out, errOut, code = runCLIEnv(t, exe, work, []string{"WOPEN_LANG=en"}, "--dry-run", "nofile.pdf")
	if code != 1 || out != "" || !strings.Contains(errOut, "open: nofile.pdf: no such file or directory") {
		t.Errorf("en missing file = (%q, %q, %d), want English not-found error", out, errOut, code)
	}

	out, errOut, code = runCLIEnv(t, exe, work, []string{"WOPEN_LANG=en"}, "-R", "test.pdf", "--dry-run")
	if code != 0 || out != `[dry-run] reveal "`+pdf+`" in File Explorer`+"\n" {
		t.Errorf("en reveal = (%q, %q, %d)", out, errOut, code)
	}

	out, errOut, code = runCLIEnv(t, exe, work, []string{"WOPEN_LANG=en"}, "-e", "test.pdf", "--dry-run")
	if code != 0 || out != `[dry-run] open "`+pdf+`" in Notepad`+"\n" {
		t.Errorf("en edit = (%q, %q, %d)", out, errOut, code)
	}

	out, _, code = runCLIEnv(t, exe, work, []string{"WOPEN_LANG=en"}, "--help")
	if code != 0 || !strings.Contains(out, "Usage:") || !strings.Contains(out, "Examples:") || strings.Contains(out, "用法:") {
		t.Errorf("en help = (%q, %d), want English help", out, code)
	}

	out, errOut, code = runCLIEnv(t, exe, work, []string{"WOPEN_LANG=en"}, "--dry-run", "-R", "baidu.com")
	if code != 1 || !strings.Contains(errOut, "only works with local files and directories") {
		t.Errorf("en reveal URL = (%q, %q, %d)", out, errOut, code)
	}

	// WOPEN_LANG=zh-CN forces Chinese regardless of the display language.
	out, errOut, code = runCLIEnv(t, exe, work, []string{"WOPEN_LANG=zh-CN"}, "--dry-run", ".", "baidu.com")
	wantZh := `[dry-run] 打开目录 "` + work + `"` + "\n[dry-run] 默认浏览器打开 https://baidu.com\n"
	if code != 0 || out != wantZh || errOut != "" {
		t.Errorf("zh dry-run = (%q, %q, %d), want (%q, empty, 0)", out, errOut, code, wantZh)
	}

	out, errOut, code = runCLIEnv(t, exe, work, []string{"WOPEN_LANG=zh"}, "--dry-run", "nofile.pdf")
	if code != 1 || !strings.Contains(errOut, "文件或目录不存在") {
		t.Errorf("zh missing file = (%q, %q, %d)", out, errOut, code)
	}

	out, _, _ = runCLIEnv(t, exe, work, []string{"WOPEN_LANG=zh"}, "--help")
	if !strings.Contains(out, "用法:") || strings.Contains(out, "Usage:") {
		t.Errorf("zh help missing Chinese usage header")
	}
}

func TestCLIAppPassesArgsToHelper(t *testing.T) {
	exe := buildCLI(t)
	dir := t.TempDir()
	work := filepath.Join(dir, "work")
	mustMkdir(t, work)
	txt := filepath.Join(work, "hello world.txt")
	mustWrite(t, txt)
	helper := buildHelper(t, dir)

	logPath := filepath.Join(dir, "log.txt")
	cmd := exec.Command(exe, "-a", helper, "hello world.txt", "baidu.com")
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "OPEN_TEST_LOG="+logPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("open -a helper failed: %v\n%s", err, out)
	}
	data := string(waitForFile(t, logPath, true))
	want := txt + "\nhttps://baidu.com"
	if data != want {
		t.Errorf("helper received %q, want %q", data, want)
	}
}
