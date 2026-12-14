// SPDX-License-Identifier: GPL-3.0
package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestPhoenixLoaderIconResourceAndBounds(t *testing.T) {
	// A synthetic single-image ICO; resource bytes are preserved without decoding artwork.
	icon := make([]byte, 26)
	binary.LittleEndian.PutUint16(icon[2:], 1)
	binary.LittleEndian.PutUint16(icon[4:], 1)
	icon[6], icon[7] = 16, 16
	binary.LittleEndian.PutUint16(icon[10:], 1)
	binary.LittleEndian.PutUint16(icon[12:], 32)
	binary.LittleEndian.PutUint32(icon[14:], 4)
	binary.LittleEndian.PutUint32(icon[18:], 22)
	copy(icon[22:], []byte{1, 2, 3, 4})
	parsed, err := parsePhoenixIcon(icon)
	if err != nil || len(parsed.images) != 1 || len(parsed.group) != 20 {
		t.Fatal(parsed, err)
	}
	bad := append([]byte(nil), icon...)
	binary.LittleEndian.PutUint32(bad[18:], 0xfffffff0)
	if _, err := parsePhoenixIcon(bad); err == nil {
		t.Fatal("out of bounds icon accepted")
	}
	if _, err := parsePhoenixIcon(icon[:20]); err == nil {
		t.Fatal("truncated icon accepted")
	}
	root := t.TempDir()
	loader := filepath.Join(root, "owned-loader.exe")
	self, _ := os.Executable()
	executableBytes, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(loader, executableBytes, 0644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "app.ico")
	if err := os.WriteFile(file, icon, 0644); err != nil {
		t.Fatal(err)
	}
	before, err := pe.Open(loader)
	if err != nil {
		t.Fatal(err)
	}
	originalText, err := before.Section(".text").Data()
	before.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := embedPhoenixLoaderIcon(loader, file); err != nil {
		t.Fatal(err)
	}
	image, err := pe.Open(loader)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	optional := image.OptionalHeader.(*pe.OptionalHeader64)
	installedText, err := image.Section(".text").Data()
	if err != nil || !bytes.Equal(originalText, installedText) {
		t.Fatal("icon update changed executable instructions", err)
	}
	found := map[uint32]bool{}
	for _, section := range image.Sections {
		rva := optional.DataDirectory[2].VirtualAddress
		if rva < section.VirtualAddress || rva >= section.VirtualAddress+section.VirtualSize {
			continue
		}
		data, err := section.Data()
		if err != nil {
			t.Fatal(err)
		}
		root := data[rva-section.VirtualAddress:]
		count := int(binary.LittleEndian.Uint16(root[12:])) + int(binary.LittleEndian.Uint16(root[14:]))
		for i := 0; i < count; i++ {
			found[binary.LittleEndian.Uint32(root[16+8*i:])] = true
		}
	}
	if !found[3] || !found[14] {
		t.Fatal("loader icon/group resources missing", found)
	}
	if optional.DataDirectory[2].Size == 0 {
		t.Fatal("loader still has no icon resources")
	}
}
