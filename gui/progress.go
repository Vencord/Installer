//go:build !cli

package gui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"vencordinstaller/installer"
	"vencordinstaller/log"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type operation struct {
	logStart      int
	downloadLabel string
	stage         string
	download      *installer.Download
}

func (a *app) run(op *operation, work func() error, done func(error)) {
	c := ui.Current()
	if op.downloadLabel != "" {
		op.download = installer.NewDownload()
	}
	c.CloseToast("")
	op.logStart = log.LastID()
	a.operation.Set(op)
	go func() {
		err := work()
		c.Post(func() {
			a.lastLog = log.Since(op.logStart)
			a.operation.Set(nil)
			if errors.Is(err, context.Canceled) {
				log.Updates.Info("Download cancelled")
				c.Toast("Download cancelled")
				return
			}
			if err != nil {
				logged := slices.ContainsFunc(a.lastLog, func(entry log.Entry) bool {
					return entry.Level == log.Error && entry.Message == err.Error()
				})
				if !logged {
					log.App.Error(op.stage+":", err)
				}
			}
			done(err)
		})
	}()
}

func (op *operation) view() {
	downloading := ui.NewSignal(op.download != nil && op.download.CanCancel())
	label := func() string {
		if downloading.Get() {
			return op.downloadLabel
		}
		return op.stage
	}
	details := ui.NewSignal("")
	expanded := ui.NewSignal(false)

	lastID := op.logStart
	poll(func() {
		if id := log.LastID(); expanded.Peek() && id != lastID {
			lastID = id
			var text strings.Builder
			for _, entry := range log.Since(op.logStart) {
				fmt.Fprintln(&text, entry)
			}
			details.Set(text.String())
		}
		if op.download != nil {
			downloading.Set(op.download.CanCancel())
		}
	})

	panel := ui.Column().Style(s.Gap(10), s.NoShrink(true))
	panel.Children(func() {
		ui.Row().Style(s.Gap(10), s.Wrap(true), s.MinHeight(34)).Children(func() {
			ui.Spinner().Label(label).Style(s.TextColor(purple))
			ui.Text(label).Style(body, semibold)
			ui.Spacer()
			ui.Show(downloading, func() {
				secondaryButton("Cancel", op.download.Cancel).Style(small, s.Width(100), s.Height(34))
			})
		})
		ui.Collapsible("Show details", expanded, func() {
			ui.ScrollView().Style(s.Height(120), s.Background(bg0), s.Padding(10), s.Radius(8)).Children(func() {
				ui.Text(details).Style(small).Selectable()
			})
		})
	})
	panel.ScrollIntoView(ui.ScrollIntoViewOptions{})
}
