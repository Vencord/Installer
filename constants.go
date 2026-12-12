/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package main

import (
	"net/url"
	"vencordinstaller/buildinfo"
)

// Release builders can select a fork/channel using -ldflags -X without changing upstream defaults.
var VencordRepository = "Vendicated/Vencord"
var InstallerRepository = "Vencord/Installer"
var ReleaseChannel = ""

func releaseAPI(repository string) string {
	base := "https://api.github.com/repos/" + repository + "/releases/"
	if ReleaseChannel == "" {
		return base + "latest"
	}
	return base + "tags/" + url.PathEscape(ReleaseChannel)
}

func releaseFallback(repository, official, fallback string) string {
	if repository == official && ReleaseChannel == "" {
		return fallback
	}
	return releaseAPI(repository)
}

var ReleaseUrl = releaseAPI(VencordRepository)
var ReleaseUrlFallback = releaseFallback(VencordRepository, "Vendicated/Vencord", "https://vencord.dev/releases/vencord")
var InstallerReleaseUrl = releaseAPI(InstallerRepository)
var InstallerReleaseUrlFallback = releaseFallback(InstallerRepository, "Vencord/Installer", "https://vencord.dev/releases/installer")

var PhoenixReleaseUrl = ReleaseUrl

var UserAgent = "VencordInstaller/" + buildinfo.InstallerGitHash + " (https://github.com/Vencord/Installer)"

var LinuxDiscordNames = []string{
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
