//go:build !windows

package api

import (
	"os"
	"path/filepath"
)

// Non-Windows development builds keep credentials in a private file.
func readSyncCredential(path string) ([]byte, error) { return os.ReadFile(path) }

func writeSyncCredential(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".sync-connection-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

func deleteSyncCredential(path string) error { return os.Remove(path) }
