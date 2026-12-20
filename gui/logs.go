//go:build !cli

package gui

import (
	"slices"
	"time"
	"vencordinstaller/log"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func poll(update func()) {
	c := ui.Current()
	const interval = 100 * time.Millisecond
	var stop func()
	var tick func()
	tick = func() {
		stop = c.After(interval, tick)
		update()
	}
	stop = c.After(interval, tick)
	ui.OnCleanup(func() { stop() })
}

func logView() {
	const all = "All categories"
	category := ui.NewSignal(all)
	debug := ui.NewSignal(true)
	history := ui.NewSignalFunc(log.Since(0), slices.Equal[[]log.Entry])
	poll(func() { history.Set(log.Since(0)) })

	categories := func() []string {
		options := []string{all}
		for _, entry := range history.Get() {
			name := string(entry.Category)
			if !slices.Contains(options, name) {
				options = append(options, name)
			}
		}
		slices.Sort(options[1:])
		return options
	}
	entries := ui.NewMemoFunc(func() []log.Entry {
		selected := category.Get()
		includeDebug := debug.Get()
		if selected == all && includeDebug {
			return history.Get()
		}

		var result []log.Entry
		for _, entry := range history.Get() {
			if selected != all && string(entry.Category) != selected {
				continue
			}
			if !includeDebug && entry.Level == log.Debug {
				continue
			}
			result = append(result, entry)
		}
		return result
	}, slices.Equal[[]log.Entry])

	ui.Row().Style(s.Gap(14), s.Wrap(true), s.NoShrink(true)).Children(func() {
		ui.Text("Session logs").Style(textSize(26), semibold, s.TextColor(fg1))
		ui.Spacer()
		ui.Select(category, categories).Label("Category").Style(small, s.Height(38), s.Width(166))
		ui.Checkbox(debug, "Show debug").Style(small)
		iconButton("content_copy", "Copy logs", func() {
			ui.Current().WriteClipboard(clipboardText("", entries.Get(), log.Debug))
			ui.Current().Toast("Logs copied")
		}).Disabled(func() bool { return len(entries.Get()) == 0 }).
			Tooltip("Copy visible logs with usernames hidden and launch arguments removed")
	})

	ui.Show(func() bool { return len(entries.Get()) == 0 }, func() {
		ui.Text("No matching log entries.").Style(body, s.TextColor(grey2))
	}, func() {
		key := func(entry log.Entry) int { return entry.ID }
		ui.List(entries, key, logRow).FollowEnd().Style(
			s.Grow(1), s.MinHeight(0), s.Background(bg0), s.Radius(10), s.Padding(8),
		)
	})
}

func logRow(entry log.Entry, _ ui.ListRow) {
	color := grey2
	switch entry.Level {
	case log.Info:
		color = green
	case log.Warn:
		color = yellow
	case log.Error, log.Fatal:
		color = red
	}

	size := ui.Current().Size()
	ui.Row().Style(
		small, s.Padding(5, 10), s.Gap(12), s.Align(s.Start),
		s.When(func() bool { return size.Get().Width < 600 },
			s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(4)),
	).Children(func() {
		ui.Row().Style(s.Gap(12), s.NoShrink(true)).Children(func() {
			ui.Text(entry.Time).Style(s.Width(100), s.TextColor(grey2))
			ui.Text(entry.Level.String()).Style(s.Width(56), semibold, s.TextColor(color))
			ui.Text(string(entry.Category)).Style(s.Width(72), semibold, s.TextColor(blue))
		})
		ui.Text(entry.Message).Style(s.Grow(1), s.MinWidth(0)).Selectable()
	})
}
