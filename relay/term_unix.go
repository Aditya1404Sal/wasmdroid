// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

//go:build !windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

// terminalOut tells whether f is a terminal and its width in columns (0 when unknown); restore undoes what it changed.
func terminalOut(f *os.File) (terminal bool, width int, restore func()) {
	var size struct{ rows, cols, xpixels, ypixels uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	return errno == 0, int(size.cols), func() {}
}
