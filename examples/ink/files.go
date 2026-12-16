package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	ink "github.com/wwiinnddyy/myinkgo"
)

func loadInk(path string) (ink.Snapshot, error) {
	file, err := os.Open(path)
	if err != nil {
		return ink.Snapshot{}, err
	}
	snapshot, decodeErr := ink.Decode(file, ink.DecodeOptions{})
	closeErr := file.Close()
	if err := errors.Join(decodeErr, closeErr); err != nil {
		return ink.Snapshot{}, fmt.Errorf("open ink %q: %w", path, err)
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
			err = fmt.Errorf("save ink %q: %w", path, err)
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
	// Replacement consumed our temporary name. Do not remove it again: another
	// process could create a different file at that name after the rename.
	temp = ""
	return nil
}
