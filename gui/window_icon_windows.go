//go:build !cli

package gui

import (
	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

func setWindowIcon(win *mygo.Window) error {
	const (
		appIcon    = 1
		imageIcon  = 1
		lrShared   = 0x8000
		smCxIcon   = 11
		smCxSmIcon = 49
		wmSetIcon  = 0x0080
		iconSmall  = 0
		iconBig    = 1
	)

	var module windows.Handle
	err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module)
	if err != nil {
		return err
	}

	hwnd := win.NativeHandle()
	user32 := windows.NewLazySystemDLL("user32.dll")
	loadImage := user32.NewProc("LoadImageW")
	loadIcon := func(metric uintptr) uintptr {
		size := windowIconSize(user32, hwnd, metric)
		icon, _, _ := loadImage.Call(
			uintptr(module), appIcon, imageIcon, size, size, lrShared,
		)
		return icon
	}

	small := loadIcon(smCxSmIcon)
	big := loadIcon(smCxIcon)
	// icons may not be embedded if building without generating winres
	if small == 0 || big == 0 {
		return win.SetIcon(iconBytes)
	}

	// Without an explicit large icon the taskbar will upscale the low res title bar icon
	sendMessage := user32.NewProc("SendMessageW")
	sendMessage.Call(hwnd, wmSetIcon, iconBig, big)
	sendMessage.Call(hwnd, wmSetIcon, iconSmall, small)
	return nil
}

func windowIconSize(user32 *windows.LazyDLL, hwnd, metric uintptr) uintptr {
	getDpi := user32.NewProc("GetDpiForWindow")
	getMetrics := user32.NewProc("GetSystemMetricsForDpi")
	if getDpi.Find() == nil && getMetrics.Find() == nil {
		dpi, _, _ := getDpi.Call(hwnd)
		size, _, _ := getMetrics.Call(metric, dpi)
		return size
	}

	size, _, _ := user32.NewProc("GetSystemMetrics").Call(metric)
	return size
}
