package main

import (
	"os"
	"syscall"
)

// Winsock WSAECONNREFUSED (syscall.ECONNREFUSED is a synthetic value on Windows).
const accountConnRefused = syscall.Errno(10061)

func openAccountLock(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// No file sharing. Windows releases the exclusive handle on close or exit.
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}
