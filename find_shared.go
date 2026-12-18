package main

import "path"

var macDiscordScanDenied bool

func isResourcesFolderValid(dir string) bool {
	return ExistsFile(path.Join(dir, "app.asar"))
}

func isResourcesFolderPatched(dir string) bool {
	return ExistsFile(path.Join(dir, "_app.asar"))
}

func findMatchingInstall(list []*DiscordInstall, target *DiscordInstall) (*DiscordInstall, int) {
	if target == nil {
		return nil, -1
	}

	for i, install := range list {
		if install.path == target.path {
			return install, i
		}
	}

	for i, install := range list {
		if install.branch == target.branch && install.isFlatpak == target.isFlatpak {
			return install, i
		}
	}

	return nil, -1
}
