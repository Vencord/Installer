// SPDX-License-Identifier: GPL-3.0
package main

import (
	"os"
	"path/filepath"
	"runtime"
)

func phoenixSetupDataDir() string {
	if directory := os.Getenv("VENCORD_PHOENIX_SETUP_DATA_DIR"); directory != "" {
		return directory
	}
	return BaseDir
}

func phoenixSetupRootForInstall(di *DiscordInstall) string {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || di == nil || (di.branch != "stable" && di.branch != "phoenix") {
		return ""
	}
	root := di.path
	if di.branch == "phoenix" {
		root = filepath.Dir(root)
	}
	if GetBranch(root) != "stable" {
		return ""
	}
	return resolvePath(root)
}
