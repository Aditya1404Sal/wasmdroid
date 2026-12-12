// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32                   = syscall.NewLazyDLL("kernel32.dll")
	getConsoleMode             = kernel32.NewProc("GetConsoleMode")
	setConsoleMode             = kernel32.NewProc("SetConsoleMode")
	getConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
)

const enableVirtualTerminalProcessing = 0x0004

// CONSOLE_SCREEN_BUFFER_INFO: the buffer's size, the cursor, the attributes, the window's edges, the largest window.
type consoleScreenBufferInfo struct {
	size, cursor             [2]int16
	attributes               uint16
	left, top, right, bottom int16
	maxWindow                [2]int16
}

// terminalOut tells whether f is a console that takes escape sequences (it turns them on) and its width in columns;
// restore gives the console its mode back.
func terminalOut(f *os.File) (terminal bool, width int, restore func()) {
	restore = func() {}
	h := f.Fd()
	var mode uint32
	if ok, _, _ := getConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode))); ok == 0 {
		return false, 0, restore // a pipe or a file
	}
	if mode&enableVirtualTerminalProcessing == 0 {
		if ok, _, _ := setConsoleMode.Call(h, uintptr(mode|enableVirtualTerminalProcessing)); ok == 0 {
			return false, 0, restore // a console without escape sequences: the plain lines
		}
		restore = func() { setConsoleMode.Call(h, uintptr(mode)) }
	}
	var info consoleScreenBufferInfo
	if ok, _, _ := getConsoleScreenBufferInfo.Call(h, uintptr(unsafe.Pointer(&info))); ok != 0 {
		width = int(info.right - info.left + 1)
	}
	return true, width, restore
}
