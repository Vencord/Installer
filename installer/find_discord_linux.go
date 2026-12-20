/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"errors"
	"io/fs"
	"os"
	"os/user"
	path "path/filepath"
	"slices"
	"strconv"
	"strings"
	"vencordinstaller/log"
)

var linuxDiscordNames = []string{
	"Discord",
	"DiscordPTB",
	"DiscordCanary",
	"DiscordDevelopment",
	"discord",
	"discordptb",
	"discordcanary",
	"discorddevelopment",
	"discord-ptb",
	"discord-canary",
	"discord-development",
	// Flatpak
	"com.discordapp.Discord",
	"com.discordapp.DiscordPTB",
	"com.discordapp.DiscordCanary",
	"com.discordapp.DiscordDevelopment",
}

var (
	home        string
	discordDirs []string
)

func init() {
	// If ran as root, the HOME environment variable will be that of root.
	// SUDO_USER and DOAS_USER tell us the actual user
	var sudoUser = os.Getenv("SUDO_USER")
	if sudoUser == "" {
		sudoUser = os.Getenv("DOAS_USER")
		if sudoUser != "" {
			_ = os.Setenv("SUDO_USER", sudoUser)
		}
	}
	if sudoUser != "" {
		if sudoUser == "root" {
			panic("VencordInstaller must not be run as the root user. Please rerun as normal user. Use sudo or doas to run as root.")
		}

		log.App.Debug("VencordInstaller was run with root privileges, actual user is", sudoUser)
		log.App.Debug("Looking up HOME of", sudoUser)

		u, err := user.Lookup(sudoUser)
		if err != nil {
			log.App.Warn("Failed to lookup HOME", err)
		} else {
			log.App.Debug("Actual HOME is", u.HomeDir)
			_ = os.Setenv("HOME", u.HomeDir)
		}
	} else if os.Getuid() == 0 {
		panic("VencordInstaller was run as root but neither SUDO_USER nor DOAS_USER are set. Please rerun me as a normal user, with sudo/doas, or manually set SUDO_USER to your username")
	}
	home = os.Getenv("HOME")

	discordDirs = []string{
		"/usr/share",
		"/usr/lib64",
		"/opt",
		path.Join(home, ".local/share"),
		path.Join(home, ".dvm"),
		"/var/lib/flatpak/app",
		path.Join(home, "/.local/share/flatpak/app"),
	}
}

func parseDiscordNew(p, branch string, isFlatpak bool) *DiscordInstall {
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
		IsFlatpak:     isFlatpak,
	}
}

func parseDiscord(p, _ string) *DiscordInstall {
	name := path.Base(p)

	needsFlatpakResolve := strings.Contains(p, "/flatpak/") && !strings.Contains(p, "/current/active/files/")
	if needsFlatpakResolve {
		branch, ok := strings.CutPrefix(name, "com.discordapp.Discord")
		if !ok {
			return nil
		}
		discordName := "discord"
		if branch != "" {
			discordName += "-" + strings.ToLower(branch)
		}
		p = path.Join(p, "current/active/files", discordName)
	}

	resources := path.Join(p, "resources")

	isPatched := false

	if isResourcesFolderValid(resources) {
		isPatched = isResourcesFolderPatched(resources)
	} else {
		return nil
	}

	return &DiscordInstall{
		Path:          p,
		Branch:        getBranch(name),
		resourcesPath: resources,
		IsPatched:     isPatched,
		IsFlatpak:     needsFlatpakResolve,
	}
}

func FindDiscords() []*DiscordInstall {
	var discords []*DiscordInstall
	for _, dir := range discordDirs {
		children, err := os.ReadDir(dir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				log.Scan.Warn("Error during readdir "+dir+":", err)
			}
			continue
		}

		for _, child := range children {
			name := child.Name()
			if !child.IsDir() || !slices.Contains(linuxDiscordNames, name) {
				continue
			}

			discordDir := path.Join(dir, name)
			if discord := parseDiscord(discordDir, ""); discord != nil {
				log.Scan.Debug("Found Discord install at", discordDir)
				discords = append(discords, discord)
			}
		}
	}

	for _, name := range []string{"discord", "discordcanary", "discordptb"} {
		discordDir := path.Join(home, ".config", name)
		if !existsFile(discordDir) {
			continue
		}
		if discord := parseDiscordNew(discordDir, getBranch(name), false); discord != nil {
			log.Scan.Debug("Found Discord install at", discordDir)
			discords = append(discords, discord)
		}
	}

	for _, name := range []string{"Discord", "DiscordCanary", "DiscordPTB"} {
		discordDir := path.Join(home, ".var/app", "com.discordapp."+name, "config/discord")
		if !existsFile(discordDir) {
			continue
		}
		if discord := parseDiscordNew(discordDir, getBranch(name), true); discord != nil {
			log.Scan.Debug("Found Discord install at", discordDir)
			discords = append(discords, discord)
		}
	}

	return discords
}

func preparePatch(di *DiscordInstall) {}

// fixOwnership fixes file ownership on Linux
func fixOwnership(p string) error {
	if os.Geteuid() != 0 {
		return nil
	}

	log.Files.Debug("Fixing Ownership of", p)

	sudoUser := os.Getenv("SUDO_USER")
	if sudoUser == "" {
		panic("SUDO_USER was empty. This point should never be reached")
	}

	log.Files.Debug("Looking up User", sudoUser)
	u, err := user.Lookup(sudoUser)
	if err != nil {
		log.Files.Error("Lookup failed:", err)
		return err
	}
	log.Files.Debug("Lookup successful, Uid", u.Uid, "Gid", u.Gid)
	// This conversion is safe because of the GOOS guard above
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)

	err = path.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
		if err == nil {
			err = os.Chown(path, uid, gid)
			log.Files.Debug("chown", u.Uid+":"+u.Gid, path+":", ternary(err == nil, "Success!", "Failed"))
		}
		return err
	})

	if err != nil {
		log.Files.Error("Failed to fix ownership:", err)
	}
	return err
}

func CheckScuffedInstall() bool {
	return false
}
