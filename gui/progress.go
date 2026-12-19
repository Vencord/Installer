//go:build !cli

package gui

import (
	"context"
	"errors"
	"time"
	"vencordinstaller/installer"
	"vencordinstaller/log"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type operation struct {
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
	log.StartCapture()
	a.operation.Set(op)
	go func() {
		err := work()
		c.Post(func() {
			a.lastLog = log.Captured()
			log.StopCapture()
			a.operation.Set(nil)
			if errors.Is(err, context.Canceled) {
				c.Toast("Download cancelled")
				return
			}
			done(err)
		})
	}()
}

func (op *operation) view() {
	c := ui.Current()
	downloading := ui.NewSignal(false)
	label := func() string {
		if downloading.Get() {
			return op.downloadLabel
		}
		return op.stage
	}
	details := ui.NewSignal("")
	expanded := ui.NewSignal(false)

	var stop func()
	var tick func()
	tick = func() {
		stop = c.After(100*time.Millisecond, tick)
		if expanded.Peek() {
			details.Set(log.Captured())
		}
		if op.download != nil {
			downloading.Set(op.download.CanCancel())
		}
	}
	tick()
	ui.OnCleanup(func() { stop() })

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
