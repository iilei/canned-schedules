//go:build windows

package main

import (
	"os"
	"syscall"
)

// enableVirtualTerminalProcessing is the console mode flag that makes a Windows console interpret escape sequences.
// Windows Terminal and VS Code have it on; the classic console window (conhost) only when a program asks for it.
const enableVirtualTerminalProcessing = 0x0004

// setConsoleMode isn't in the syscall package; it comes from kernel32.dll, so no dependency is needed.
var setConsoleMode = syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")

// enableANSI asks the console behind f for ANSI processing and returns a function that puts the previous mode back.
// A file, pipe or NUL isn't a console, and an old console refuses the flag: then nothing changes and ansiEnabled
// stays false, so the output stays plain.
func enableANSI(f *os.File) func() {
	h := syscall.Handle(f.Fd())

	var mode uint32
	if syscall.GetConsoleMode(h, &mode) != nil || mode&enableVirtualTerminalProcessing != 0 {
		return func() {}
	}

	if ok, _, _ := setConsoleMode.Call(uintptr(h), uintptr(mode|enableVirtualTerminalProcessing)); ok == 0 {
		return func() {}
	}

	return func() { _, _, _ = setConsoleMode.Call(uintptr(h), uintptr(mode)) }
}

// ansiEnabled reports whether f is a console with ANSI processing on.
func ansiEnabled(f *os.File) bool {
	var mode uint32

	return syscall.GetConsoleMode(syscall.Handle(f.Fd()), &mode) == nil && mode&enableVirtualTerminalProcessing != 0
}
