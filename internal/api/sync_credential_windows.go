package api

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2 // Persist for this Windows user on this PC.
)

var (
	credentialDLL = windows.NewLazySystemDLL("advapi32.dll")
	credRead      = credentialDLL.NewProc("CredReadW")
	credWrite     = credentialDLL.NewProc("CredWriteW")
	credDelete    = credentialDLL.NewProc("CredDeleteW")
	credFree      = credentialDLL.NewProc("CredFree")
)

type windowsCredential struct {
	Flags, Type             uint32
	TargetName, Comment     *uint16
	LastWritten             windows.Filetime
	BlobSize                uint32
	Blob                    *byte
	Persist, AttributeCount uint32
	Attributes              unsafe.Pointer
	TargetAlias, UserName   *uint16
}

func syncCredentialTarget(path string) (*uint16, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256([]byte(strings.ToLower(path)))
	return windows.UTF16PtrFromString(fmt.Sprintf("LapDog Sync/%x", hash))
}

func readSyncCredential(path string) ([]byte, error) {
	target, err := syncCredentialTarget(path)
	if err != nil {
		return nil, err
	}
	var item *windowsCredential
	ok, _, err := credRead.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&item)))
	if ok == 0 {
		if errors.Is(err, windows.ERROR_NOT_FOUND) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	defer credFree.Call(uintptr(unsafe.Pointer(item)))
	return append([]byte(nil), unsafe.Slice(item.Blob, item.BlobSize)...), nil
}

func writeSyncCredential(path string, data []byte) error {
	target, err := syncCredentialTarget(path)
	if err != nil {
		return err
	}
	item := windowsCredential{
		Type: credTypeGeneric, TargetName: target, BlobSize: uint32(len(data)), Blob: &data[0], Persist: credPersistLocalMachine,
	}
	ok, _, err := credWrite.Call(uintptr(unsafe.Pointer(&item)), 0)
	runtime.KeepAlive(item)
	if ok == 0 {
		return err
	}
	return nil
}

func deleteSyncCredential(path string) error {
	target, err := syncCredentialTarget(path)
	if err != nil {
		return err
	}
	ok, _, err := credDelete.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0)
	if ok == 0 {
		if errors.Is(err, windows.ERROR_NOT_FOUND) {
			return os.ErrNotExist
		}
		return err
	}
	return nil
}
