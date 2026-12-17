package main

import (
	"reflect"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name        string
		argv        []string
		wantOpts    options
		wantTargets []string
		wantHelp    bool
		wantVersion bool
	}{
		{name: "dot", argv: []string{"."}, wantTargets: []string{"."}},
		{name: "url", argv: []string{"baidu.com"}, wantTargets: []string{"baidu.com"}},
		{name: "multiple targets", argv: []string{"a.pdf", "b.jpg", "."}, wantTargets: []string{"a.pdf", "b.jpg", "."}},
		{name: "reveal", argv: []string{"-R", "a.pdf"}, wantOpts: options{reveal: true}, wantTargets: []string{"a.pdf"}},
		{name: "long flags edit", argv: []string{"--edit", "--background", "--dry-run", "x"}, wantOpts: options{edit: true, background: true, dryRun: true}, wantTargets: []string{"x"}},
		{name: "long flags url", argv: []string{"--url", "--background", "--dry-run", "x"}, wantOpts: options{forceURL: true, background: true, dryRun: true}, wantTargets: []string{"x"}},
		{name: "app separate", argv: []string{"-a", "msedge", "baidu.com"}, wantOpts: options{app: "msedge", appSet: true}, wantTargets: []string{"baidu.com"}},
		{name: "app attached", argv: []string{"-amsedge", "baidu.com"}, wantOpts: options{app: "msedge", appSet: true}, wantTargets: []string{"baidu.com"}},
		{name: "app attached with equals", argv: []string{"-a=msedge", "x"}, wantOpts: options{app: "msedge", appSet: true}, wantTargets: []string{"x"}},
		{name: "app long equals", argv: []string{"--app=Microsoft Edge", "x"}, wantOpts: options{app: "Microsoft Edge", appSet: true}, wantTargets: []string{"x"}},
		{name: "app long separate", argv: []string{"--app", "msedge", "x"}, wantOpts: options{app: "msedge", appSet: true}, wantTargets: []string{"x"}},
		{name: "app without targets", argv: []string{"-a", "notepad"}, wantOpts: options{app: "notepad", appSet: true}},
		{name: "flags after targets", argv: []string{"a.pdf", "-R", "b.pdf"}, wantOpts: options{reveal: true}, wantTargets: []string{"a.pdf", "b.pdf"}},
		{name: "clustered flags", argv: []string{"-Rb", "x"}, wantOpts: options{reveal: true, background: true}, wantTargets: []string{"x"}},
		{name: "cluster ending in app flag", argv: []string{"-ba", "msedge", "x"}, wantOpts: options{background: true, app: "msedge", appSet: true}, wantTargets: []string{"x"}},
		{name: "double dash ends options", argv: []string{"--dry-run", "--", "-R", "--weird"}, wantOpts: options{dryRun: true}, wantTargets: []string{"-R", "--weird"}},
		{name: "single dash is a target", argv: []string{"-"}, wantTargets: []string{"-"}},
		{name: "path with spaces", argv: []string{"my file.pdf"}, wantTargets: []string{"my file.pdf"}},
		{name: "help short", argv: []string{"-h"}, wantHelp: true},
		{name: "help long", argv: []string{"--help"}, wantHelp: true},
		{name: "help cmd style", argv: []string{"/?"}, wantHelp: true},
		{name: "help skips validation", argv: []string{"-h", "-R"}, wantOpts: options{reveal: true}, wantHelp: true},
		{name: "version short", argv: []string{"-v"}, wantVersion: true},
		{name: "version long", argv: []string{"--version"}, wantVersion: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, targets, help, version, err := parseArgs(tc.argv)
			if err != nil {
				t.Fatalf("parseArgs(%q) returned error: %v", tc.argv, err)
			}
			if opts != tc.wantOpts {
				t.Errorf("options = %+v, want %+v", opts, tc.wantOpts)
			}
			if !reflect.DeepEqual(targets, tc.wantTargets) {
				t.Errorf("targets = %q, want %q", targets, tc.wantTargets)
			}
			if help != tc.wantHelp || version != tc.wantVersion {
				t.Errorf("help, version = %v, %v; want %v, %v", help, version, tc.wantHelp, tc.wantVersion)
			}
		})
	}
}

func TestParseArgsErrors(t *testing.T) {
	tests := []struct {
		name string
		argv []string
	}{
		{"no args", nil},
		{"no target for reveal", []string{"-R"}},
		{"no target for edit", []string{"-e"}},
		{"unknown long", []string{"--bogus", "x"}},
		{"unknown short", []string{"-x", "x"}},
		{"unknown in cluster", []string{"-Rx", "x"}},
		{"app missing value short", []string{"-a"}},
		{"app missing value long", []string{"--app"}},
		{"app empty long", []string{"--app=", "x"}},
		{"app empty short", []string{"-a", "   ", "x"}},
		{"value for bool long", []string{"--edit=1", "x"}},
		{"value for help", []string{"--help=1"}},
		{"value for version", []string{"--version=1"}},
		{"reveal and app", []string{"-R", "-a", "notepad", "x"}},
		{"edit and app", []string{"-e", "-a", "notepad", "x"}},
		{"reveal and edit", []string{"-R", "-e", "x"}},
		{"reveal and url", []string{"-R", "-u", "x"}},
		{"edit and url", []string{"-e", "-u", "x"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, _, _, err := parseArgs(tc.argv); err == nil {
				t.Errorf("parseArgs(%q) succeeded, want error", tc.argv)
			}
		})
	}
}
