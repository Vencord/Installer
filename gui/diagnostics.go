//go:build !cli

package gui

import (
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"vencordinstaller/buildinfo"
	"vencordinstaller/installer"
	"vencordinstaller/log"

	"github.com/egoist/mygo/ui"
)

const downloadHelp = supportURL + "/#Failed-to-install-the-latest-Vencord-builds-from-GitHub"

func (a *app) actionError(target *installer.DiscordInstall, kind action, err error) {
	verb, product, _ := strings.Cut(string(kind), " ")
	d := &dialog{
		title:   "Could not " + strings.ToLower(verb) + " " + product,
		color:   red,
		details: err.Error(),
		logs:    a.lastLog,
		target:  target,
		support: supportURL + "/#Failed-to-patch-this-Install",
		confirm: "Retry",
		cancel:  "Close",
		onConfirm: func() {
			selected := a.selected.Peek()
			if selected == nil || selected.Path != target.Path {
				ui.Current().Toast("The original installation is no longer available.")
				return
			}
			a.perform(kind)
		},
	}

	var download installer.DownloadError
	var dns *net.DNSError
	switch {
	case errors.Is(err, os.ErrPermission):
		switch runtime.GOOS {
		case "windows":
			d.message = "Fully quit Discord from the system tray, then retry."
		case "darwin":
			d.message = fullDiskAccessNotice
			d.extra = fullDiskAccessButton
		default:
			d.message = "Check that you have permission to change the files below. System-wide installations may require sudo."
		}
	case errors.Is(err, syscall.ENOSPC):
		d.message = "Free up some disk space, then retry."
	case errors.As(err, &dns):
		d.message = "Could not resolve the download server. Check your connection and DNS settings."
		d.support = downloadHelp
	case errors.As(err, &download):
		d.message = "Could not install the latest Vencord build. Check your network connection and retry."
		d.support = downloadHelp
	case strings.Contains(err.Error(), "Failed to grant Discord Flatpak access"):
		d.message = "Discord was patched but Flatpak access failed. Check Flatpak permissions, then repair Vencord."
	case kind == installOpenAsar || kind == removeOpenAsar:
		d.support = ""
	}
	a.dialog.Set(d)
}

var homeUser = regexp.MustCompile(`(?i)([/\\](?:home|users)[/\\])[^/\\:\r\n"]+`)
var queryString = regexp.MustCompile(`\?[^\s"]+`)

func (a *app) copyDiagnosticsButton(target *installer.DiscordInstall, title, details string, logs []log.Entry) {
	iconButton("content_copy", "Copy diagnostics", func() {
		info := a.release.Peek()
		var report strings.Builder
		fmt.Fprintf(&report, "OS: %s/%s\n", runtime.GOOS, runtime.GOARCH)
		fmt.Fprintf(&report, "Installer: %s (%s)\n", buildinfo.InstallerTag, buildinfo.InstallerGitHash)
		fmt.Fprintf(&report, "Vencord: %s (latest %s, dev %t)\n", info.installed, info.latest, installer.IsDevInstall)
		if target != nil {
			fmt.Fprintf(&report, "%s (Flatpak: %t, patched: %t, OpenAsar: %t)\n",
				target.DisplayName(), target.IsFlatpak, target.IsPatched, target.IsOpenAsar())
		}
		fmt.Fprintln(&report, title)
		fmt.Fprintln(&report, details)
		ui.Current().WriteClipboard(clipboardText(report.String(), logs, log.Info))
		ui.Current().Toast("Diagnostics copied")
	}).Tooltip("Copy versions, error and relevant logs with usernames hidden")
}

func clipboardText(header string, entries []log.Entry, minLevel log.Level) string {
	var report strings.Builder
	report.WriteString(header)
	for _, entry := range entries {
		if entry.Level < minLevel || strings.Contains(entry.Message, "with args") {
			continue
		}
		fmt.Fprintln(&report, entry)
	}

	text := homeUser.ReplaceAllString(report.String(), "${1}<user>")
	if user := os.Getenv("SUDO_USER"); user != "" {
		text = strings.ReplaceAll(text, " "+user+"\n", " <user>\n")
	}
	return queryString.ReplaceAllString(text, "?<redacted>")
}
