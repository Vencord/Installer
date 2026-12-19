//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package gui

import (
	"os"
	path "path/filepath"
	"runtime"
	"vencordinstaller/installer"
	"vencordinstaller/log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type dialog struct {
	title     string
	color     s.Color
	message   string
	details   string
	support   string
	extra     func()
	confirm   string
	cancel    string
	onConfirm func()
}

func (a *app) showDialog(d *dialog, panel ui.Element) {
	zoomShortcuts(panel)
	panel.Label(d.title).Style(
		s.MaxWidth(640), s.MaxHeight(s.Fill), s.Padding(24, 28), s.Gap(16),
		s.Background(bgCurrent), s.BorderColor(border), s.Radius(14),
	)
	ui.ScrollView().Style(s.Gap(16)).Children(func() {
		ui.Text(d.title).Style(textSize(30), semibold, s.TextColor(d.color))
		if d.message != "" {
			ui.Text(d.message).Style(body)
		}
		if d.support != "" {
			supportLink(d.support, false)
		}
		if d.details != "" {
			ui.Text("Error Information").Style(small, semibold, s.TextColor(grey2))
			ui.Text(d.details).Style(
				small, s.TextColor(fg1), s.Padding(12, 14), s.Radius(10),
				s.Background(bg0), s.BorderColor(separator), s.BorderWidth(1),
			).Selectable()
		}
		if d.extra != nil {
			d.extra()
		}
	})
	closeDialog := func() { a.dialog.Set(nil) }
	ui.Row().Style(s.Gap(10), s.Wrap(true), s.NoShrink(true)).Children(func() {
		if d.onConfirm == nil {
			button("Ok", purple, closeDialog).Style(s.Width(120))
			return
		}
		button(d.confirm, purple, func() {
			closeDialog()
			d.onConfirm()
		}).Style(s.MinWidth(125), s.PaddingX(24))
		secondaryButton(d.cancel, closeDialog).Style(s.Width(125))
	})
}

const fullDiskAccessNotice = "Open Full Disk Access in System Settings.\n\n" +
	"If Vencord Installer is already listed, select it and click (-) to REMOVE it. " +
	"Just toggling the switch won't work.\n" +
	"Click (+) to add it back, enable access, then restart the installer."

func fullDiskAccessButton() {
	button("Open Settings", blue, func() {
		ui.Current().OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles")
	}).Style(s.Width(210))
}

func (a *app) brokenInstall() {
	a.dialog.Set(&dialog{
		title: "Hold On!",
		color: yellow,
		message: "You have a broken Discord Install.\n" +
			"Sometimes Discord decides to install to the wrong location for some reason!\n" +
			"You need to fix this before patching, otherwise Vencord will likely not work.\n\n" +
			"Use the below button to jump there and delete any folder called Discord or Squirrel.\n" +
			"If the folder is now empty, feel free to go back a step and delete that folder too.\n" +
			"Then see if Discord still starts. If not, reinstall it.",
		extra: func() {
			button("Take me there!", blue, func() {
				dir := path.Join(os.Getenv("PROGRAMDATA"), os.Getenv("USERNAME"))
				if err := mygo.Shell.OpenPath(dir); err != nil {
					log.Warn("Failed to open", dir, err)
				}
			}).Style(s.Width(210))
		},
	})
}

func (a *app) confirmOpenAsar() {
	a.dialog.Set(&dialog{
		title: "OpenAsar",
		color: purple,
		message: "OpenAsar is an open-source alternative of Discord desktop's app.asar.\n" +
			"Vencord is in no way affiliated with OpenAsar.\n" +
			"You're installing OpenAsar at your own risk. If you run into issues with OpenAsar, " +
			"no support will be provided, join the OpenAsar Server instead!\n\n" +
			"To install OpenAsar, press Accept and click 'Install OpenAsar' again.",
		confirm:   "Accept",
		cancel:    "Cancel",
		onConfirm: func() { a.acceptedOpenAsar = true },
	})
}

func (a *app) postAction(target *installer.DiscordInstall, kind action, removedOpenAsar bool) {
	d := &dialog{color: green}
	var fallback string
	switch kind {
	case install, repair:
		d.title = "Installed!"
		d.message = "Vencord was successfully installed!"
	case uninstall:
		d.title = "Uninstalled"
		d.color = purple
		d.message = "Vencord has been uninstalled!"
	case openAsar:
		if removedOpenAsar {
			d.title = "Successfully Uninstalled OpenAsar"
			d.color = purple
			d.message = "OpenAsar has been uninstalled!"
			fallback = "If Discord is still open, fully close it first. Then start it again and it should be back to stock!"
		} else {
			d.title = "Successfully Installed OpenAsar"
			d.message = "OpenAsar was successfully installed!"
			fallback = "If Discord is still open, fully close it first. Then start it again and verify OpenAsar installed successfully!"
		}
	}

	name := target.DisplayName()
	if runtime.GOOS == "windows" {
		relaunched, err := target.RelaunchKilled()
		if err != nil {
			log.Warn("Failed to relaunch", name+":", err)
			d.message += "\n\nFailed to automatically relaunch " + name + ": " + err.Error() + "\nPlease start it manually."
		} else if relaunched {
			d.message += "\n\n" + name + " has been automatically relaunched."
		} else if fallback != "" {
			d.message = fallback
		}
	} else if running := target.FindRunning(); running != nil {
		d.message += "\n\n" + name + " is currently running. Would you like to relaunch it now?"
		d.confirm = "Relaunch Now"
		d.cancel = "Not Now"
		d.onConfirm = func() {
			if err := target.Relaunch(running); err != nil {
				a.failure("Failed to relaunch Discord", "Please restart Discord manually.", err)
			}
		}
	} else if fallback != "" {
		d.message = fallback
	}
	a.dialog.Set(d)
}

func (a *app) failure(title, message string, err error) {
	a.dialog.Set(&dialog{
		title:   title,
		color:   red,
		message: message,
		details: err.Error(),
	})
}

func (a *app) promptUpdate() {
	a.dialog.Set(&dialog{
		title: "Your Installer is outdated!",
		color: purple,
		message: "Would you like to update now?\n\n" +
			"Once you press Update Now, the new installer will automatically be downloaded.\n" +
			"The installer will temporarily seem unresponsive. Just wait!\n" +
			"Once the update is done, the Installer will automatically reopen.\n\n" +
			"On macOS, auto-updates are not supported, so the download will open in your browser.",
		confirm: "Update Now",
		cancel:  "Later",
		onConfirm: func() {
			if runtime.GOOS == "darwin" {
				ui.Current().OpenURL(installer.GetInstallerDownloadLink())
				return
			}
			if err := installer.UpdateSelf(); err != nil {
				a.failure("Failed to update self!", "Please manually download the latest Installer.", err)
			} else if err := installer.RelaunchSelf(); err != nil {
				a.failure("Failed to restart self!", "Please manually restart the Installer.", err)
			}
		},
	})
}
