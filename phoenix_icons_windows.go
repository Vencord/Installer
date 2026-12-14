// SPDX-License-Identifier: GPL-3.0
package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

type phoenixIcon struct {
	group  []byte
	images [][]byte
}

func parsePhoenixIcon(data []byte) (*phoenixIcon, error) {
	if len(data) < 6 || len(data) > 4<<20 || binary.LittleEndian.Uint16(data) != 0 || binary.LittleEndian.Uint16(data[2:]) != 1 {
		return nil, errors.New("invalid channel icon")
	}
	n := int(binary.LittleEndian.Uint16(data[4:]))
	if n == 0 || n > 256 || 6+16*n > len(data) {
		return nil, errors.New("invalid channel icon directory")
	}
	icon := &phoenixIcon{group: make([]byte, 6+14*n)}
	copy(icon.group, data[:6])
	for i := 0; i < n; i++ {
		entry := data[6+i*16 : 6+(i+1)*16]
		size, offset := uint64(binary.LittleEndian.Uint32(entry[8:])), uint64(binary.LittleEndian.Uint32(entry[12:]))
		if size == 0 || offset < uint64(6+16*n) || offset+size > uint64(len(data)) {
			return nil, errors.New("channel icon image is out of bounds")
		}
		copy(icon.group[6+i*14:], entry[:12])
		binary.LittleEndian.PutUint16(icon.group[6+i*14+12:], uint16(i+1))
		icon.images = append(icon.images, data[offset:offset+size])
	}
	return icon, nil
}

// Called only on our verified, staged loader, never on Discord's executable.
func embedPhoenixLoaderIcon(loader, iconPath string) error {
	data, err := os.ReadFile(iconPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	icon, err := parsePhoenixIcon(data)
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(loader)
	if err != nil {
		return err
	}
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	begin := kernel.NewProc("BeginUpdateResourceW")
	update := kernel.NewProc("UpdateResourceW")
	end := kernel.NewProc("EndUpdateResourceW")
	handle, _, callErr := begin.Call(uintptr(unsafe.Pointer(name)), 0)
	runtime.KeepAlive(name)
	if handle == 0 {
		return fmt.Errorf("open staged loader resources: %w", callErr)
	}
	committed := false
	defer func() {
		if !committed {
			_, _, _ = end.Call(handle, 1)
		}
	}()
	write := func(kind, id uintptr, bytes []byte) error {
		ok, _, err := update.Call(handle, kind, id, 0, uintptr(unsafe.Pointer(&bytes[0])), uintptr(len(bytes)))
		runtime.KeepAlive(bytes)
		if ok == 0 {
			return err
		}
		return nil
	}
	for i, image := range icon.images {
		if err := write(3, uintptr(i+1), image); err != nil {
			return err
		}
	}
	if err := write(14, 1, icon.group); err != nil {
		return err
	}
	ok, _, callErr := end.Call(handle, 0)
	committed = true
	if ok == 0 {
		return fmt.Errorf("commit staged loader icon: %w", callErr)
	}
	// UpdateResource can discard the debug overlay while leaving obsolete COFF pointers.
	// The installed launcher has no use for a COFF symbol table.
	image, err := os.OpenFile(loader, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer image.Close()
	var dos [64]byte
	if _, err := image.ReadAt(dos[:], 0); err != nil {
		return err
	}
	if string(dos[:2]) != "MZ" {
		return errors.New("staged loader has no PE header")
	}
	nt := int64(binary.LittleEndian.Uint32(dos[60:]))
	var signature [4]byte
	if _, err := image.ReadAt(signature[:], nt); err != nil {
		return err
	}
	if string(signature[:]) != "PE\x00\x00" {
		return errors.New("staged loader has invalid PE signature")
	}
	_, err = image.WriteAt(make([]byte, 8), nt+12)
	return err
}
