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
	custom     []string
	issues     map[*installer.DiscordInstall]*ui.Signal[string]
	scanDenied *ui.Signal[bool]

	release          *ui.Signal[releaseInfo]
	operation        *ui.Signal[*operation]
	lastLog          []log.Entry
	dialog           *ui.Signal[*dialog]
	acceptedOpenAsar bool
}

type releaseInfo struct {
	ready     bool
	failure   string
	latest    string
	installed string
}

func Run() {
	log.FatalIfErr(ui.RegisterFont(interRegularBytes, "Inter"))
	log.FatalIfErr(ui.RegisterFont(interSemiBoldBytes, "Inter"))
	mygo.App.SetName(windowTitle)
	mygo.App.WhenReady(func() {
		a := &app{
			installs:   ui.NewSignalFunc([]*installer.DiscordInstall(nil), slices.Equal[[]*installer.DiscordInstall]),
			selected:   ui.NewSignal[*installer.DiscordInstall](nil),
			scanDenied: ui.NewSignal(false),
			release:    ui.NewSignal(releaseInfo{}),
			operation:  ui.NewSignal[*operation](nil),
			dialog:     ui.NewSignal[*dialog](nil),
		}
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           windowTitle,
			Width:           900,
			Height:          640,
			MinWidth:        800,
			MinHeight:       580,
			UseContentSize:  true,
			BackgroundColor: "light-dark(#f5edca, #282828)",
			Content:         ui.View(a.view),
		})
		if err := win.SetIcon(iconBytes); err != nil {
			log.App.Warn("Failed to set application icon", err)
		}
		win.OnClose(func(e *mygo.CloseEvent) {
			if a.operation.Peek() != nil {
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
	c.Post(func() { a.refresh() })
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
		padding = 22
		gap     = 16
	)
	size := c.Size()
	tab := ui.NewSignal(0)
	showInstalls := func() bool { return tab.Get() == 0 }
	page := ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Padding(padding, 28), s.Gap(gap),
	)
	if installer.FilesDirErr == nil {
		page.OnFileDrop(a.addLocations)
	}
	zoomShortcuts(page)
	page.Focusable().FocusRing(false).Focus()
	page.Children(func() {
		top := ui.Column().Style(s.Gap(gap))
		top.Children(func() {
			a.header()
			ui.Show(showInstalls, a.installHeader)
		})

		panels := ui.TabPanels(tab, func() {
			if installer.FilesDirErr == nil {
				list := ui.ScrollView().Style(s.Grow(1))
				list.Children(func() { a.installList(list) })
			}
		}, logView).Style(s.Gap(14))

		bottom := ui.Column().Style(s.Gap(10), s.NoShrink(true))
		bottom.Children(func() {
			ui.Dynamic(func() {
				if op := a.operation.Get(); op != nil {
					op.view()
				} else if showInstalls() && installer.FilesDirErr == nil {
					a.actions()
				}
			})
			a.footer(tab)
		})

		// Cap the panel at the space left above the actions. At high zoom the page scrolls too.
		panels.Style(s.Height(func() s.Length {
			available := size.Get().Height - top.Size().Get().Height - bottom.Size().Get().Height
			minHeight := float32(140)
			if !showInstalls() {
				minHeight = 260
			}
			return s.Px(max(minHeight, available-2*padding-2*gap))
		}))
	})
	ui.DialogFor(a.dialog, a.showDialog)
}

func (a *app) installHeader() {
	ui.Show(func() bool { return a.release.Get().failure != "" }, a.githubError)
	if installer.FilesDirErr != nil {
		const title = "Failed to initialize Vencord data directory"
		details := installer.FilesDirErr.Error()
		callout(title, details+"\nResolve this error, then restart Vencord Installer.", red, bgRed, func() {
			a.copyDiagnosticsButton(nil, title, details, nil)
		})
		return
	}

	downloadNotice()
	a.listHeader()
}

func (a *app) waitForRelease(done <-chan error) {
	c := ui.Current()
	go func() {
		err := <-done
		info := releaseInfo{
			ready:     true,
			latest:    installer.LatestHash,
			installed: installer.InstalledHash,
		}
		if err != nil {
			info.failure = err.Error()
		}
		c.Post(func() { a.release.Set(info) })
	}()
}

func downloadNotice() {
	open := ui.NewSignal(false)
	ui.Column().Style(
		s.Background(bgYellow), s.Radius(10), s.NoShrink(true),
	).Children(func() {
		notice := ui.CollapsibleBase(open)
		notice.Trigger.Style(
			s.Padding(12, 16), s.Gap(10), s.TextColor(yellow), s.Cursor(s.CursorPointer),
			s.Radius(10), s.Hover(s.Background(yellow.Alpha(0.08))), colorTransition,
		).Children(func() {
			icon("warning", 22)
			ui.Text("Only download Vencord from GitHub or vencord.dev. Other sites are malicious.").
				Style(small, semibold, s.Grow(1), s.MinWidth(0))
			ui.Dynamic(func() {
				if open.Get() {
					icon("expand_less", 22)
				} else {
					icon("expand_more", 22)
				}
			})
		})
		notice.Panel(func(panel ui.Element) {
			panel.Style(s.Padding(0, 16, 14))
			ui.Text("If you downloaded Vencord from another source, delete or uninstall it immediately, run a malware scan, and change your Discord password.").Style(small)
		})
	})
}

func (a *app) githubError() {
	failure := a.release.Peek().failure
	callout("Failed to fetch release info from GitHub", failure, red, bgRed, func() {
		ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
			iconButton("refresh", "Retry", func() {
				a.release.Set(releaseInfo{})
				a.waitForRelease(installer.FetchGithubRelease())
			}).Disabled(a.busy)
			a.copyDiagnosticsButton(nil, "Checking for Vencord updates", failure, nil)
			urlLink("Download help", downloadHelp)
		})
	})
}

func (a *app) header() {
	ui.Row().Style(s.Gap(16), s.NoShrink(true)).Children(func() {
		icon, err := ui.DecodeBitmapScaled(iconBytes, 256)
		if err != nil {
			log.App.Warn("Failed to load application icon", err)
		} else {
			ui.Image(icon).Style(s.Width(60), s.Height(60), s.NoShrink(true))
		}
		ui.Column().Style(s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(windowTitle).Style(textSize(40), semibold, s.TextColor(purple), s.MinWidth(0))
				ui.Spacer()
				themeSwitcher()
			})
			ui.Row().Style(small, s.Gap(6), s.Wrap(true), s.MinHeight(22), s.TextColor(grey2)).Children(func() {
				ui.Dynamic(func() { metadata(a.release.Get()) })
			})
		})
	})
}

func commitLink(name, repo, hash string) {
	url := repo + "/commit/" + hash
	tip := "Open " + name + " commit " + hash + " on GitHub"
	urlLinkBase(hash, url, tip).Style(semibold)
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
	if (hasTag || hasHash) && (installer.IsDevInstall || !info.ready || info.failure != "" || hasLatest) {
		divider()
	}
	switch {
	case installer.IsDevInstall:
		ui.Text("Dev Install").Style(semibold, s.TextColor(yellow))
	case info.failure != "":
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

func (a *app) footer(tab *ui.Signal[int]) {
	c := ui.Current()
	ui.Row().Style(small, s.Gap(9), s.Wrap(true)).Children(func() {
		urlLink("vencord.dev", "https://vencord.dev")
		divider()
		urlLink("Support & FAQ", supportURL)
		divider()
		urlLink("GitHub", vencordRepo)
		ui.Spacer()

		dataDir := installer.DataDir()
		iconButton("folder_open", "Vencord data", func() {
			openFolder(dataDir)
		}).ContextMenu(folderMenu(dataDir)).Style(
			small, s.Height(34), s.BorderWidth(0), s.PaddingX(6), s.TextColor(blue),
		)

		divider()
		tabs := ui.Tabs(tab, "Installs", "Logs")
		for i := range 2 {
			tabs.Choice(i).Style(
				small, s.Padding(8, 10), s.Cursor(s.CursorPointer), colorTransition,
				s.TextColor(blue), s.Hover(s.Background(bg3)), s.Checked(s.TextColor(purple)),
			)
		}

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
