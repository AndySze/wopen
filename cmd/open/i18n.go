package main

import (
	"os"
	"strings"
)

type lang int

const (
	langEN lang = iota
	langZH
)

var procGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")

// currentLang controls the language of CLI messages. It is detected from the
// WOPEN_LANG environment variable or the Windows display language at startup.
var currentLang = detectLang()

// detectLang returns the message language: WOPEN_LANG wins when it is set to
// a recognised value ("en*", "zh*", "chinese"); otherwise the Windows display
// language decides (Chinese -> zh, anything else -> en).
func detectLang() lang {
	switch v := strings.ToLower(strings.TrimSpace(os.Getenv("WOPEN_LANG"))); {
	case strings.HasPrefix(v, "zh"), v == "chinese":
		return langZH
	case strings.HasPrefix(v, "en"):
		return langEN
	}
	return osLang()
}

// osLang returns langZH when the Windows display language is Chinese.
func osLang() lang {
	r, _, _ := procGetUserDefaultUILanguage.Call()
	// The low 10 bits of an LCID are the primary language ID; 0x04 is Chinese.
	const langChinese = 0x04
	if uint32(r)&0x3FF == langChinese {
		return langZH
	}
	return langEN
}

// tr picks the English or Chinese string for the current language.
func tr(en, zh string) string {
	if currentLang == langZH {
		return zh
	}
	return en
}
