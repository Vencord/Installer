/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"os"
	path "path/filepath"
	"strings"
	"vencordinstaller/log"
)

var macosNames = map[string]string{
	"stable": "Discord.app",
	"ptb":    "Discord PTB.app",
	"canary": "Discord Canary.app",
	"dev":    "Discord Development.app",
}

func parseDiscordNew(p, branch string, isFlatpak bool) *DiscordInstall {
	return nil
}

func parseDiscord(p, branch string) *DiscordInstall {
	if !existsFile(p) {
		return nil
	}

	resources := path.Join(p, "/Contents/Resources")
	if !isResourcesFolderValid(resources) {
		return nil
	}

	if branch == "" {
		branch = getBranch(strings.TrimSuffix(p, ".app"))
	}

	return &DiscordInstall{
		Path:          p,
		Branch:        branch,
		resourcesPath: resources,
		IsPatched:     isResourcesFolderPatched(resources),
		IsFlatpak:     false,
	}
}

func FindDiscords() []*DiscordInstall {
	MacDiscordScanDenied = false
	var discords []*DiscordInstall
	applications := []string{
		"/Applications",
		path.Join(os.Getenv("HOME"), "Applications"),
	}
	supportBase := path.Join(os.Getenv("HOME"), "Library", "Application Support")

	for branch, dirname := range macosNames {
		branchDir := "discord" + branch
		if branch == "stable" {
			branchDir = "discord"
		}

		dir := path.Join(supportBase, branchDir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsPermission(err) {
				MacDiscordScanDenied = true
			}
			if !os.IsNotExist(err) {
				log.Scan.Warn("Failed to list Discord installs:", err)
			}
		}

		foundInSupport := false
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), "app-") {
				continue
			}

			p := path.Join(dir, entry.Name(), dirname)
			if discord := parseDiscord(p, branch); discord != nil {
				log.Scan.Debug("Found Discord install at", p)
				discords = append(discords, discord)
				foundInSupport = true
			}
		}

		if foundInSupport {
			continue
		}

		for _, base := range applications {
			p := path.Join(base, dirname)
			if discord := parseDiscord(p, branch); discord != nil {
				log.Scan.Debug("Found Discord install at", p)
				discords = append(discords, discord)
			}
		}
	}
	return discords
}

func preparePatch(di *DiscordInstall) {}

func fixOwnership(_ string) error {
	return nil
}

func CheckScuffedInstall() bool {
	return false
}
