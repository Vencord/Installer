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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type dialog struct {
	title     string
	color     s.Color
	message   string
	details   string
	target    *installer.DiscordInstall
	logs      []log.Entry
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
		ui.Row().Style(s.Gap(10), s.TextColor(d.color)).Children(func() {
			if d.details != "" {
				icon("error", 28)
			} else if d.color == green {
				icon("check_circle", 28)
			}
			ui.Text(d.title).Style(textSize(30), semibold, s.MinWidth(0))
		})
		if d.message != "" {
			ui.Text(d.message).Style(body)
		}
		if d.support != "" {
			supportLink(d.support)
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
			button("OK", purple, closeDialog).Style(s.Width(120))
		} else {
			button(d.confirm, purple, func() {
				closeDialog()
				d.onConfirm()
			}).Style(s.MinWidth(125), s.PaddingX(24))
			secondaryButton(d.cancel, closeDialog).Style(s.Width(125))
		}
		if d.details != "" {
			a.copyDiagnosticsButton(d.target, d.title, d.details, d.logs)
		}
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
				openFolder(path.Join(os.Getenv("PROGRAMDATA"), os.Getenv("USERNAME")))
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
			"no support will be provided, join the OpenAsar Server instead!",
		confirm: "Accept and install",
		cancel:  "Cancel",
		onConfirm: func() {
			a.acceptedOpenAsar = true
			a.perform(installOpenAsar)
		},
	})
}

func (a *app) postAction(target *installer.DiscordInstall, kind action) {
	c := ui.Current()
	name := target.DisplayName()
	messages := map[action]string{
		install:         "Vencord installed",
		update:          "Vencord updated",
		repair:          "Vencord repaired",
		uninstall:       "Vencord uninstalled",
		installOpenAsar: "OpenAsar installed",
		removeOpenAsar:  "OpenAsar uninstalled",
	}
	message := messages[kind]
	if runtime.GOOS == "windows" {
		relaunched, err := target.RelaunchKilled()
		if err != nil {
			a.failure(message, "Please start "+name+" manually.", err)
			return
		}
		if relaunched {
			c.Toast(message + ". " + name + " restarted.")
			a.refresh()
			return
		}
	}

	if running := target.FindRunning(); running != nil {
		a.dialog.Set(&dialog{
			title:   message,
			color:   green,
			message: "Restart " + name + " now to apply the changes?",
			confirm: "Relaunch now",
			cancel:  "Not now",
			onConfirm: func() {
				op := &operation{stage: "Restarting " + name}
				a.run(op, func() error {
					return target.Relaunch(running)
				}, func(err error) {
					if err != nil {
						a.failure("Failed to relaunch Discord", "Please restart Discord manually.", err)
						return
					}
					c.Toast(name + " restarted")
					a.refresh()
				})
			},
		})
		return
	}

	c.ToastAction(message, "Launch "+name, func() {
		if a.busy() || target.FindRunning() != nil {
			return
		}
		if err := target.Launch(); err != nil {
			a.failure("Failed to launch "+name, "Please start Discord manually.", err)
			return
		}
		a.refresh()
	})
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
		title:     "Installer update available",
		color:     purple,
		message:   "Download the latest installer and restart it now?",
		confirm:   "Update now",
		cancel:    "Later",
		onConfirm: a.updateSelf,
	})
}

func (a *app) updateSelf() {
	op := &operation{
		downloadLabel: "Downloading Vencord Installer",
		stage:         "Updating Vencord Installer",
	}
	a.run(op, func() error {
		return installer.UpdateSelf(op.download)
	}, func(err error) {
		if err != nil {
			a.dialog.Set(&dialog{
				title:     "Failed to update installer",
				color:     red,
				details:   err.Error(),
				logs:      a.lastLog,
				confirm:   "Retry",
				cancel:    "Close",
				onConfirm: a.updateSelf,
				extra:     func() { urlLink("Download manually", installer.GetInstallerDownloadLink()) },
			})
		} else if err := installer.RelaunchSelf(); err != nil {
			a.failure("Failed to restart installer", "Please manually restart the installer.", err)
		}
	})
}
