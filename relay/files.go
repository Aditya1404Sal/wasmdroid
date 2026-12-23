// SPDX-License-Identifier: MIT
// Copyright (C) 2026 Aditya Salunkhe

package main

// install_app's file: checked here before anything is sent (an absolute path, a regular file, a package file's name, a
// zip's magic, at most 4 GiB), then its head and its bytes on the `file` channel, in parts of at most 64 KiB, waiting
// while the channel buffers more than fileHigh (share-wire.ts' sendParts rules). The path never leaves this computer.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// The file channel's buffered bytes: wait above fileHigh, go on at fileLow or under.
const fileHigh, fileLow = 4 << 20, 1 << 20

var packageExts = []string{".apk", ".apks", ".xapk", ".apkm"}

// fileStat is the open file's facts (a variable for the tests' sizes).
var fileStat = (*os.File).Stat

// packageFile is a checked package file, open for sending.
type packageFile struct {
	f      *os.File
	name   string
	size   int64
	sha256 string
	sent   atomic.Int64 // the bytes handed to the channel
}

func fileRefused(format string, a ...any) *AgentErr {
	return agentErr("file_refused", format, a...)
}

// openPackage checks install_app's path and reads the file's SHA-256; nothing is sent for a refused one.
func openPackage(path string) (*packageFile, *AgentErr) {
	if !filepath.IsAbs(path) {
		return nil, fileRefused("give the package file's absolute path")
	}
	name := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(name))
	if !oneOf(ext, packageExts) {
		return nil, fileRefused("install_app takes a .apk, .apks, .xapk or .apkm file")
	}
	if !fileNameOK(name) {
		return nil, fileRefused("the file's name has a character the phone does not take, or more than %d bytes: rename it", fileNameMax)
	}
	// The path's own facts first: a link to a device is not a file.
	if st, err := os.Stat(path); err != nil {
		return nil, fileRefused("this computer has no file at that path, or it may not be read")
	} else if !st.Mode().IsRegular() {
		return nil, fileRefused("the path is not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fileRefused("the file may not be read")
	}
	p, aerr := checkPackage(f, name)
	if aerr != nil {
		f.Close()
		return nil, aerr
	}
	return p, nil
}

// checkPackage checks the open file itself (what is read is what was checked) and hashes it.
func checkPackage(f *os.File, name string) (*packageFile, *AgentErr) {
	st, err := fileStat(f)
	if err != nil || !st.Mode().IsRegular() {
		return nil, fileRefused("the path is not a regular file")
	}
	if st.Size() > fileMax {
		return nil, fileRefused("the file has more than 4 GiB")
	}
	magic := make([]byte, 4)
	if _, err := io.ReadFull(f, magic); err != nil || !bytes.Equal(magic, []byte("PK\x03\x04")) {
		return nil, fileRefused("the file is not a package (an Android package is a zip file)")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, fileRefused("the file may not be read")
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil || n != st.Size() {
		return nil, fileRefused("the file changed while it was read")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, fileRefused("the file may not be read")
	}
	return &packageFile{f: f, name: name, size: n, sha256: hex.EncodeToString(h.Sum(nil))}, nil
}

func (p *packageFile) Close() { p.f.Close() }

// args are the call's arguments on the wire: the name, size and SHA-256, never the path.
func (p *packageFile) args() map[string]any {
	return map[string]any{"name": p.name, "size": p.size, "sha256": p.sha256}
}

// fileChannel is what sending a file uses of the `file` data channel.
type fileChannel interface {
	Send([]byte) error
	SendText(string) error
	BufferedAmount() uint64
	SetBufferedAmountLowThreshold(uint64)
	OnBufferedAmountLow(func())
}

var errFileChanged = errors.New("the file changed while it was sent")

// sendFile sends the head and then the bytes in parts of at most partMax, waiting while more than fileHigh is
// buffered; it stops when ctx does.
func sendFile(ctx context.Context, ch fileChannel, call int64, p *packageFile) error {
	low := make(chan struct{}, 1)
	ch.SetBufferedAmountLowThreshold(fileLow)
	ch.OnBufferedAmountLow(func() {
		select {
		case low <- struct{}{}:
		default:
		}
	})
	if err := ch.SendText(string(encodeWire(fileHead{"file", call, p.name, p.size, p.sha256}))); err != nil {
		return err
	}
	buf := make([]byte, partMax)
	var sent int64
	for sent < p.size {
		for ch.BufferedAmount() > fileHigh {
			select {
			case <-low:
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(p.f, buf[:min(int64(partMax), p.size-sent)])
		if err != nil {
			return errFileChanged
		}
		if err := ch.Send(buf[:n]); err != nil {
			return err
		}
		sent += int64(n)
		p.sent.Store(sent)
	}
	return nil
}

// tooSlow is install_app's answer when its file was not all sent within the call.
func (p *packageFile) tooSlow() *AgentErr {
	return agentErr("timeout", "the file did not finish sending within the call (%s of %s MB sent): this link is too slow for a file this big", megabytes(p.sent.Load()), megabytes(p.size))
}

// megabytes is n in MB with one decimal at most.
func megabytes(n int64) string {
	return strconv.FormatFloat(float64((n+50_000)/100_000)/10, 'f', -1, 64)
}
