package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	ink "github.com/wwiinnddyy/myinkgo"
)

func loadInk(path string, opts ink.DecodeOptions) (ink.Snapshot, error) {
	file, err := os.Open(path)
	if err != nil {
		return ink.Snapshot{}, err
	}
	snapshot, decodeErr := ink.Decode(file, opts)
	closeErr := file.Close()
	if err := errors.Join(decodeErr, closeErr); err != nil {
		return ink.Snapshot{}, fmt.Errorf("打开墨迹 %q: %w", path, err)
	}
	return snapshot, nil
}

func saveInk(path string, snapshot ink.Snapshot) (err error) {
	file, err := os.CreateTemp(filepath.Dir(path), ".myinkgo-*")
	if err != nil {
		return err
	}
	temp := file.Name()
	defer func() {
		if file != nil {
			err = errors.Join(err, file.Close())
		}
		if temp != "" {
			err = errors.Join(err, os.Remove(temp))
		}
		if err != nil {
			err = fmt.Errorf("保存墨迹 %q: %w", path, err)
		}
	}()
	if err = ink.Encode(file, snapshot); err != nil {
		return err
	}
	if err = file.Sync(); err != nil {
		return err
	}
	err = file.Close()
	file = nil
	if err != nil {
		return err
	}
	if err = replaceInkFile(temp, path); err != nil {
		return err
	}
	temp = ""
	return nil
}
