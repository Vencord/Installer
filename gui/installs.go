//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package gui

import (
	"math"
	"os"
	path "path/filepath"
	"runtime"
	"slices"
	"strings"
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
		a.radio(nil, "Custom Install Location")
		a.customInput()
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
		ui.Link(d.Path, "").
			Style(body, s.TextColor(grey1), s.SingleLine(true)).
			TooltipTruncated().
			OnClick(func() { openFolder(d.Path) })
	})
}

func openFolder(dir string) {
	if runtime.GOOS == "darwin" && path.Ext(dir) == ".app" {
		dir = path.Join(dir, "Contents")
	}
	if err := mygo.Shell.OpenPath(dir); err != nil {
		log.Warn("Failed to open", dir, err)
	}
}

func (a *app) customInput() {
	matches := ui.NewSignalFunc([]string(nil), slices.Equal[[]string])
	var directory string
	var entries []os.DirEntry
	var next int
	var cycling bool

	updateMatches := func() {
		if cycling {
			return
		}
		value := a.location.Peek()
		next = 0
		if value == "" {
			matches.Set(nil)
			return
		}
		a.selected.Set(nil)
		dir, prefix := path.Split(value)
		if directory != dir || entries == nil {
			directory = dir
			entries, _ = os.ReadDir(path.Clean(dir))
		}

		var names []string
		prefix = strings.ToLower(prefix)
		for _, entry := range entries {
			if strings.HasPrefix(strings.ToLower(entry.Name()), prefix) {
				names = append(names, entry.Name())
			}
		}
		matches.Set(names)
	}

	input := ui.TextInput(a.location)
	input.Label("Custom Install Location").
		Placeholder("Enter path to your Discord install folder (Tab to autocomplete)").
		OnChange(updateMatches)
	input.Style(
		body, s.Height(44), s.MarginTop(14), s.Padding(12, 14), s.NoShrink(true),
		s.Background(bg0), s.BorderColor(border), s.BorderWidth(1), s.Radius(10),
	)
	input.OnKey(func(key ui.KeyEvent) bool {
		names := matches.Peek()
		if key.Key != ui.KeyTab || key.Mods != 0 || len(names) == 0 {
			return false
		}
		a.selected.Set(nil)
		cycling = true
		input.ReplaceText(0, math.MaxInt, directory+names[next])
		cycling = false
		next = (next + 1) % len(names)
		return true
	})
	ui.Show(func() bool { return len(matches.Get()) > 0 }, func() {
		key := func(name string) string { return name }
		ui.List(matches, key, func(name string, _ ui.ListRow) {
			ui.Button(name).Style(
				small, s.Justify(s.Start), s.Padding(4), s.BorderWidth(0),
				s.Background(s.Transparent), s.Hover(s.Background(bg5)),
			).KeepFocus().OnClick(func() {
				input.ReplaceText(0, math.MaxInt, path.Join(directory, name))
			})
		}).Style(
			s.Height(120), s.NoShrink(true), s.MarginTop(14), s.Padding(8, 10),
			s.Background(bg0), s.BorderColor(separator), s.BorderWidth(1), s.Radius(8),
		)
	})
}
