//go:build !cli && !windows

package gui

import "github.com/egoist/mygo"

func setWindowIcon(win *mygo.Window) error {
	return win.SetIcon(iconBytes)
}
