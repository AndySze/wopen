package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain pins the in-process message language to Chinese so the Chinese
// assertions in the unit tests do not depend on the machine's display
// language. Tests that exercise English call withLang(t, langEN).
func TestMain(m *testing.M) {
	currentLang = langZH
	os.Exit(m.Run())
}

func withLang(t *testing.T, l lang) {
	t.Helper()
	old := currentLang
	currentLang = l
	t.Cleanup(func() { currentLang = old })
}

func TestDetectLangFromEnv(t *testing.T) {
	cases := map[string]lang{
		"en":      langEN,
		"en-US":   langEN,
		"EN":      langEN,
		"zh":      langZH,
		"zh-CN":   langZH,
		"ZH_cn":   langZH,
		"Chinese": langZH,
	}
	for v, want := range cases {
		t.Setenv("WOPEN_LANG", v)
		if got := detectLang(); got != want {
			t.Errorf("detectLang() with WOPEN_LANG=%q = %v, want %v", v, got, want)
		}
	}
}

func TestHelpLanguage(t *testing.T) {
	withLang(t, langZH)
	zh := helpText()
	for _, want := range []string{"用法:", "示例:", "环境变量:", "WOPEN_LANG=en|zh"} {
		if !strings.Contains(zh, want) {
			t.Errorf("Chinese help missing %q", want)
		}
	}

	withLang(t, langEN)
	en := helpText()
	for _, want := range []string{"Usage:", "Examples:", "Environment:", "WOPEN_LANG=en|zh"} {
		if !strings.Contains(en, want) {
			t.Errorf("English help missing %q", want)
		}
	}
	if strings.Contains(en, "用法:") {
		t.Errorf("English help contains Chinese text")
	}
}

func TestEnglishMessages(t *testing.T) {
	withLang(t, langEN)
	dir := t.TempDir()
	pdf := filepath.Join(dir, "test.pdf")
	mustWrite(t, pdf)
	home := dir

	// Default plan labels and errors.
	steps := buildPlan(options{}, []string{"test.pdf", ".", "baidu.com", "missing.pdf"}, dir, home, nil)
	if len(steps) != 4 {
		t.Fatalf("got %d steps, want 4", len(steps))
	}
	if a := steps[0].act; a == nil || a.label != `open "`+pdf+`" with default program` {
		t.Errorf("file label = %+v", steps[0])
	}
	if a := steps[1].act; a == nil || a.label != `open directory "`+dir+`"` {
		t.Errorf("dir label = %+v", steps[1])
	}
	if a := steps[2].act; a == nil || a.label != "open https://baidu.com in default browser" {
		t.Errorf("url label = %+v", steps[2])
	}
	if steps[3].err == nil || !strings.Contains(steps[3].err.Error(), "missing.pdf: no such file or directory") {
		t.Errorf("missing error = %v", steps[3].err)
	}

	// Reveal.
	steps = buildPlan(options{reveal: true}, []string{"test.pdf", "baidu.com"}, dir, home, nil)
	if a := steps[0].act; a == nil || a.label != `reveal "`+pdf+`" in File Explorer` {
		t.Errorf("reveal label = %+v", steps[0])
	}
	if steps[1].err == nil || !strings.Contains(steps[1].err.Error(), "only works with local files and directories") {
		t.Errorf("reveal URL error = %v", steps[1].err)
	}

	// Edit.
	steps = buildPlan(options{edit: true}, []string{"test.pdf", "baidu.com", "."}, dir, home, nil)
	if a := steps[0].act; a == nil || a.label != `open "`+pdf+`" in Notepad` {
		t.Errorf("edit label = %+v", steps[0])
	}
	if steps[1].err == nil || !strings.Contains(steps[1].err.Error(), "only works with local files, not URLs") {
		t.Errorf("edit URL error = %v", steps[1].err)
	}
	if steps[2].err == nil || !strings.Contains(steps[2].err.Error(), "only works with files, not directories") {
		t.Errorf("edit dir error = %v", steps[2].err)
	}

	// App launch.
	const exe = `C:\Apps\My App\app.exe`
	resolver := func(name, cwd, h string) (string, error) { return exe, nil }
	steps = buildPlan(options{app: "myapp", appSet: true}, []string{"test.pdf", "baidu.com"}, dir, home, resolver)
	if a := steps[0].act; a == nil || a.label != `launch "`+exe+`" "`+pdf+`" "https://baidu.com"` {
		t.Errorf("app label = %+v", steps[0])
	}
	steps = buildPlan(options{app: "myapp", appSet: true}, nil, dir, home, resolver)
	if a := steps[0].act; a == nil || a.label != `launch "`+exe+`"` {
		t.Errorf("launch-only label = %+v", steps[0])
	}

	// Argument parsing and validation errors.
	if _, _, _, _, err := parseArgs([]string{"--bogus"}); err == nil || !strings.Contains(err.Error(), "unknown option") {
		t.Errorf("unknown option error = %v", err)
	}
	if _, _, _, _, err := parseArgs([]string{"-a"}); err == nil || !strings.Contains(err.Error(), "option -a requires an application name or path") {
		t.Errorf("missing -a value error = %v", err)
	}
	if _, _, _, _, err := parseArgs([]string{"-R", "-e", "x"}); err == nil || !strings.Contains(err.Error(), "-R/--reveal cannot be combined with -e/--edit") {
		t.Errorf("conflict error = %v", err)
	}
	if _, _, _, _, err := parseArgs(nil); err == nil || !strings.Contains(err.Error(), "missing target to open") {
		t.Errorf("missing target error = %v", err)
	}

	// Shell error texts.
	if got := shellExecuteErrorText(31); got != "no program is associated with this file type" {
		t.Errorf("shellExecuteErrorText(31) = %q", got)
	}
	if got := shellExecuteErrorText(5); got != "access denied" {
		t.Errorf("shellExecuteErrorText(5) = %q", got)
	}
	if got := shellExecuteErrorText(999); got != "launch failed" {
		t.Errorf("shellExecuteErrorText(999) = %q", got)
	}

	// Application resolution errors.
	if _, err := resolveApp("./nope.exe", dir, home); err == nil || !strings.Contains(err.Error(), "application not found") {
		t.Errorf("resolveApp explicit missing error = %v", err)
	}
	if _, err := resolveApp("definitely-not-installed-xyz", dir, home); err == nil || !strings.Contains(err.Error(), "application not found") {
		t.Errorf("resolveApp missing error = %v", err)
	}
}
