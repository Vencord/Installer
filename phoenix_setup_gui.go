//go:build !cli

// SPDX-License-Identifier: GPL-3.0
package main

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	g "github.com/AllenDang/giu"
)

var phoenixSetupBusy atomic.Bool
var phoenixSetupText struct {
	sync.Mutex
	message string
}
var phoenixSetupCancel context.CancelFunc
var phoenixSetupCloseRequested bool
var phoenixSetupDone = make(chan struct {
	root string
	err  error
}, 1)

func closePhoenixSetupWindow() bool {
	if !phoenixSetupBusy.Load() {
		return true
	}
	phoenixSetupCloseRequested = true
	if phoenixSetupCancel != nil {
		phoenixSetupCancel()
	}
	return false
}

func startPhoenixSetup(root string) {
	if root == "" || !phoenixSetupBusy.CompareAndSwap(false, true) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	phoenixSetupCancel = cancel
	phoenixSetupText.Lock()
	phoenixSetupText.message = "Preparing Phoenix setup..."
	phoenixSetupText.Unlock()
	go func() {
		defer cancel()
		err := unlockPhoenix(ctx, root, func(message string) {
			phoenixSetupText.Lock()
			phoenixSetupText.message = message
			phoenixSetupText.Unlock()
			g.Update()
		})
		phoenixSetupDone <- struct {
			root string
			err  error
		}{root, err}
		g.Update()
	}()
}

func renderPhoenixSetup(di *DiscordInstall) g.Widget {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return g.Layout{}
	}
	select {
	case result := <-phoenixSetupDone:
		phoenixSetupBusy.Store(false)
		phoenixSetupCancel = nil
		refreshDiscords()
		if phoenixSetupCloseRequested {
			win.SetShouldClose(true)
			return g.Layout{}
		}
		if result.err != nil {
			title := "Phoenix setup failed"
			if errors.Is(result.err, context.Canceled) {
				title = "Phoenix setup cancelled"
			}
			ShowErrorModal(title, result.err.Error(), VencordRepoUrl+"/releases")
		} else {
			for index, item := range discords {
				candidate := item.(*DiscordInstall)
				if isPhoenixBranch(candidate.branch) && filepath.Clean(filepath.Dir(candidate.path)) == filepath.Clean(result.root) {
					radioIdx = index
					break
				}
			}
			ShowModal("Phoenix is ready", "Normal Discord shortcuts now launch Phoenix with Vencord.", "PhoenixSwitcher is enabled. See the native beta guide for available plugins and remaining compatibility differences.")
		}
	default:
	}
	root := phoenixSetupRootForInstall(di)
	if root == "" && !phoenixSetupBusy.Load() {
		return g.Layout{}
	}
	body := "Switch this Discord installation to Phoenix, install Vencord and launch it automatically. Discord may close and reopen."
	button := secondaryButton("Unlock Phoenix", scaled(170), scaled(36), root == "", "Select Discord Stable, PTB, Canary or their Phoenix installation. Uses Discord's updater and keeps normal Discord launch entries.", func() { startPhoenixSetup(root) })
	if phoenixSetupBusy.Load() {
		phoenixSetupText.Lock()
		body = phoenixSetupText.message
		phoenixSetupText.Unlock()
		if body == "" {
			body = "Preparing Phoenix setup..."
		}
		button = secondaryButton("Cancel Setup", scaled(170), scaled(36), false, "Stop setup after the current operation", func() {
			if phoenixSetupCancel != nil {
				phoenixSetupCancel()
			}
		})
	}
	return renderCalloutCard("PhoenixSetup", ThemeAccentBlue, ThemeBgVisualBlue, "Phoenix setup", body, button)
}
