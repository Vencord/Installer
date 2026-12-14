// SPDX-License-Identifier: GPL-3.0
package main

func isPhoenixBranch(branch string) bool {
	return branch == "phoenix" || branch == "phoenix-ptb" || branch == "phoenix-canary"
}
func phoenixBranch(channel string) string {
	if channel == "stable" {
		return "phoenix"
	}
	return "phoenix-" + channel
}
func phoenixChannel(branch string) string {
	switch branch {
	case "phoenix-ptb", "ptb":
		return "ptb"
	case "phoenix-canary", "canary":
		return "canary"
	default:
		return "stable"
	}
}
func phoenixExecutable(branch string) string {
	switch phoenixChannel(branch) {
	case "ptb":
		return "DiscordPTB.exe"
	case "canary":
		return "DiscordCanary.exe"
	default:
		return "Discord.exe"
	}
}
func phoenixBranchAt(root string) string {
	return phoenixBranch(GetBranch(root))
}
