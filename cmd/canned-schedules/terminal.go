package main

import (
	"io"
	"os"
)

// isTerminal reports whether w is a terminal that handles escape sequences, so colours and watch's drawing in place
// work there: a character device, not TERM=dumb (Emacs shell buffers, some IDE consoles), and on Windows a console
// with ANSI processing on (enableANSI turns it on at start). When in doubt it says no, and the output stays plain.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}

	fi, err := f.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}

	if os.Getenv("TERM") == "dumb" {
		return false
	}

	return ansiEnabled(f)
}
