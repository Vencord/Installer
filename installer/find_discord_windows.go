/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"errors"
	"os"
	path "path/filepath"
	"strings"
	"sync"
	"vencordinstaller/log"
)

var windowsNames = map[string]string{
	"stable": "Discord",
	"ptb":    "DiscordPTB",
	"canary": "DiscordCanary",
	"dev":    "DiscordDevelopment",
}

var killLock sync.Mutex

func parseDiscordNew(p, branch string, isFlatpak bool) *DiscordInstall {
	return nil
}

func parseDiscord(p, branch string) *DiscordInstall {
	entries, err := os.ReadDir(p)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Scan.Warn("Error during readdir "+p+":", err)
		}
		return nil
	}

	isPatched := false
	resourcesPath := ""
	for _, dir := range entries {
		if dir.IsDir() && strings.HasPrefix(dir.Name(), "app-") {
			resources := path.Join(p, dir.Name(), "resources")
			if !existsFile(resources) {
				continue
			}
			if resources > resourcesPath {
				resourcesPath = resources
				isPatched = isResourcesFolderPatched(resources)
			}
		}
	}

	if resourcesPath == "" {
		return nil
	}

	if branch == "" {
		branch = getBranch(p)
	}

	return &DiscordInstall{
		Path:          p,
		Branch:        branch,
		resourcesPath: resourcesPath,
		IsPatched:     isPatched,
		IsFlatpak:     false,
	}
}

func FindDiscords() []*DiscordInstall {
	var discords []*DiscordInstall

	appData := os.Getenv("LOCALAPPDATA")
	if appData == "" {
		log.Scan.Error("%LOCALAPPDATA% is empty")
		return discords
	}

	for branch, dirname := range windowsNames {
		p := path.Join(appData, dirname)
		if discord := parseDiscord(p, branch); discord != nil {
			log.Scan.Debug("Found Discord install at", p)
			discords = append(discords, discord)
		}
	}
	return discords
}

func preparePatch(di *DiscordInstall) {
	killLock.Lock()
	defer killLock.Unlock()

	info := di.findRunningInstance()
	if info == nil {
		log.Process.Debug("No running Discord process found for", di.Path)
		return
	}

	if di.relaunchInfo == nil {
		di.relaunchInfo = info
	}

	log.Process.Debug("Stopping running Discord instance at", di.Path, "pids:", info.pids)
	if err := killRunningInstance(di, info); err != nil {
		log.Process.Warn("Failed to stop Discord:", err)
	}
}

func fixOwnership(_ string) error {
	return nil
}

// https://github.com/Vencord/Installer/issues/9

func CheckScuffedInstall() bool {
	username := os.Getenv("USERNAME")
	programData := os.Getenv("PROGRAMDATA")
	for _, discordName := range windowsNames {
		if existsFile(path.Join(programData, username, discordName)) {
			return true
		}
	}
	return false
}
