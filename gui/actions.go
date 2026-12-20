//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package gui

import (
	"vencordinstaller/installer"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type action string

const (
	install         action = "Install Vencord"
	update          action = "Update Vencord"
	repair          action = "Repair Vencord"
	uninstall       action = "Uninstall Vencord"
	installOpenAsar action = "Install OpenAsar"
	removeOpenAsar  action = "Uninstall OpenAsar"
)

func (a *app) busy() bool {
	return a.operation.Get() != nil
}

func (a *app) actions() {
	d := a.selected.Get()
	if d == nil {
		return
	}

	info := a.release.Get()
	issue := a.issues[d].Get()
	outdated := info.ready && info.failure == "" && !installer.IsDevInstall && info.installed != info.latest
	if issue != "" {
		ui.Row().Style(s.Gap(8), s.TextColor(yellow)).Children(func() {
			icon("warning", 20)
			ui.Text(issue).Style(small, s.MinWidth(0))
		})
	}

	add := func(kind action, glyph, tip string) ui.Element {
		b := iconButton(glyph, string(kind), func() { a.perform(kind) }).Style(s.Height(48))
		if kind == install || kind == repair || kind == update {
			if info.failure != "" {
				tip = "Retry fetching the Vencord release from GitHub first"
			} else if !info.ready {
				tip = "Waiting for the latest Vencord release..."
			}
			b.Disabled(!info.ready || info.failure != "")
		}
		if kind == uninstall || kind == removeOpenAsar {
			b.Style(s.TextColor(red), s.BorderColor(red.Alpha(0.5)), s.Hover(s.Background(bgRed)))
		}
		return b.Tooltip(tip)
	}

	ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
		var primary ui.Element
		switch {
		case !d.IsPatched:
			primary = add(install, "file_download", "Install Vencord on "+d.DisplayName())
		case issue != "" || !outdated:
			primary = add(repair, "build", "Reinstall Vencord and repair the Discord loader")
		default:
			primary = add(update, "file_download", "Download the latest build shared by all Vencord installs")
			add(repair, "build", "Download a fresh copy and repair the Discord loader")
		}
		primary.Style(
			s.Background(green), s.BorderWidth(0), s.TextColor(bg0),
			s.Hover(s.Background(green.Mix(bg1, 0.15))),
			s.Pressed(s.Background(green.Mix(bg1, 0.3))),
			s.Disabled(s.Background(bg3), s.TextColor(grey2)),
		)
		if d.IsPatched {
			add(uninstall, "delete", "Remove Vencord from "+d.DisplayName())
		}
		if issue != "" {
			iconButton("bug_report", "Troubleshoot", func() {
				a.dialog.Set(&dialog{
					title:   d.DisplayName() + " needs repair",
					color:   yellow,
					message: issue + "\n\nRepair reinstalls Vencord without deleting your settings or themes.",
					support: supportURL,
					extra: func() {
						a.copyDiagnosticsButton(d, "Checking installation", issue, nil)
					},
				})
			}).Style(s.Height(48))
		}
		ui.Spacer()
		if d.IsOpenAsar() {
			add(removeOpenAsar, "delete", "Restore Discord's original app.asar")
		} else {
			add(installOpenAsar, "extension", "Replace Discord's app.asar with OpenAsar").Style(s.TextColor(aqua))
		}
	})
}

func (kind action) availableFor(d *installer.DiscordInstall) bool {
	switch kind {
	case uninstall, update:
		return d.IsPatched
	case installOpenAsar:
		return !d.IsOpenAsar()
	case removeOpenAsar:
		return d.IsOpenAsar()
	default:
		return true
	}
}

func (a *app) perform(kind action) {
	if a.busy() {
		return
	}
	choice := a.refresh()
	if choice == nil {
		ui.Current().Toast("Discord installation no longer found. Select another installation.")
		return
	}
	if !kind.availableFor(choice) {
		ui.Current().Toast("Discord changed on disk. Check the refreshed installation before continuing.")
		return
	}
	if (kind == install || kind == repair) && installer.CheckScuffedInstall() {
		a.brokenInstall()
		return
	}
	if kind == installOpenAsar && !a.acceptedOpenAsar {
		a.confirmOpenAsar()
		return
	}

	// Patch a private copy while the list still shows the current install.
	target := *choice
	var op operation
	var work func() error
	switch kind {
	case install, repair:
		op.stage = "Patching " + target.DisplayName()
		op.downloadLabel = "Downloading Vencord"
		work = func() error { return target.Patch(op.download, kind == repair) }
	case update:
		op.stage = "Updating Vencord"
		op.downloadLabel = "Downloading Vencord"
		work = func() error { return op.download.UpdateBuilds() }
	case uninstall:
		op.stage = "Removing Vencord from " + target.DisplayName()
		work = target.Unpatch
	case installOpenAsar:
		op.stage = "Installing OpenAsar"
		op.downloadLabel = "Downloading OpenAsar"
		work = func() error { return target.InstallOpenAsar(op.download) }
	case removeOpenAsar:
		op.stage = "Restoring Discord's original app.asar"
		work = target.UninstallOpenAsar
	}

	a.run(&op, work, func(err error) {
		a.refresh()
		if kind == install || kind == repair || kind == update {
			info := a.release.Peek()
			info.installed = installer.InstalledHash
			a.release.Set(info)
		}
		if err != nil {
			a.actionError(choice, kind, err)
			return
		}
		a.postAction(&target, kind)
	})
}
