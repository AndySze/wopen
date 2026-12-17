package main

import (
	"net"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	// schemeURLRe matches URLs with an explicit authority, e.g. https://x.y
	// or file:///C:/x.
	schemeURLRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.\-]*://`)
	// opaqueURLRe matches well-known schemes that have no "//".
	opaqueURLRe = regexp.MustCompile(`(?i)^(mailto|tel|sms|magnet|ms-settings|ms-windows-store|ms-store|steam|news):`)
)

// knownTLDs lists top-level domains that are safe to recognise in a bare
// domain like "baidu.com". Extensions of common file types (.md, .sh, .py,
// .rs, .pl, .cc, .pro, .zip, .mov, .one, .run, .pub, ...) are deliberately
// left out, so that a mistyped filename is reported as "not found" instead
// of silently opening a web site.
var knownTLDs = func() map[string]bool {
	m := make(map[string]bool)
	for _, t := range strings.Fields(`
		com org net edu gov mil int info biz name mobi asia travel jobs cat tel
		cn hk tw mo uk de fr jp kr ru in au ca us sg my th vn id ph nz ie it es
		nl be ch at se no dk fi pl cz pt gr tr il ae sa za br mx ar cl ua kz pk
		bd lk eu is lu li mt cy ro bg hr si sk hu lt lv ee by ge am az
		io ai app dev co me tv gg ly tech cloud site online store shop blog wiki
		news media design studio space website host press link live life world
		today email digital network systems solutions services agency company
		group team works tools tips zone city club fit fun icu ink art chat
		game games gold plus red top vip win xyz ltd global expert center
		academy page
		中国 公司 网络
	`) {
		m[t] = true
	}
	return m
}()

// detectURL reports whether s should be treated as a URL and returns it with
// a scheme prepended when needed. It is only consulted after s has failed to
// resolve as an existing path, so an existing file always wins.
func detectURL(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	if m := schemeURLRe.FindString(s); m != "" && len(s) > len(m) {
		return s, true
	}
	if m := opaqueURLRe.FindString(s); m != "" && len(s) > len(m) {
		return s, true
	}
	return bareURL(s)
}

// normalizeURL is used by --url, which forces every argument to be a URL.
func normalizeURL(s string) string {
	s = strings.TrimSpace(s)
	if u, ok := detectURL(s); ok {
		return u
	}
	return "https://" + s
}

// bareURL recognises scheme-less URLs such as:
//
//	baidu.com                 -> https://baidu.com
//	www.example.com/a?b=1     -> https://www.example.com/a?b=1
//	localhost:3000            -> http://localhost:3000
//	127.0.0.1:8080/api        -> http://127.0.0.1:8080/api
//	[::1]:8080                -> http://[::1]:8080
func bareURL(s string) (string, bool) {
	if s == "" || strings.ContainsAny(s, " \t\r\n") || strings.Contains(s, `\`) {
		return "", false
	}
	// "C:\..." and "C:/..." are drive paths, never URLs.
	if len(s) >= 2 && s[1] == ':' && isASCIIAlpha(s[0]) {
		return "", false
	}

	host, rest := s, ""
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		host, rest = s[:i], s[i:]
	}

	port := ""
	if strings.HasPrefix(host, "[") { // IPv6 literal
		end := strings.IndexByte(host, ']')
		if end < 0 {
			return "", false
		}
		ip := host[1:end]
		if !strings.Contains(ip, ":") || net.ParseIP(ip) == nil {
			return "", false
		}
		if tail := host[end+1:]; tail != "" {
			if !strings.HasPrefix(tail, ":") || !validPort(tail[1:]) {
				return "", false
			}
			port = tail
		}
		return "http://" + host + rest, true
	}

	if strings.Count(host, ":") > 1 {
		return "", false
	}
	if i := strings.IndexByte(host, ':'); i >= 0 {
		if !validPort(host[i+1:]) {
			return "", false
		}
		port = host[i:]
		host = host[:i]
	}
	if host == "" {
		return "", false
	}

	lower := strings.ToLower(host)
	if lower == "localhost" {
		return "http://" + host + port + rest, true
	}
	if isIPv4(host) {
		return "http://" + host + port + rest, true
	}

	h := strings.TrimSuffix(host, ".")
	if !validHostname(h) {
		return "", false
	}
	lower = strings.ToLower(h)
	labels := strings.Split(lower, ".")
	if len(labels) < 2 {
		return "", false
	}
	tld := labels[len(labels)-1]

	switch {
	case tld == "local":
		// mDNS names such as "printer.local" are plain HTTP.
		return "http://" + h + port + rest, true
	case knownTLDs[tld]:
		return "https://" + h + port + rest, true
	case strings.HasPrefix(lower, "www.") && validTLDLike(tld):
		return "https://" + h + port + rest, true
	}
	return "", false
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func validHostname(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		last := len(label) - 1
		for i, r := range label {
			switch {
			case unicode.IsLetter(r) || unicode.IsDigit(r):
			case r == '-' && i > 0 && i < last:
			default:
				return false
			}
		}
	}
	return true
}

// validTLDLike reports whether tld looks like an alphabetic top-level domain
// (at least two letters). It is used for the "www." prefix, where the TLD
// does not have to be in knownTLDs.
func validTLDLike(tld string) bool {
	rs := []rune(tld)
	if len(rs) < 2 {
		return false
	}
	for _, r := range rs {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func validPort(s string) bool {
	if s == "" || len(s) > 5 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	n, _ := strconv.Atoi(s)
	return n >= 1 && n <= 65535
}

func isIPv4(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 3 {
			return false
		}
		for i := 0; i < len(p); i++ {
			if p[i] < '0' || p[i] > '9' {
				return false
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil || n > 255 {
			return false
		}
	}
	return true
}
