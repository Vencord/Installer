// SPDX-License-Identifier: GPL-3.0
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

type phoenixSetupRequest struct {
	SchemaVersion int    `json:"schemaVersion"`
	Token         string `json:"token"`
	DiscordRoot   string `json:"discordRoot"`
	ExpiresAt     int64  `json:"expiresAt"`
	OwnerPID      uint32 `json:"ownerPid"`
}

type phoenixSetupStatus struct {
	SchemaVersion int    `json:"schemaVersion"`
	Token         string `json:"token"`
	Stage         string `json:"stage"`
	Message       string `json:"message"`
}

type phoenixSetupActions struct {
	prepareClassic func(context.Context, *DiscordInstall, func()) error
	launchClassic  func(string) error
	running        func(string) bool
	stop           func(string) error
	patchNative    func(*DiscordInstall) error
	launchNative   func(string) error
}

func unlockPhoenix(ctx context.Context, root string, progress func(string)) error {
	if runtime.GOARCH != "amd64" {
		return errors.New("automated Phoenix setup currently supports Windows x64 only")
	}
	return runPhoenixSetup(ctx, root, progress, phoenixSetupActions{
		prepareClassic: preparePhoenixClassic,
		launchClassic: func(root string) error {
			return startPhoenixSetupProcess(filepath.Join(root, phoenixExecutable(GetBranch(root))))
		},
		running: func(root string) bool { return (&DiscordInstall{path: root}).findRunningInstance() != nil },
		stop: func(root string) error {
			di := &DiscordInstall{path: root}
			if running := di.findRunningInstance(); running != nil {
				if err := killRunningInstance(di, running); err != nil {
					return err
				}
				if di.findRunningInstance() != nil {
					return errors.New("close Discord completely before continuing Phoenix setup")
				}
			}
			return nil
		},
		patchNative: func(di *DiscordInstall) error { return di.patch() },
		launchNative: func(root string) error {
			bootstrap, err := phoenixBootstrapDir(phoenixBranchAt(root))
			if err != nil {
				return err
			}
			output, err := phoenixSetupCommand(filepath.Join(bootstrap, "phoenix_mod_loader.exe"), "--installed", "--require-native").CombinedOutput()
			if err != nil {
				return fmt.Errorf("Phoenix launcher: %w: %s", err, output)
			}
			return nil
		},
	})
}

func phoenixSetupCommand(executable string, args ...string) *exec.Cmd {
	cmd := exec.Command(executable, args...)
	cmd.Dir = filepath.Dir(executable)
	cmd.Env = append(os.Environ(), "VENCORD_USER_DATA_DIR="+phoenixSetupDataDir())
	cmd.SysProcAttr = phoenixSetupProcessAttributes()
	return cmd
}

func startPhoenixSetupProcess(executable string, args ...string) error {
	cmd := phoenixSetupCommand(executable, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func runPhoenixSetup(ctx context.Context, root string, progress func(string), actions phoenixSetupActions) (retErr error) {
	if root == "" {
		if os.Getenv("LOCALAPPDATA") == "" {
			return errors.New("LOCALAPPDATA is missing; pass the existing Discord installation with --location")
		}
		root = filepath.Join(os.Getenv("LOCALAPPDATA"), "Discord")
	}
	var err error
	root, err = filepath.Abs(root)
	if err != nil {
		return err
	}
	if strings.HasPrefix(filepath.Base(root), "phoenix-") || strings.HasPrefix(filepath.Base(root), "app-") {
		root = filepath.Dir(root)
	}
	root = resolvePath(root)
	if GetBranch(root) == "development" {
		return errors.New("automatic Phoenix setup currently supports Discord Stable, PTB and Canary")
	}
	if !ExistsFile(filepath.Join(root, phoenixExecutable(GetBranch(root)))) {
		return errors.New("install the selected Discord channel first, or select its existing installation directory")
	}
	classic := ParseDiscord(root, GetBranch(root))
	native := ParsePhoenix(root)
	wasRunning := actions.running != nil && actions.running(root)
	wasManaged := native != nil && phoenixBootstrapIsInstalled(native.path)
	if classic == nil && native == nil {
		return errors.New("the selected directory is not a supported Discord installation")
	}
	setupDir := filepath.Join(phoenixSetupDataDir(), "phoenix", "setup")
	if err := os.MkdirAll(setupDir, 0700); err != nil {
		return err
	}
	lockPath, _ := windows.UTF16PtrFromString(filepath.Join(setupDir, ".setup.lock"))
	lock, err := windows.CreateFile(lockPath, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return fmt.Errorf("another Phoenix setup is already running: %w", err)
	}
	defer windows.CloseHandle(lock)
	launcherFile := filepath.Join(root, "launcher_settings.toml")
	original, readErr := os.ReadFile(launcherFile)
	if readErr != nil && !os.IsNotExist(readErr) {
		return readErr
	}
	appSelection, err := phoenixLauncherSelection(original, "app")
	if err != nil {
		return err
	}
	phoenixSelection, err := phoenixLauncherSelection(original, "phoenix")
	if err != nil {
		return err
	}
	restoreSelection := func() error {
		current, err := os.ReadFile(launcherFile)
		if os.IsNotExist(err) && os.IsNotExist(readErr) {
			return nil
		}
		if err != nil {
			return err
		}
		if bytes.Equal(current, original) {
			return nil
		}
		if !bytes.Equal(current, appSelection) && !bytes.Equal(current, phoenixSelection) {
			return errors.New("launcher settings changed during setup; leaving the newer settings untouched")
		}
		if os.IsNotExist(readErr) {
			return os.Remove(launcherFile)
		}
		return writePhoenixSetupFile(launcherFile, original)
	}
	var undoClassic func() error
	var undoNative func() error
	var cleanupRequest func()
	changed := false
	defer func() {
		if cleanupRequest != nil {
			cleanupRequest()
		}
		if retErr == nil || !changed {
			return
		}
		if err := actions.stop(root); err != nil {
			retErr = errors.Join(retErr, err)
			return
		}
		if undoClassic != nil {
			retErr = errors.Join(retErr, undoClassic())
		}
		if undoNative != nil {
			retErr = errors.Join(retErr, undoNative())
		}
		restoreErr := restoreSelection()
		retErr = errors.Join(retErr, restoreErr)
		if restoreErr == nil && wasRunning {
			if wasManaged && phoenixSelectedInLauncher(original) {
				retErr = errors.Join(retErr, actions.launchNative(root))
			} else {
				retErr = errors.Join(retErr, actions.launchClassic(root))
			}
		}
	}()
	setupLog := filepath.Join(setupDir, "setup-"+GetBranch(root)+".log")
	writeSetupLog := func(message string) {
		file, err := os.OpenFile(setupLog, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err == nil {
			defer file.Close()
			_, _ = fmt.Fprintf(file, "%s %s\n", time.Now().UTC().Format(time.RFC3339), message)
		}
	}
	writeSetupLog("Starting Phoenix setup for " + root)
	defer func() {
		if retErr != nil {
			writeSetupLog("Setup failed: " + retErr.Error())
		} else {
			writeSetupLog("Managed Phoenix startup acknowledged")
		}
	}()
	step := func(message string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		writeSetupLog(message)
		progress(message)
		return nil
	}
	if native == nil {
		if classic == nil {
			return errors.New("classic Discord is needed to download Phoenix for the first time")
		}
		if err := step("Preparing Discord and PhoenixSwitcher..."); err != nil {
			return err
		}
		if err := actions.prepareClassic(ctx, classic, func() { changed = true }); err != nil {
			return err
		}
		changed = true
		undoClassic, err = enablePhoenixSetupPlugin(filepath.Join(phoenixSetupDataDir(), "settings", "settings.json"))
		if err != nil {
			return err
		}
		if err := writePhoenixSetupFile(launcherFile, appSelection); err != nil {
			return err
		}
		var request phoenixSetupRequest
		request, cleanupRequest, err = beginPhoenixSetupRequest(ctx, setupDir, root)
		if err != nil {
			return err
		}
		if err := step("Opening Discord to install Phoenix automatically..."); err != nil {
			return err
		}
		if err := actions.launchClassic(root); err != nil {
			return err
		}
		if err := waitForPhoenixSetup(ctx, setupDir, request, progress); err != nil {
			return err
		}
		native = ParsePhoenix(root)
		if native == nil {
			return errors.New("Discord reported Phoenix ready, but its installed client could not be found")
		}
	}
	if err := step("Installing the compatible Vencord build for Phoenix..."); err != nil {
		return err
	}
	if err := actions.patchNative(native); err != nil {
		return err
	}
	changed = true
	if err := step("Selecting Phoenix for normal Discord launches..."); err != nil {
		return err
	}
	if err := actions.stop(root); err != nil {
		return err
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	undoNative, err = enablePhoenixSetupPlugin(filepath.Join(configDir, "Vencord", phoenixBranchAt(root), "native-settings.json"))
	if err != nil {
		return err
	}
	if err := writePhoenixSetupFile(launcherFile, phoenixSelection); err != nil {
		return err
	}
	if err := step("Launching Phoenix with Vencord..."); err != nil {
		return err
	}
	if err := actions.launchNative(root); err != nil {
		return err
	}
	progress("Phoenix is ready. Your normal Discord shortcuts now launch Phoenix with Vencord.")
	return nil
}

func writePhoenixSetupFile(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(name), ".phoenix-setup-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	from, _ := windows.UTF16PtrFromString(temp.Name())
	to, _ := windows.UTF16PtrFromString(name)
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

func enablePhoenixSetupPlugin(file string) (func() error, error) {
	edit := func(change func(map[string]json.RawMessage)) error {
		data, err := os.ReadFile(file)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		settings := map[string]json.RawMessage{}
		if len(data) != 0 {
			if err := json.Unmarshal(data, &settings); err != nil || settings == nil {
				return errors.New("invalid Vencord settings; leaving the file untouched")
			}
		}
		plugins := map[string]json.RawMessage{}
		if raw, ok := settings["plugins"]; ok {
			if err := json.Unmarshal(raw, &plugins); err != nil || plugins == nil {
				return errors.New("invalid Vencord plugin settings")
			}
		}
		plugin := map[string]json.RawMessage{}
		if raw, ok := plugins["PhoenixSwitcher"]; ok {
			if err := json.Unmarshal(raw, &plugin); err != nil || plugin == nil {
				return errors.New("invalid PhoenixSwitcher settings")
			}
		}
		change(plugin)
		plugins["PhoenixSwitcher"], _ = json.Marshal(plugin)
		settings["plugins"], _ = json.Marshal(plugins)
		updated, err := json.MarshalIndent(settings, "", "    ")
		if err != nil {
			return err
		}
		return writePhoenixSetupFile(file, updated)
	}
	var previous json.RawMessage
	err := edit(func(plugin map[string]json.RawMessage) {
		previous = append(json.RawMessage(nil), plugin["enabled"]...)
		plugin["enabled"] = json.RawMessage("true")
	})
	if err != nil {
		return nil, err
	}
	return func() error {
		return edit(func(plugin map[string]json.RawMessage) {
			if string(plugin["enabled"]) != "true" {
				return
			}
			if previous == nil {
				delete(plugin, "enabled")
			} else {
				plugin["enabled"] = previous
			}
		})
	}, nil
}

var phoenixLauncherKey = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
var phoenixLauncherInteger = regexp.MustCompile(`^[+-]?(0|[1-9][0-9]*)$`)

func phoenixLauncherSelection(original []byte, distribution string) ([]byte, error) {
	if distribution != "app" && distribution != "phoenix" {
		return nil, errors.New("invalid Discord distribution")
	}
	if len(original) > 4096 {
		return nil, errors.New("launcher_settings.toml is larger than the supported launcher format")
	}
	for _, b := range original {
		if b >= 127 || (b < 32 && b != '\n' && b != '\r' && b != '\t') {
			return nil, errors.New("launcher_settings.toml is not in Discord's supported text format")
		}
	}
	text := strings.ReplaceAll(string(original), "\r\n", "\n")
	if strings.ContainsRune(text, '\r') {
		return nil, errors.New("invalid launcher settings line endings")
	}
	lines := strings.Split(text, "\n")
	section, selected := "", -1
	keys := map[string]bool{}
	tables := map[string]bool{}
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			end := strings.IndexByte(line, ']')
			if end < 0 || !phoenixLauncherKey.MatchString(line[1:end]) || !phoenixLauncherTail(line[end+1:]) {
				return nil, errors.New("invalid launcher settings table")
			}
			section = line[1:end]
			if tables[section] || keys["/"+section] {
				return nil, errors.New("duplicate launcher settings table")
			}
			tables[section] = true
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || !phoenixLauncherKey.MatchString(name) || keys[section+"/"+name] {
			return nil, errors.New("invalid or duplicate launcher setting")
		}
		keys[section+"/"+name] = true
		if strings.HasPrefix(value, `"`) {
			end := strings.IndexByte(value[1:], '"')
			if end < 0 || strings.Contains(value[1:end+1], `\`) || !phoenixLauncherTail(value[end+2:]) {
				return nil, errors.New("invalid launcher settings string")
			}
			for _, b := range []byte(value[1 : end+1]) {
				if b < 32 {
					return nil, errors.New("invalid launcher settings string character")
				}
			}
		} else {
			bare, _, _ := strings.Cut(value, "#")
			bare = strings.TrimSpace(bare)
			if bare != "true" && bare != "false" {
				if _, err := strconv.ParseInt(bare, 10, 64); err != nil || !phoenixLauncherInteger.MatchString(bare) {
					return nil, errors.New("invalid launcher settings value")
				}
			}
		}
		if section == "" && name == "distribution" {
			selected = i
		}
	}
	newLine := `distribution = "` + distribution + `"`
	if selected >= 0 {
		lines[selected] = newLine
	} else {
		lines = append([]string{newLine}, lines...)
	}
	updated := strings.Join(lines, "\n")
	if len(original) == 0 {
		updated = newLine + "\r\n"
	} else if bytes.Contains(original, []byte("\r\n")) {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}
	if len(updated) > 4096 {
		return nil, errors.New("updated launcher settings exceed Discord's supported format size")
	}
	return []byte(updated), nil
}

func phoenixLauncherTail(text string) bool {
	text = strings.TrimSpace(text)
	return text == "" || strings.HasPrefix(text, "#")
}

func phoenixSelectedInLauncher(text []byte) bool {
	for _, raw := range strings.Split(string(text), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			break
		}
		name, value, found := strings.Cut(line, "=")
		if found && strings.TrimSpace(name) == "distribution" {
			value = strings.TrimSpace(value)
			return strings.HasPrefix(value, `"phoenix"`) && phoenixLauncherTail(strings.TrimPrefix(value, `"phoenix"`))
		}
	}
	return false
}

func beginPhoenixSetupRequest(ctx context.Context, directory, root string) (phoenixSetupRequest, func(), error) {
	var request phoenixSetupRequest
	requestFile := filepath.Join(directory, "request.json")
	if old, err := os.ReadFile(requestFile); err == nil {
		var pending phoenixSetupRequest
		if json.Unmarshal(old, &pending) == nil && pending.ExpiresAt > time.Now().UnixMilli() && phoenixSetupOwnerAlive(pending.OwnerPID) {
			return request, nil, errors.New("another Phoenix setup request is still pending")
		}
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return request, nil, err
	}
	expires := time.Now().Add(20 * time.Minute)
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(expires) {
		expires = deadline
	}
	request = phoenixSetupRequest{SchemaVersion: 1, Token: hex.EncodeToString(token[:]), DiscordRoot: root, ExpiresAt: expires.UnixMilli(), OwnerPID: uint32(os.Getpid())}
	data, _ := json.Marshal(request)
	if err := writePhoenixSetupFile(requestFile, data); err != nil {
		return request, nil, err
	}
	cleanup := func() {
		for _, name := range []string{"request.json", "status.json", "request." + request.Token + ".claimed.json"} {
			file := filepath.Join(directory, name)
			data, err := os.ReadFile(file)
			var owned struct {
				Token string `json:"token"`
			}
			if err == nil && json.Unmarshal(data, &owned) == nil && owned.Token == request.Token {
				_ = os.Remove(file)
			}
		}
		_ = os.Remove(filepath.Join(directory, "status."+request.Token+".tmp"))
	}
	return request, cleanup, nil
}

func phoenixSetupOwnerAlive(pid uint32) bool {
	if pid == 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	status, err := windows.WaitForSingleObject(handle, 0)
	return err == nil && status == uint32(windows.WAIT_TIMEOUT)
}

func waitForPhoenixSetup(ctx context.Context, directory string, request phoenixSetupRequest, progress func(string)) error {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	previous := ""
	for {
		data, err := os.ReadFile(filepath.Join(directory, "status.json"))
		if err == nil && len(data) <= 4096 {
			var status phoenixSetupStatus
			if json.Unmarshal(data, &status) == nil && status.SchemaVersion == 1 && status.Token == request.Token && len(status.Message) <= 1000 {
				if status.Message != previous {
					progress(status.Message)
					previous = status.Message
				}
				switch status.Stage {
				case "failed":
					return fmt.Errorf("PhoenixSwitcher: %s", status.Message)
				case "ready":
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("Phoenix setup did not finish: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
