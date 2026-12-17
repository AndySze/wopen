package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestResolveAppLocalPaths(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	mustMkdir(t, home)
	app := filepath.Join(dir, "my app.exe")
	mustWrite(t, app)
	mustMkdir(t, filepath.Join(dir, "adir"))
	mustWrite(t, filepath.Join(home, "tool.exe"))

	cases := []struct {
		name    string
		want    string
		wantErr bool
	}{
		{name: "my app.exe", want: app},                             // file in the working directory
		{name: "./my app.exe", want: app},                           // explicit relative path
		{name: app, want: app},                                      // absolute path
		{name: "~/tool.exe", want: filepath.Join(home, "tool.exe")}, // tilde expansion
		{name: "./missing.exe", wantErr: true},                      // nonexistent explicit path
		{name: "./adir", wantErr: true},                             // a directory is not an application
		{name: "definitely-not-installed-xyz", wantErr: true},
		{name: "   ", wantErr: true},
	}
	for _, tc := range cases {
		got, err := resolveApp(tc.name, dir, home)
		if tc.wantErr {
			if err == nil {
				t.Errorf("resolveApp(%q) = %q, want error", tc.name, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("resolveApp(%q) = (%q, %v), want %q", tc.name, got, err, tc.want)
		}
	}

	t.Setenv("OPEN_TEST_APP", app)
	if got, err := resolveApp("%OPEN_TEST_APP%", dir, home); err != nil || got != app {
		t.Errorf("resolveApp with env var = (%q, %v), want %q", got, err, app)
	}
}

func TestResolveAppFromPath(t *testing.T) {
	// notepad.exe exists on every Windows installation; this exercises the
	// registry / PATH fallback in resolveApp.
	dir := t.TempDir()
	got, err := resolveApp("notepad", dir, dir)
	if err != nil {
		t.Fatalf("resolveApp(notepad): %v", err)
	}
	if !strings.EqualFold(filepath.Base(got), "notepad.exe") {
		t.Errorf("resolveApp(notepad) = %q, want notepad.exe", got)
	}
	if !filepath.IsAbs(got) {
		t.Errorf("resolveApp(notepad) = %q, want an absolute path", got)
	}
}

// buildHelper compiles a tiny windowless program that records its command-line
// arguments to the file named by the OPEN_TEST_LOG environment variable.
func buildHelper(t *testing.T, dir string) string {
	t.Helper()
	goExe, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not in PATH")
	}
	src := filepath.Join(dir, "helper-src")
	mustMkdir(t, src)
	const code = `package main

import (
	"os"
	"strings"
)

func main() {
	out := os.Getenv("OPEN_TEST_LOG")
	if out == "" {
		return
	}
	_ = os.WriteFile(out, []byte(strings.Join(os.Args[1:], "\n")), 0o600)
}
`
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module helper\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "helper.exe")
	cmd := exec.Command(goExe, "build", "-ldflags", "-H=windowsgui", "-o", exe, ".")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build helper: %v\n%s", err, out)
	}
	return exe
}

func waitForFile(t *testing.T, path string, nonEmpty bool) []byte {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && (!nonEmpty || len(data) > 0) {
			return data
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for helper output %s", path)
	return nil
}

// TestShellExecuteRealLaunch performs real (non-dry-run) launches through
// ShellExecuteW using the helper program, so no GUI window is opened.
func TestShellExecuteRealLaunch(t *testing.T) {
	dir := t.TempDir()
	helper := buildHelper(t, dir)
	work := filepath.Join(dir, "work")
	mustMkdir(t, work)
	pdf := filepath.Join(work, "hello world.pdf")
	mustWrite(t, pdf)

	// Plain "open" of an existing .exe runs it, just like double-clicking it.
	log1 := filepath.Join(dir, "log1.txt")
	t.Setenv("OPEN_TEST_LOG", log1)
	if err := executeAction(&action{kind: actShell, verb: "open", file: helper, show: swShowNoActivate}); err != nil {
		t.Fatalf("default open of helper failed: %v", err)
	}
	waitForFile(t, log1, false)

	// -a style launch: application plus escaped parameters (path with spaces
	// and a URL containing "?" and "&").
	log2 := filepath.Join(dir, "log2.txt")
	t.Setenv("OPEN_TEST_LOG", log2)
	url := "https://example.com/a?b=1&c=2"
	params := syscall.EscapeArg(pdf) + " " + syscall.EscapeArg(url)
	if err := executeAction(&action{kind: actShell, verb: "open", file: helper, params: params, show: swShowNormal}); err != nil {
		t.Fatalf("app launch failed: %v", err)
	}
	data := string(waitForFile(t, log2, true))
	want := pdf + "\n" + url
	if data != want {
		t.Errorf("helper received args %q, want %q", data, want)
	}
}
