package installer

import (
	"path"
	"strings"
)

type DiscordInstall struct {
	Path          string // the base path
	Branch        string // canary / stable / ...
	IsPatched     bool
	IsFlatpak     bool
	resourcesPath string // app-{VERSION}/resources
	isOpenAsar    *bool
	relaunchInfo  *RunningDiscord
}

var branches = []string{"canary", "development", "ptb"}

func getBranch(name string) string {
	name = strings.ToLower(name)
	for _, branch := range branches {
		if strings.HasSuffix(name, branch) {
			return branch
		}
	}
	return "stable"
}

func (di *DiscordInstall) DisplayName() string {
	switch di.Branch {
	case "ptb":
		return "Discord PTB"
	case "canary":
		return "Discord Canary"
	case "dev", "development":
		return "Discord Development"
	default:
		return "Discord"
	}
}

var MacDiscordScanDenied bool

func isResourcesFolderValid(dir string) bool {
	return existsFile(path.Join(dir, "app.asar"))
}

func isResourcesFolderPatched(dir string) bool {
	return existsFile(path.Join(dir, "_app.asar"))
}

func ParseCustomInstall(dir string) *DiscordInstall {
	if install := parseDiscord(dir, ""); install != nil {
		return install
	}
	return parseDiscordNew(dir, "", strings.Contains(dir, "com.discordapp"))
}

func FindMatchingInstall(list []*DiscordInstall, target *DiscordInstall) *DiscordInstall {
	if target == nil {
		return nil
	}

	for _, install := range list {
		if install.Path == target.Path {
			return install
		}
	}

	for _, install := range list {
		if install.Branch == target.Branch && install.IsFlatpak == target.IsFlatpak {
			return install
		}
	}

	return nil
}
