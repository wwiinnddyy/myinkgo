//go:build !windows

package main

import "os"

func replaceInkFile(temp, path string) error {
	return os.Rename(temp, path)
}
