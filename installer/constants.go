/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"vencordinstaller/buildinfo"
)

const releaseUrl = "https://api.github.com/repos/Vendicated/Vencord/releases/latest"
const releaseUrlFallback = "https://vencord.dev/releases/vencord"
const installerReleaseUrl = "https://api.github.com/repos/Vencord/Installer/releases/latest"
const installerReleaseUrlFallback = "https://vencord.dev/releases/installer"

var userAgent = "VencordInstaller/" + buildinfo.InstallerGitHash + " (https://github.com/Vencord/Installer)"
