//go:build !windows

package main

import "os"

// enableANSI has nothing to do outside Windows: terminals there handle escape sequences.
func enableANSI(*os.File) func() { return func() {} }

// ansiEnabled is true outside Windows.
func ansiEnabled(*os.File) bool { return true }
