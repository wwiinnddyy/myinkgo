//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	inkKernel32     = syscall.NewLazyDLL("kernel32.dll")
	inkReplaceFileW = inkKernel32.NewProc("ReplaceFileW")
	inkMoveFileExW  = inkKernel32.NewProc("MoveFileExW")
)

func replaceInkFile(temp, path string) error {
	source, err := syscall.UTF16PtrFromString(temp)
	if err != nil {
		return err
	}
	destination, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	_, err = os.Lstat(path)
	if err == nil {
		// ReplaceFileW keeps an existing destination in place until Windows
		// replaces it; never delete the old document before this call.
		ok, _, callErr := inkReplaceFileW.Call(
			uintptr(unsafe.Pointer(destination)), uintptr(unsafe.Pointer(source)),
			0, 0, 0, 0,
		)
		if ok == 0 {
			return &os.LinkError{Op: "ReplaceFileW", Old: temp, New: path, Err: callErr}
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	// No REPLACE_EXISTING flag: if a destination appears concurrently, keep
	// that file rather than overwriting something we did not inspect.
	ok, _, callErr := inkMoveFileExW.Call(
		uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(destination)), 0,
	)
	if ok == 0 {
		return &os.LinkError{Op: "MoveFileExW", Old: temp, New: path, Err: callErr}
	}
	return nil
}
