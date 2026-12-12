//go:build !windows

package main

import (
	"os"
	"testing"
)

// The null device is a character device, so it stands in for a terminal here.
func TestIsTerminalDumb(t *testing.T) {
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	t.Setenv("TERM", "xterm-256color")

	if !isTerminal(f) {
		t.Fatal("a character device with TERM=xterm-256color isn't a terminal")
	}

	t.Setenv("TERM", "dumb")

	if isTerminal(f) {
		t.Error("TERM=dumb counts as a terminal that handles escape sequences")
	}

	if colorOn("auto", f) {
		t.Error("--color auto gives colours with TERM=dumb")
	}

	if !colorOn("always", f) {
		t.Error("--color always must win over TERM=dumb")
	}
}
