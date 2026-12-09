//go:build diagnostic || no_brake_catalog

package store

import "io/fs"

// Release and diagnostic binaries omit the local development catalog.
type emptyBrakeCatalogFS struct{}

func (emptyBrakeCatalogFS) ReadFile(string) ([]byte, error) {
	return nil, fs.ErrNotExist
}

var packagedBrakeCatalogFS brakeCatalogFiles = emptyBrakeCatalogFS{}
