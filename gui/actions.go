//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package gui

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"vencordinstaller/installer"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type action int

const (
	idle action = iota
	install
	repair
	uninstall
	openAsar
)

func (a *app) busy() bool {
	return a.activeAction.Get() != idle
}

func (a *app) actions() {
	size := ui.Current().Size()
	columns := func() s.TrackList {
		width := size.Get().Width
		switch {
		case width < 430:
			return s.Repeat(1, s.Fr(1))
		case width < 780:
			return s.Repeat(2, s.Fr(1))
		default:
			return s.Repeat(4, s.Fr(1))
		}
	}
	ui.Box().Style(s.Columns(columns), s.Gap(10)).Children(func() {
		ui.Dynamic(func() {
			selected := a.selected.Get()
			noSelection := selected == nil && strings.TrimSpace(a.location.Get()) == ""
			info := a.release.Get()
			disabled := a.busy() || noSelection
			canInstall := !disabled && info.ready && !info.failed

			installTip := "Patch the selected Discord install with Vencord"
			repairTip := "Re-download the latest Vencord build and repair the selected install"
			switch {
			case info.failed:
				installTip = "Unavailable: failed to fetch Vencord release info from GitHub"
			case !info.ready:
				installTip = "Waiting for latest Vencord release info from GitHub..."
			case noSelection:
				installTip = "Select a Discord installation first"
			}
			if !canInstall {
				repairTip = installTip
			}

			add := func(kind action, label string, color s.Color, disabled bool, tip string) {
				if a.activeAction.Get() == kind {
					label = "Working..."
				}
				button(label, color, func() { a.perform(kind) }).
					Style(s.Height(52), s.MinWidth(0)).
					Disabled(disabled).Tooltip(tip).TooltipFollowsPointer()
			}
			add(install, "Install", green, !canInstall, installTip)
			add(repair, "Reinstall / Repair", blue, !canInstall, repairTip)
			add(uninstall, "Uninstall", red, disabled, "Remove Vencord from the selected Discord install")
			if selected != nil && selected.IsOpenAsar() {
				add(openAsar, "Uninstall OpenAsar", red, disabled, "Restore Discord's original app.asar")
			} else {
				label := "Install OpenAsar"
				if selected == nil {
					label = "(Un-)Install OpenAsar"
				}
				add(openAsar, label, aqua, disabled, "Install OpenAsar for faster startup & performance")
			}
		})
	})
}

func (a *app) chosenInstall() *installer.DiscordInstall {
	if a.selected.Peek() != nil {
		return a.refresh()
	}

	if d := installer.ParseCustomInstall(a.location.Peek()); d != nil {
		return d
	}
	a.dialog.Set(&dialog{
		title:   "Invalid Location",
		color:   yellow,
		message: "The specified location is not a valid Discord install.\nMake sure you select the base folder.\n\nHint: Discord snap is not supported. Use flatpak or .deb.",
	})
	return nil
}

func (a *app) perform(kind action) {
	choice := a.chosenInstall()
	if choice == nil {
		return
	}
	if (kind == install || kind == repair) && installer.CheckScuffedInstall() {
		a.brokenInstall()
		return
	}
	removeOpenAsar := kind == openAsar && choice.IsOpenAsar()
	if kind == openAsar && !removeOpenAsar && !a.acceptedOpenAsar {
		a.confirmOpenAsar()
		return
	}

	// Patch a private copy while the list still shows the current install.
	target := *choice
	c := ui.Current()
	a.activeAction.Set(kind)
	go func() {
		verb, err := runAction(&target, kind, removeOpenAsar)
		c.Post(func() {
			a.activeAction.Set(idle)
			a.refresh()
			if kind == install || kind == repair {
				info := a.release.Peek()
				info.installed = installer.InstalledHash
				a.release.Set(info)
			}
			if err != nil {
				a.actionError(verb, err)
				return
			}
			a.postAction(&target, kind, removeOpenAsar)
		})
	}()
}

func runAction(target *installer.DiscordInstall, kind action, removeOpenAsar bool) (string, error) {
	switch kind {
	case repair:
		if err := installer.DownloadBuilds(); err != nil {
			return "repair", err
		}
		return "patch", target.Patch()
	case install:
		return "patch", target.Patch()
	case uninstall:
		return "unpatch", target.Unpatch()
	case openAsar:
		if removeOpenAsar {
			return "uninstall OpenAsar from", target.UninstallOpenAsar()
		}
		return "install OpenAsar on", target.InstallOpenAsar()
	default:
		panic("unknown installer action")
	}
}

func (a *app) actionError(verb string, err error) {
	if _, ok := err.(installer.DownloadError); ok {
		a.dialog.Set(&dialog{
			title:   "Failed to install the latest Vencord builds from GitHub",
			color:   red,
			details: err.Error(),
			support: supportURL + "/#Failed-to-install-the-latest-Vencord-builds-from-GitHub",
		})
		return
	}
	if errors.Is(err, os.ErrPermission) {
		switch runtime.GOOS {
		case "windows":
			err = errors.New("Permission denied. Make sure your Discord is fully closed (from the tray)!")
		case "darwin":
			a.dialog.Set(&dialog{
				title:   "Insufficient Permissions",
				color:   yellow,
				message: fullDiskAccessNotice + "\n\nIf it's not listed, add Vencord Installer with (+) and enable access.",
				extra:   fullDiskAccessButton,
			})
			return
		default:
			err = errors.New("Permission denied. Maybe try running me as Administrator/Root?")
		}
	}
	a.dialog.Set(&dialog{
		title:   "Failed to " + verb + " this Install.",
		color:   red,
		details: err.Error(),
		support: supportURL + "/#Failed-to-patch-this-Install",
	})
}
