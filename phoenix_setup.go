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
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || di == nil || (di.branch != "stable" && di.branch != "ptb" && di.branch != "canary" && !isPhoenixBranch(di.branch)) {
		return ""
	}
	root := di.path
	if isPhoenixBranch(di.branch) {
		root = filepath.Dir(root)
	}
	if GetBranch(root) == "development" {
		return ""
	}
	return resolvePath(root)
}
