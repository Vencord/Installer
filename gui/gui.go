//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package gui

import (
	"fmt"
	"math"
	"slices"
	"vencordinstaller/buildinfo"
	"vencordinstaller/installer"
	"vencordinstaller/log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	windowTitle   = "Vencord Installer"
	vencordRepo   = "https://github.com/Vendicated/Vencord"
	installerRepo = "https://github.com/Vencord/Installer"
	supportURL    = "https://vencord.dev/support"
)

type app struct {
	installs   *ui.Signal[[]*installer.DiscordInstall]
	selected   *ui.Signal[*installer.DiscordInstall]
	custom     *ui.Signal[bool]
	location   *ui.Signal[string]
	scanDenied *ui.Signal[bool]

	release          *ui.Signal[releaseInfo]
	activeAction     *ui.Signal[action]
	dialog           *ui.Signal[*dialog]
	acceptedOpenAsar bool
}

type releaseInfo struct {
	ready     bool
	failed    bool
	latest    string
	installed string
}

func Run() {
	log.FatalIfErr(ui.RegisterFont(interRegularBytes, "Inter"))
	log.FatalIfErr(ui.RegisterFont(interSemiBoldBytes, "Inter"))
	mygo.App.SetName(windowTitle)
	mygo.App.WhenReady(func() {
		a := &app{
			installs:     ui.NewSignalFunc([]*installer.DiscordInstall(nil), slices.Equal[[]*installer.DiscordInstall]),
			selected:     ui.NewSignal[*installer.DiscordInstall](nil),
			custom:       ui.NewSignal(false),
			location:     ui.NewSignal(""),
			scanDenied:   ui.NewSignal(false),
			release:      ui.NewSignal(releaseInfo{}),
			activeAction: ui.NewSignal(idle),
			dialog:       ui.NewSignal[*dialog](nil),
		}
		a.refresh()
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           windowTitle,
			Width:           1200,
			Height:          800,
			MinWidth:        800,
			MinHeight:       580,
			UseContentSize:  true,
			BackgroundColor: "#282828",
			Content:         ui.View(a.view),
		})
		if err := win.SetIcon(iconBytes); err != nil {
			log.Warn("Failed to set application icon", err)
		}
		win.OnClose(func(e *mygo.CloseEvent) {
			if a.activeAction.Peek() != idle {
				e.PreventDefault()
			}
		})
	})
	log.FatalIfErr(mygo.App.Run())
}

func (a *app) view() {
	c := ui.Current()
	applyTheme(c)
	a.waitForRelease(installer.InitGithubDownloader())
	if buildinfo.InstallerTag != buildinfo.VersionUnknown && installer.FilesDirErr == nil {
		updatePending := ui.NewSignal(false)
		go func() {
			if <-installer.SelfUpdateCheckDoneChan && installer.CanUpdateSelf() {
				c.Post(func() { updatePending.Set(true) })
			}
		}()
		ui.Watch(func() bool {
			return updatePending.Get() && !a.busy() && a.dialog.Get() == nil
		}, func(ready, _ bool) {
			if ready {
				updatePending.Set(false)
				a.promptUpdate()
			}
		})
	}

	const (
		padding   = 28
		gap       = 32
		actionGap = 34
	)
	size := c.Size()
	page := ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Padding(padding, 36), s.Gap(gap),
	)
	zoomShortcuts(page)
	page.Focusable().FocusRing(false).Focus()
	page.Children(func() {
		top := ui.Column().Style(s.Gap(gap))
		top.Children(func() {
			a.header()
			ui.Show(func() bool { return a.release.Get().failed }, a.githubError)
			if installer.FilesDirErr != nil {
				callout("Failed to initialize Vencord data directory",
					"Error: Failed to create "+installer.FilesDirErr.Error()+"\nResolve this error, then restart Vencord Installer.",
					red, bgRed, nil)
				return
			}

			callout("Official Download Notice",
				"GitHub and vencord.dev are the only official places to get Vencord. Any other site claiming to be us is malicious.\n"+
					"If you downloaded from any other source, delete / uninstall everything immediately, run a malware scan, and change your Discord password.",
				yellow, bgYellow, nil)
		})
		if installer.FilesDirErr != nil {
			return
		}

		list := ui.ScrollView().Style(s.Gap(8))
		list.Children(a.installList)
		bottom := ui.Column().Style(s.Gap(10), s.MarginTop(actionGap-gap))
		bottom.Children(func() {
			a.actions()
			footer()
		})

		// Cap the list at the space left above the actions. At high zoom the page scrolls too.
		list.Style(s.MaxHeight(func() s.Length {
			available := size.Get().Height - top.Size().Get().Height - bottom.Size().Get().Height
			return s.Px(max(140, available-2*padding-gap-actionGap))
		}))
	})
	ui.DialogFor(a.dialog, a.showDialog)
}

func (a *app) waitForRelease(done <-chan bool) {
	c := ui.Current()
	go func() {
		ok := <-done
		info := releaseInfo{
			ready:     true,
			failed:    !ok,
			latest:    installer.LatestHash,
			installed: installer.InstalledHash,
		}
		c.Post(func() { a.release.Set(info) })
	}()
}

func (a *app) githubError() {
	callout("Failed to fetch release info from GitHub",
		"Vencord build downloads are currently unavailable.", red, bgRed, func() {
			supportLink(supportURL, true)
			button("Retry", red, func() {
				a.release.Set(releaseInfo{})
				a.waitForRelease(installer.FetchGithubRelease())
			}).Style(small, s.Width(115), s.Height(34)).Tooltip("Retry fetching release info from GitHub")
		})
}

func (a *app) header() {
	ui.Row().Style(s.Gap(16), s.NoShrink(true)).Children(func() {
		icon, err := ui.DecodeBitmapScaled(iconBytes, 256)
		if err != nil {
			log.Warn("Failed to load application icon", err)
		} else {
			ui.Image(icon).Style(s.Width(60), s.Height(60), s.NoShrink(true))
		}
		ui.Column().Style(s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(windowTitle).Style(textSize(40), semibold, s.TextColor(purple))
			ui.Row().Style(small, s.Gap(6), s.Wrap(true), s.MinHeight(22), s.TextColor(grey2)).Children(func() {
				ui.Dynamic(func() { metadata(a.release.Get()) })
			})
		})
	})
}

func commitLink(name, repo, hash string) {
	link(hash, "Open "+name+" commit "+hash+" on GitHub", func() {
		ui.Current().OpenURL(repo + "/commit/" + hash)
	}).Style(semibold)
}

func divider() {
	ui.Text("|").Style(s.TextColor(grey0))
}

func metadata(info releaseInfo) {
	tag := buildinfo.InstallerTag
	hash := buildinfo.InstallerGitHash
	hasTag := tag != "" && tag != buildinfo.VersionUnknown
	hasHash := hash != "" && hash != buildinfo.VersionUnknown
	if hasTag {
		ui.Text("Installer " + tag)
	} else if hasHash {
		ui.Text("Installer")
	}
	if hasHash {
		commitLink("Installer", installerRepo, hash)
	}

	hasLatest := info.latest != "" && info.latest != "Unknown"
	if (hasTag || hasHash) && (installer.IsDevInstall || !info.ready || info.failed || hasLatest) {
		divider()
	}
	switch {
	case installer.IsDevInstall:
		ui.Text("Dev Install").Style(semibold, s.TextColor(yellow))
	case info.failed:
		ui.Text("Offline / Release fetch failed").Style(semibold, s.TextColor(red))
	case !info.ready:
		ui.Text("Checking latest Vencord build...").Style(s.TextColor(grey1))
	case hasLatest:
		ui.Text("Latest Vencord:")
		commitLink("Vencord", vencordRepo, info.latest)
		if info.installed == info.latest {
			ui.Text("(Up to date)").Style(s.TextColor(green))
		} else if info.installed != "" && info.installed != "None" {
			divider()
			ui.Text("Installed:")
			commitLink("installed Vencord", vencordRepo, info.installed)
		}
	}
}

func footer() {
	c := ui.Current()
	ui.Row().Style(small, s.Gap(9), s.Wrap(true)).Children(func() {
		urlLink("vencord.dev", "https://vencord.dev")
		divider()
		urlLink("Support & FAQ", supportURL)
		divider()
		urlLink("GitHub", vencordRepo)
		ui.Dynamic(func() {
			if c.Zoom() != 1 {
				divider()
				label := fmt.Sprintf("Zoom %.0f%% (Reset)", c.Zoom()*100)
				link(label, "Click or press Ctrl+0 to reset zoom", func() { c.SetZoom(1) })
			}
		})
	})
}

func zoomBy(steps int) {
	c := ui.Current()
	next := int(math.Round(float64(c.Zoom()*10))) + steps
	c.SetZoom(float32(max(7, min(20, next))) / 10)
}

func zoomShortcuts(container ui.Element) {
	container.OnScroll(wheelZoom).OnKey(func(event ui.KeyEvent) bool {
		if event.Mods&(ui.Ctrl|ui.Cmd) == 0 || event.Mods&ui.Alt != 0 {
			return false
		}
		switch event.Code {
		case ui.CodeNumpadAdd:
			zoomBy(1)
		case ui.CodeNumpadSubtract:
			zoomBy(-1)
		case ui.CodeNumpad0:
			ui.Current().SetZoom(1)
		default:
			return false
		}
		return true
	})
	register := func(mod ui.Modifiers) {
		ui.Shortcut(mod, ui.KeyEqual, func() { zoomBy(1) })
		ui.Shortcut(mod|ui.Shift, ui.KeyEqual, func() { zoomBy(1) })
		ui.Shortcut(mod, ui.KeyMinus, func() { zoomBy(-1) })
		ui.Shortcut(mod, ui.Key0, func() { ui.Current().SetZoom(1) })
	}
	register(ui.Ctrl)
	if ui.Cmd != ui.Ctrl {
		register(ui.Cmd)
	}
}

func wheelZoom(event ui.ScrollEvent) bool {
	if event.Mods&(ui.Ctrl|ui.Cmd) == 0 || event.Mods&ui.Alt != 0 || event.DY == 0 {
		return false
	}
	if event.DY < 0 {
		zoomBy(1)
	} else {
		zoomBy(-1)
	}
	return true
}
