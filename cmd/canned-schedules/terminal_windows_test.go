//go:build windows

package main

import (
	"os"
	"testing"
)

// NUL is a character device on Windows but no console: no ANSI processing, so no terminal, and enableANSI leaves it.
func TestIsTerminalNul(t *testing.T) {
	t.Parallel()

	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	restore := enableANSI(f)
	defer restore()

	if isTerminal(f) {
		t.Error("NUL counts as a terminal")
	}
}
