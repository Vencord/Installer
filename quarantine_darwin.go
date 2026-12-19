/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2026 Vendicated and Vencord contributors
 */

package main

import (
	"os"
	path "path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

const quarantineAttribute = "com.apple.quarantine"

func isQuarantined(bundle *os.File) (bool, error) {
	_, err := unix.Fgetxattr(int(bundle.Fd()), quarantineAttribute, nil)
	if err == unix.ENOATTR {
		return false, nil
	}
	return err == nil, err
}

func (di *DiscordInstall) withQuarantinePreserved(patch func() error) error {
	bundlePath := resolvePath(di.path)
	if !strings.EqualFold(path.Ext(bundlePath), ".app") {
		return patch()
	}

	bundle, err := os.Open(bundlePath)
	if err != nil {
		Log.Warn("Failed to open Discord bundle to check quarantine:", err)
		return patch()
	}
	defer bundle.Close()

	before, err := isQuarantined(bundle)
	if err != nil {
		Log.Warn("Failed to check quarantine before patching", di.path, err)
		return patch()
	}

	if err := patch(); err != nil {
		return err
	}

	after, err := isQuarantined(bundle)
	if err != nil {
		Log.Warn("Failed to check quarantine after patching", di.path, err)
		return nil
	}
	if !before && after {
		err := unix.Fremovexattr(int(bundle.Fd()), quarantineAttribute)
		if err != nil && err != unix.ENOATTR {
			Log.Warn("Failed to clear quarantine added while patching", di.path, err)
		}
	}
	return nil
}
