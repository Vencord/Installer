package log

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"vencordinstaller/buildinfo"

	"github.com/fatih/color"
)

type Category string

const (
	App     Category = "App"
	Scan    Category = "Scan"
	Files   Category = "Files"
	Updates Category = "Updates"
	Patch   Category = "Patch"
	Process Category = "Process"
)

type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
	Fatal
)

func (l Level) String() string {
	return [...]string{"DEBUG", "INFO", "WARN", "ERROR", "FATAL"}[l]
}

var levelColors = map[Level]*color.Color{
	Debug: color.New(color.FgCyan),
	Info:  color.New(color.FgBlue),
	Warn:  color.New(color.FgYellow),
	Error: color.New(color.FgRed),
	Fatal: color.New(color.FgHiRed),
}

type Entry struct {
	ID       int
	Time     string
	Level    Level
	Category Category
	Message  string
}

func (e Entry) String() string {
	return fmt.Sprintf("%s %-5s [%s] %s", e.Time, e.Level, e.Category, e.Message)
}

const historyLimit = 2000

var (
	minLevel = Info
	mu       sync.Mutex
	paused   int
	buffered []string
	history  []Entry
	lastID   int
)

func init() {
	debug := slices.Contains(os.Args, "-debug") || slices.Contains(os.Args, "--debug")
	if buildinfo.UiType == buildinfo.UiTypeGui || debug {
		minLevel = Debug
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

func LastID() int {
	mu.Lock()
	defer mu.Unlock()
	return lastID
}

// Since returns a read-only snapshot of the retained entries after id.
func Since(id int) []Entry {
	mu.Lock()
	defer mu.Unlock()
	if id >= lastID {
		return nil
	}
	count := min(lastID-id, len(history))
	return slices.Clip(history[len(history)-count:])
}

func (category Category) write(level Level, args ...any) {
	if level < minLevel {
		return
	}

	message := strings.TrimSuffix(fmt.Sprintln(args...), "\n")

	mu.Lock()
	defer mu.Unlock()

	lastID++
	entry := Entry{
		ID:       lastID,
		Time:     time.Now().Format("15:04:05.000"),
		Level:    level,
		Category: category,
		Message:  message,
	}
	if buildinfo.UiType == buildinfo.UiTypeGui {
		history = append(history, entry)
		if len(history) > historyLimit {
			history = history[1:]
		}
	}

	prefix := levelColors[level].Sprintf("%-5s", level)
	if minLevel == Debug {
		prefix = fmt.Sprintf("%s %s [%s]", entry.Time, prefix, category)
	}
	line := prefix + " " + message + "\n"
	if paused > 0 && level < Fatal {
		buffered = append(buffered, line)
		return
	}

	flushLocked()
	_, _ = fmt.Fprint(os.Stderr, line)
}

func (category Category) Debug(args ...any) {
	category.write(Debug, args...)
}

func (category Category) Info(args ...any) {
	category.write(Info, args...)
}

func (category Category) Warn(args ...any) {
	category.write(Warn, args...)
}

func (category Category) Error(args ...any) {
	category.write(Error, args...)
}

func FatalIfErr(err error) {
	if err != nil {
		App.write(Fatal, err)
		os.Exit(1)
	}
}
