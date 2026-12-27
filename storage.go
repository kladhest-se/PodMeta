package main

import (
	"os"
	"path/filepath"
)

func atomicFile(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".podmeta-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
