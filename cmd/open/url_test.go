package main

import "testing"

func TestDetectURL(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		// Explicit schemes are passed through untouched.
		{"https://baidu.com", "https://baidu.com", true},
		{"http://example.com/a?b=1&c=2#frag", "http://example.com/a?b=1&c=2#frag", true},
		{"HTTP://EXAMPLE.COM", "HTTP://EXAMPLE.COM", true},
		{"ftp://files.example.com/pub", "ftp://files.example.com/pub", true},
		{"file:///C:/Windows/win.ini", "file:///C:/Windows/win.ini", true},
		{"mailto:someone@example.com", "mailto:someone@example.com", true},
		{"MAILTO:someone@example.com", "MAILTO:someone@example.com", true},
		{"ms-settings:display", "ms-settings:display", true},

		// Bare domains get https://.
		{"baidu.com", "https://baidu.com", true},
		{"www.baidu.com", "https://www.baidu.com", true},
		{"www.baidu.com/s?wd=golang&ie=utf-8", "https://www.baidu.com/s?wd=golang&ie=utf-8", true},
		{"sub.domain.example.co.uk:8443/path?q=1#top", "https://sub.domain.example.co.uk:8443/path?q=1#top", true},
		{"github.io", "https://github.io", true},
		{"my-site.dev", "https://my-site.dev", true},
		{"baidu.com.", "https://baidu.com", true},
		{"中文.com", "https://中文.com", true},
		// "www." is trusted even for TLDs missing from the curated list.
		{"www.example.unknown", "https://www.example.unknown", true},
		{"www.local", "http://www.local", true}, // .local is always plain HTTP
		{"example.com?x=1", "https://example.com?x=1", true},
		{"example.com#top", "https://example.com#top", true},

		// localhost, IP literals and mDNS names get http://.
		{"localhost", "http://localhost", true},
		{"LOCALHOST:3000", "http://LOCALHOST:3000", true},
		{"localhost:3000", "http://localhost:3000", true},
		{"localhost:3000/api?x=1", "http://localhost:3000/api?x=1", true},
		{"127.0.0.1", "http://127.0.0.1", true},
		{"127.0.0.1:8080/api", "http://127.0.0.1:8080/api", true},
		{"[::1]:8080/x", "http://[::1]:8080/x", true},
		{"[::1]", "http://[::1]", true},
		{"printer.local", "http://printer.local", true},
		{"printer.local:631/jobs", "http://printer.local:631/jobs", true},

		// Things that must NOT be treated as URLs.
		{"", "", false},
		{"test.pdf", "", false},
		{"test.jpg", "", false},
		{"README", "", false},
		{"foo", "", false},
		{"notes.md", "", false},
		{"script.sh", "", false},
		{"main.go", "", false},
		{"archive.zip", "", false},
		{"movie.mov", "", false},
		{"main.cc", "", false},
		{"app.pro", "", false},
		{"settings.ini", "", false},
		{"foo bar.com", "", false},
		{`C:\Users\me\file.txt`, "", false},
		{"C:/Users/me/file.txt", "", false},
		{`\\server\share\file.txt`, "", false},
		{"baidu.com:99999", "", false},
		{"baidu.com:0", "", false},
		{"baidu.com:abc", "", false},
		{"baidu.com:", "", false},
		{"-bad.com", "", false},
		{"bad-.com", "", false},
		{"bad..com", "", false},
		{".com", "", false},
		{"foo@bar.com", "", false},
		{"www.", "", false},
		{"www.123", "", false},
		{"www.a", "", false},
		{"localhost:", "", false},
		{"999.1.1.1", "", false},
		{"1.2.3", "", false},
		{"http://", "", false},
		{"https://", "", false},
		{"mailto:", "", false},
		{"[notipv6]:80", "", false},
		{"[::1]:", "", false},
		{"foo/bar", "", false},
		{"/etc/passwd", "", false},
	}
	for _, tc := range tests {
		got, ok := detectURL(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("detectURL(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNormalizeURL(t *testing.T) {
	tests := map[string]string{
		"baidu.com":          "https://baidu.com",
		"  localhost:3000  ": "http://localhost:3000",
		"test.pdf":           "https://test.pdf",
		"https://x.com/a":    "https://x.com/a",
		"example.com/路径?q=1": "https://example.com/路径?q=1",
	}
	for in, want := range tests {
		if got := normalizeURL(in); got != want {
			t.Errorf("normalizeURL(%q) = %q, want %q", in, got, want)
		}
	}
}
