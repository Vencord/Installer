package main

import "path"

var macDiscordScanDenied bool

func isResourcesFolderValid(dir string) bool {
	return ExistsFile(path.Join(dir, "app.asar"))
}

func isResourcesFolderPatched(dir string) bool {
	return ExistsFile(path.Join(dir, "_app.asar"))
}

func findMatchingInstall(list []any, target *DiscordInstall) (*DiscordInstall, int) {
	if target == nil {
		return nil, -1
	}

	for i, d := range list {
		install := d.(*DiscordInstall)
		if install.path == target.path {
			return install, i
		}
	}

	for i, d := range list {
		install := d.(*DiscordInstall)
		if install.branch == target.branch && install.isFlatpak == target.isFlatpak {
			return install, i
		}
	}

	return nil, -1
}

// sortClassicFirst stable-sorts so classic Electron installs come before
// Phoenix installs. Callers that auto-pick by branch (e.g. promptDiscord
// with --branch auto) then never silently select a Phoenix install when a
// patchable one exists. Phoenix installs remain selectable explicitly.
func sortClassicFirst(list []any) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0; j-- {
			prev := list[j-1].(*DiscordInstall)
			cur := list[j].(*DiscordInstall)
			if prev.isPhoenix && !cur.isPhoenix {
				list[j-1], list[j] = list[j], list[j-1]
			} else {
				break
			}
		}
	}
}
