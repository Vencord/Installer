/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2026 Vencord contributors
 */

package main

func downloadNotice() (string, string) {
	if VencordRepository != "Vendicated/Vencord" || InstallerRepository != "Vencord/Installer" {
		return "Community Phoenix Beta", "This is an unofficial community build with a limited set of native Phoenix plugins.\n" +
			"Builds and updates come from this fork's releases. Official Vencord support does not cover this beta."
	}
	return "Official Download Notice", "GitHub and vencord.dev are the only official places to get Vencord. Any other site claiming to be us is malicious.\n" +
		"If you downloaded from any other source, delete / uninstall everything immediately, run a malware scan, and change your Discord password."
}
