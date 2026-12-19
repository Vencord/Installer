package log

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"vencordinstaller/buildinfo"

	"github.com/fatih/color"
)

type level int

const (
	levelDebug level = iota
	levelInfo
	levelWarn
	levelError
	levelFatal
)

var levelNames = map[level]string{
	levelDebug: "DEBUG",
	levelInfo:  "INFO",
	levelWarn:  "WARN",
	levelError: "ERROR",
	levelFatal: "FATAL",
}

var levelColors = map[level]*color.Color{
	levelDebug: color.New(color.FgCyan),
	levelInfo:  color.New(color.FgBlue),
	levelWarn:  color.New(color.FgYellow),
	levelError: color.New(color.FgRed),
	levelFatal: color.New(color.FgHiRed),
}

var (
	minLevel = levelInfo
	mu       sync.Mutex
	paused   int
	buffered []string
	capture  *strings.Builder
)

func init() {
	debug := slices.Contains(os.Args, "-debug") || slices.Contains(os.Args, "--debug")
	if buildinfo.UiType == buildinfo.UiTypeGui || debug {
		minLevel = levelDebug
	}
}

func Pause() {
	mu.Lock()
	defer mu.Unlock()

	paused++
}

func Resume() {
	mu.Lock()
	defer mu.Unlock()

	if paused > 0 {
		paused--
	}

	if paused == 0 {
		flushLocked()
	}
}

func flushLocked() {
	for _, line := range buffered {
		_, _ = fmt.Fprint(os.Stderr, line)
	}
	buffered = nil
}

func StartCapture() {
	mu.Lock()
	defer mu.Unlock()
	capture = &strings.Builder{}
}

func Captured() string {
	mu.Lock()
	defer mu.Unlock()
	if capture == nil {
		return ""
	}
	return capture.String()
}

func StopCapture() {
	mu.Lock()
	defer mu.Unlock()
	capture = nil
}

func write(lvl level, a ...any) {
	if lvl < minLevel {
		return
	}

	levelName := levelNames[lvl]
	prefix := levelColors[lvl].Sprint(levelName + strings.Repeat(" ", len("error")-len(levelName)))
	line := fmt.Sprintln(append([]any{prefix}, a...)...)

	mu.Lock()
	defer mu.Unlock()

	if capture != nil {
		fmt.Fprintln(capture, append([]any{levelName}, a...)...)
	}

	if paused > 0 && lvl < levelFatal {
		buffered = append(buffered, line)
		return
	}

	flushLocked()
	_, _ = fmt.Fprint(os.Stderr, line)
}

func Debug(a ...any) {
	write(levelDebug, a...)
}

func Info(a ...any) {
	write(levelInfo, a...)
}

func Warn(a ...any) {
	write(levelWarn, a...)
}

func Error(a ...any) {
	write(levelError, a...)
}

func Fatal(a ...any) {
	write(levelFatal, a...)
	os.Exit(1)
}

func FatalIfErr(err error) {
	if err != nil {
		Fatal(err)
	}
}
