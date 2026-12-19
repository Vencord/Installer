//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package gui

import (
	path "path/filepath"
	"runtime"
	"slices"
	"vencordinstaller/installer"
	"vencordinstaller/log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) refresh() *installer.DiscordInstall {
	previous := a.selected.Peek()
	installs := installer.FindDiscords()
	a.installs.Set(installs)
	a.scanDenied.Set(installer.MacDiscordScanDenied)
	if previous == nil && a.custom.Peek() {
		return nil
	}
	match := installer.FindMatchingInstall(installs, previous)
	if match == nil && len(installs) > 0 {
		a.selected.Set(installs[0])
	} else {
		a.selected.Set(match)
	}
	return match
}

func (a *app) moveSelection(step int) {
	installs := a.installs.Peek()
	index := slices.Index(installs, a.selected.Peek())
	if index == -1 {
		index = len(installs)
	}
	index += step
	if index >= 0 && index < len(installs) {
		a.selected.Set(installs[index])
	} else if index == len(installs) && a.custom.Peek() {
		a.selected.Set(nil)
	}
}

func (a *app) installList() {
	ui.Shortcut(0, ui.KeyUp, func() { a.moveSelection(-1) })
	ui.Shortcut(0, ui.KeyDown, func() { a.moveSelection(1) })

	ui.Row().Style(s.NoShrink(true)).Children(func() {
		ui.Text("Select a Discord Install").Style(textSize(28), semibold, s.TextColor(fg1))
		ui.Spacer()
		secondaryButton("Refresh", func() { a.refresh() }).
			Style(small, s.Width(115), s.Height(34)).
			Disabled(a.busy).Tooltip("Re-scan for Discord installations")
	})
	ui.Box().Style(s.Height(1), s.Background(separator), s.MarginTop(10), s.MarginBottom(14), s.NoShrink(true))
	ui.Show(a.scanDenied, func() {
		callout("Permission denied while looking for Discord",
			fullDiskAccessNotice+"\n\nIf it's not listed, add Vencord Installer with (+), enable access, then click Refresh.",
			red, bgRed, fullDiskAccessButton)
	})
	ui.Dynamic(func() {
		installs := a.installs.Get()
		if len(installs) == 0 && !a.custom.Get() {
			a.emptyList()
		}
		for _, install := range installs {
			a.installRow(install)
		}
	})
	ui.Show(a.custom, func() {
		ui.Row().Style(s.Gap(10), s.NoShrink(true)).Children(func() {
			a.radio(nil, "Custom Install Location")
			secondaryButton("Browse...", a.pickLocation).
				Style(small, s.Width(115), s.Height(34)).
				Disabled(a.busy)
			ui.Dynamic(func() {
				if dir := a.location.Get(); dir != "" {
					folderLink(dir)
				}
			})
		})
	})
}

func (a *app) emptyList() {
	if !a.scanDenied.Get() {
		message := "No Discord installs found. You first need to install Discord."
		if runtime.GOOS == "linux" {
			message += " Snap is not supported."
		}
		ui.Text(message).Style(textSize(24))
	}
	ui.Checkbox(a.custom, "I am an advanced user and have Discord installed at a different location").
		Style(small, s.MarginTop(18))
}

func (a *app) radio(install *installer.DiscordInstall, label string) {
	radio := ui.RadioBase(a.selected, install).Group().Label(label).Style(s.Gap(5), s.Height(26))
	radio.Children(func() {
		ui.Box().Style(
			s.Width(25), s.Height(25), s.Radius(13), s.Background(bg3),
			s.GroupHover(s.Background(bg5)), s.GroupPressed(s.Background(bgCurrent)),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Show(func() bool { return a.selected.Get() == install }, func() {
				ui.Box().Style(s.Width(17), s.Height(17), s.Radius(9), s.Background(purple))
			})
		})
		ui.Text(label).Style(body, semibold)
	})
	ui.Watch(a.selected.Get, func(selected, _ *installer.DiscordInstall) {
		if selected == install {
			radio.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
	})
}

func (a *app) installRow(d *installer.DiscordInstall) {
	size := ui.Current().Size()
	badge := s.Of(small, semibold, s.NoShrink(true))
	ui.Row().Style(
		s.Gap(10), s.NoShrink(true), s.Wrap(func() bool { return size.Get().Width < 640 }),
	).Children(func() {
		a.radio(d, d.DisplayName())
		if d.IsPatched {
			ui.Text("[Vencord Installed]").Style(badge, s.TextColor(green))
		}
		if d.IsOpenAsar() {
			ui.Text("[OpenAsar]").Style(badge, s.TextColor(aqua))
		}
		if d.IsFlatpak {
			ui.Text("[Flatpak]").Style(badge, s.TextColor(blue))
		}
		folderLink(d.Path)
	})
}

func folderLink(dir string) {
	ui.Link(dir, "").
		Style(body, s.TextColor(grey1), s.SingleLine(true)).
		TooltipTruncated().
		OnClick(func() { openFolder(dir) })
}

func openFolder(dir string) {
	if runtime.GOOS == "darwin" && path.Ext(dir) == ".app" {
		dir = path.Join(dir, "Contents")
	}
	if err := mygo.Shell.OpenPath(dir); err != nil {
		log.Warn("Failed to open", dir, err)
	}
}

func (a *app) pickLocation() {
	opts := mygo.OpenDialogOptions{
		Parent:      mygo.CurrentWindow(),
		Title:       "Select Discord Install Folder",
		DefaultPath: a.location.Peek(),
		Directory:   true,
	}
	if runtime.GOOS == "darwin" {
		opts.Title = "Select Discord App"
		opts.Directory = false
		opts.Filters = []mygo.FileFilter{
			{Name: "Applications", Extensions: []string{"app"}},
		}
		if opts.DefaultPath != "" {
			opts.DefaultPath = path.Dir(opts.DefaultPath)
		}
	}

	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		a.dialog.Set(&dialog{
			title:   "Failed to select Discord install location",
			color:   red,
			details: err.Error(),
		})
		return
	}
	if len(paths) == 0 {
		return
	}

	a.location.Set(paths[0])
	a.selected.Set(nil)
}
