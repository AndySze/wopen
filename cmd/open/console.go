package main

import (
	"fmt"
	"os"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode = kernel32.NewProc("GetConsoleMode")
	procWriteConsoleW  = kernel32.NewProc("WriteConsoleW")
)

// writeText writes s to f. When f is a real Windows console, WriteConsoleW is
// used so Chinese text renders correctly even under the legacy GBK code page
// of cmd.exe; otherwise (pipes, files, Git Bash pty) plain UTF-8 is written.
func writeText(f *os.File, s string) {
	h := syscall.Handle(f.Fd())
	var mode uint32
	if r, _, _ := procGetConsoleMode.Call(uintptr(h), uintptr(unsafe.Pointer(&mode))); r != 0 {
		u := utf16.Encode([]rune(s))
		for len(u) > 0 {
			var written uint32
			r, _, _ := procWriteConsoleW.Call(
				uintptr(h),
				uintptr(unsafe.Pointer(&u[0])),
				uintptr(len(u)),
				uintptr(unsafe.Pointer(&written)),
				0,
			)
			if r == 0 || written == 0 {
				return
			}
			u = u[written:]
		}
		return
	}
	_, _ = f.WriteString(s)
}

func printf(format string, a ...any) { writeText(os.Stdout, fmt.Sprintf(format, a...)) }
func errorf(format string, a ...any) { writeText(os.Stderr, fmt.Sprintf(format, a...)) }
