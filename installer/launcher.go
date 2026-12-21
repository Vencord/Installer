package installer

import (
	"errors"
	"os"
	path "path/filepath"
	"runtime"
	"strings"
)

func (di *DiscordInstall) launcherSettingsPath() string {
	versionDir := path.Dir(di.resourcesPath)
	if runtime.GOOS == "darwin" {
		versionDir = path.Dir(di.Path)
	}

	dir := di.Path
	if strings.HasPrefix(path.Base(versionDir), "app-") {
		dir = path.Dir(versionDir)
	}
	return path.Join(dir, "launcher_settings.toml")
}

// Return the updated settings only when the launcher currently selects Phoenix.
func appLauncherSettings(file string) ([]byte, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	lines := strings.SplitAfter(string(data), "\n")
	for i, line := range lines {
		entry, _, _ := strings.Cut(line, "#")
		if strings.HasPrefix(strings.TrimSpace(entry), "[") {
			break
		}
		key, value, ok := strings.Cut(entry, "=")
		if !ok || strings.TrimSpace(key) != "distribution" {
			continue
		}

		switch strings.TrimSpace(value) {
		case `"phoenix"`, "'phoenix'":
			lines[i] = strings.Replace(line, "phoenix", "app", 1)
			return []byte(strings.Join(lines, "")), nil
		}
		return nil, nil
	}
	return nil, nil
}
