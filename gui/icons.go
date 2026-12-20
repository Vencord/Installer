//go:build !cli

package gui

import (
	"embed"
	"vencordinstaller/log"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed discord.png
var discordBytes []byte

//go:embed discord-canary.png
var canaryBytes []byte

var (
	discordIcon = decodeChannelIcon(discordBytes)
	canaryIcon  = decodeChannelIcon(canaryBytes)
)

func decodeChannelIcon(data []byte) *ui.Bitmap {
	bitmap, err := ui.DecodeBitmap(data)
	log.FatalIfErr(err)
	return bitmap
}

func channelIcon(branch string) {
	bitmap := discordIcon
	if branch == "canary" {
		bitmap = canaryIcon
	}
	ui.Image(bitmap).Style(s.Width(38), s.Height(38), s.NoShrink(true))
}

// Google Material Icons, with fill changed to currentColor.
// https://github.com/google/material-design-icons/tree/master/src
//
//go:embed icons/*.svg
var icons embed.FS

var iconCache = make(map[string]*ui.SVG)

func icon(name string, size float32) ui.Element {
	svg := iconCache[name]
	if svg == nil {
		data, err := icons.ReadFile("icons/" + name + ".svg")
		if err != nil {
			panic(err)
		}
		svg = ui.MustParseSVG(data)
		iconCache[name] = svg
	}
	return ui.Icon(svg).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}

func iconButton(name, label string, click func()) ui.Element {
	b := ui.ButtonBase().Label(label).OnClick(click).Style(
		body, semibold, s.Gap(7), s.Height(38), s.PaddingX(14), s.Radius(9),
		s.BorderWidth(1), s.BorderColor(border), s.TextColor(fg1),
		s.Hover(s.Background(bg3)), s.Pressed(s.Background(bg5)),
		s.Cursor(s.CursorPointer), colorTransition,
	)
	b.Children(func() {
		icon(name, 20)
		ui.Text(label)
	})
	return b
}
