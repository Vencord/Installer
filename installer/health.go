package installer

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	path "path/filepath"
	"strings"
	"time"
	"vencordinstaller/log"
)

func DataDir() string {
	return baseDir
}

func (di *DiscordInstall) InstallIssue() string {
	if !di.IsPatched {
		return ""
	}

	settings, err := appLauncherSettings(di.launcherSettingsPath())
	if err != nil {
		log.Scan.Warn("Failed to read Discord launcher settings:", err)
		return "Could not read Discord's launcher settings."
	}
	if settings != nil {
		return "Vencord doesn't support Discord Phoenix. Repair will switch back to the classic app."
	}

	if !IsDevInstall && !BuildsComplete() {
		return "Some Vencord files are missing or empty. Repair will download a fresh copy."
	}

	f, err := os.Open(path.Join(di.resourcesPath, "app.asar"))
	if err != nil {
		return "Discord's Vencord loader is missing or unreadable."
	}
	defer f.Close()
	loader, err := io.ReadAll(io.LimitReader(f, 64*1024))
	if err != nil || !bytes.Contains(loader, []byte(loaderScript(patcher))) {
		return "Discord's loader is damaged or points to a different Vencord installation."
	}
	if di.IsFlatpak {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		id := getFlatpakAppId(di.Path)
		access, err := exec.CommandContext(ctx, "flatpak", "info", "--file-access="+filesDir, id).Output()
		if err != nil {
			log.Scan.Warn("Failed to check Flatpak access", err)
		} else if strings.TrimSpace(string(access)) == "hidden" {
			return "Discord Flatpak cannot read Vencord's files. Repair will grant access."
		}
	}
	return ""
}
