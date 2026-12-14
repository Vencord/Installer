package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type setupFixture struct {
	root    string
	events  []string
	actions phoenixSetupActions
	t       *testing.T
}

func (f *setupFixture) write(name string, data []byte) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *setupFixture) installNative() {
	dir := filepath.Join(f.root, "phoenix-2.0.101321")
	f.write(filepath.Join(dir, "Discord.exe"), []byte("fixture-client"))
	f.write(filepath.Join(dir, "discord-packaging.json"), []byte(`{"platform":"win","runtime_executable":"Discord.exe"}`))
	f.write(filepath.Join(f.root, "install-state", "phoenix.toml"), []byte("next = \"2.0.101321\"\n"))
}

func newSetupFixture(t *testing.T, installed bool) *setupFixture {
	t.Helper()
	directory := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(directory, "profile"))
	oldBase, oldFiles, oldPatcher := BaseDir, FilesDir, Patcher
	BaseDir = filepath.Join(directory, "Vencord")
	FilesDir = filepath.Join(BaseDir, "dist")
	Patcher = filepath.Join(FilesDir, "patcher.js")
	t.Cleanup(func() { BaseDir, FilesDir, Patcher = oldBase, oldFiles, oldPatcher })
	f := &setupFixture{root: filepath.Join(directory, "Discord"), t: t}
	f.write(filepath.Join(f.root, "Discord.exe"), []byte("fixture-root-launcher"))
	f.write(filepath.Join(f.root, "app-1.0.1", "resources", "app.asar"), []byte("fixture-classic"))
	f.write(filepath.Join(f.root, "launcher_settings.toml"), []byte("distribution = \"app\"\r\n"))
	if installed {
		f.installNative()
	}
	f.actions = phoenixSetupActions{
		prepareClassic: func(_ context.Context, _ *DiscordInstall, committing func()) error {
			f.events = append(f.events, "prepare-classic")
			committing()
			return nil
		},
		launchClassic: func(root string) error {
			requestFile := filepath.Join(phoenixSetupDataDir(), "phoenix", "setup", "request.json")
			data, err := os.ReadFile(requestFile)
			if os.IsNotExist(err) {
				f.events = append(f.events, "restore-client")
				return nil
			}
			if err != nil {
				return err
			}
			f.events = append(f.events, "launch-classic")
			var request phoenixSetupRequest
			if err := json.Unmarshal(data, &request); err != nil {
				return err
			}
			if request.DiscordRoot != root || request.ExpiresAt <= time.Now().UnixMilli() {
				return errors.New("invalid setup request")
			}
			if err := os.Rename(requestFile, filepath.Join(filepath.Dir(requestFile), "request."+request.Token+".claimed.json")); err != nil {
				return err
			}
			f.installNative()
			if err := writePhoenixSetupFile(filepath.Join(root, "launcher_settings.toml"), []byte("distribution = \"phoenix\"\r\n")); err != nil {
				return err
			}
			status, _ := json.Marshal(phoenixSetupStatus{SchemaVersion: 1, Token: request.Token, Stage: "ready", Message: "installed"})
			return writePhoenixSetupFile(filepath.Join(filepath.Dir(requestFile), "status.json"), status)
		},
		stop:        func(string) error { f.events = append(f.events, "stop"); return nil },
		patchNative: func(*DiscordInstall) error { f.events = append(f.events, "patch-native"); return nil },
		launchNative: func(root string) error {
			f.events = append(f.events, "launch-managed")
			data, err := os.ReadFile(filepath.Join(root, "launcher_settings.toml"))
			if err != nil || !phoenixSelectedInLauncher(data) {
				return errors.New("normal Discord launcher did not select Phoenix")
			}
			config, _ := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "Vencord", "phoenix", "native-settings.json"))
			var value struct {
				Plugins map[string]struct {
					Enabled bool `json:"enabled"`
				} `json:"plugins"`
			}
			if json.Unmarshal(config, &value) != nil || !value.Plugins["PhoenixSwitcher"].Enabled {
				return errors.New("native plugin is disabled")
			}
			return nil
		},
	}
	return f
}

func TestPhoenixUnlockExistingNativeSelectsNormalDiscordWithoutClassicLaunch(t *testing.T) {
	f := newSetupFixture(t, true)
	if err := runPhoenixSetup(context.Background(), f.root, func(string) {}, f.actions); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.events, []string{"patch-native", "stop", "launch-managed"}) {
		t.Fatal(f.events)
	}
}

func TestPhoenixUnlockFirstInstallUsesClassicHandoffBeforePatchingAndSelecting(t *testing.T) {
	f := newSetupFixture(t, false)
	settings := filepath.Join(BaseDir, "settings", "settings.json")
	f.write(settings, []byte(`{"theme":"dark","plugins":{"Other":{"enabled":true},"PhoenixSwitcher":{"enabled":false,"custom":7}}}`))
	if err := runPhoenixSetup(context.Background(), f.root, func(string) {}, f.actions); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.events, []string{"prepare-classic", "launch-classic", "patch-native", "stop", "launch-managed"}) {
		t.Fatal(f.events)
	}
	data, _ := os.ReadFile(settings)
	var value map[string]any
	if json.Unmarshal(data, &value) != nil || value["theme"] != "dark" {
		t.Fatal("other settings changed")
	}
	plugins := value["plugins"].(map[string]any)
	if plugins["Other"].(map[string]any)["enabled"] != true || plugins["PhoenixSwitcher"].(map[string]any)["custom"] != float64(7) {
		t.Fatal("plugin settings changed")
	}
	entries, _ := os.ReadDir(filepath.Join(BaseDir, "phoenix", "setup"))
	for _, entry := range entries {
		if entry.Name() != ".setup.lock" && !strings.HasSuffix(entry.Name(), ".log") {
			t.Fatal("setup request was not cleaned up:", entry.Name())
		}
	}
}

func TestPhoenixUnlockAlreadySelectedIsIdempotent(t *testing.T) {
	f := newSetupFixture(t, true)
	original := []byte("# launcher\r\ndistribution = \"phoenix\"\r\n[other]\r\nenabled = true\r\n")
	f.write(filepath.Join(f.root, "launcher_settings.toml"), original)
	for range 2 {
		if err := runPhoenixSetup(context.Background(), f.root, func(string) {}, f.actions); err != nil {
			t.Fatal(err)
		}
	}
	actual, _ := os.ReadFile(filepath.Join(f.root, "launcher_settings.toml"))
	if string(actual) != string(original) {
		t.Fatal("unrelated launcher settings changed")
	}
	for _, event := range f.events {
		if strings.Contains(event, "classic") {
			t.Fatal(f.events)
		}
	}
}

func TestPhoenixUnlockSourceBuildKeepsExistingUserSettingsOutsideArtifactDirectory(t *testing.T) {
	f := newSetupFixture(t, false)
	dataDirectory := filepath.Join(filepath.Dir(f.root), "existing-user-data")
	t.Setenv("VENCORD_PHOENIX_SETUP_DATA_DIR", dataDirectory)
	f.write(filepath.Join(dataDirectory, "settings", "settings.json"), []byte(`{"theme":"existing","plugins":{"Other":{"enabled":true}}}`))
	if err := runPhoenixSetup(context.Background(), f.root, func(string) {}, f.actions); err != nil {
		t.Fatal(err)
	}
	if ExistsFile(filepath.Join(BaseDir, "settings", "settings.json")) {
		t.Fatal("user settings were moved into the source/artifact directory")
	}
	data, _ := os.ReadFile(filepath.Join(dataDirectory, "settings", "settings.json"))
	if !strings.Contains(string(data), `"theme": "existing"`) || !strings.Contains(string(data), `"Other"`) {
		t.Fatal("existing settings not preserved")
	}
}

func TestPhoenixUnlockRestoresPreviouslyRunningClassicClientAfterFailure(t *testing.T) {
	f := newSetupFixture(t, false)
	f.actions.running = func(string) bool { return true }
	f.actions.patchNative = func(*DiscordInstall) error { return errors.New("patch refused") }
	if err := runPhoenixSetup(context.Background(), f.root, func(string) {}, f.actions); err == nil {
		t.Fatal("failure ignored")
	}
	if f.events[len(f.events)-1] != "restore-client" {
		t.Fatal("previous client not restored", f.events)
	}
	launcher, _ := os.ReadFile(filepath.Join(f.root, "launcher_settings.toml"))
	if phoenixSelectedInLauncher(launcher) {
		t.Fatal("recovery left Phoenix selected")
	}
}

func TestPhoenixUnlockFailedPreflightDoesNotStopOrChangeDiscord(t *testing.T) {
	f := newSetupFixture(t, false)
	f.actions.prepareClassic = func(context.Context, *DiscordInstall, func()) error { return errors.New("download failed") }
	if err := runPhoenixSetup(context.Background(), f.root, func(string) {}, f.actions); err == nil {
		t.Fatal("failure ignored")
	}
	if len(f.events) != 0 {
		t.Fatal("Discord was changed before preflight:", f.events)
	}
	data, _ := os.ReadFile(filepath.Join(f.root, "launcher_settings.toml"))
	if phoenixSelectedInLauncher(data) {
		t.Fatal("launcher was switched after failed download")
	}
}

func TestPhoenixUnlockPatchFailureRestoresClassicSelectionAndPluginPreference(t *testing.T) {
	f := newSetupFixture(t, false)
	settings := filepath.Join(BaseDir, "settings", "settings.json")
	f.write(settings, []byte(`{"plugins":{"PhoenixSwitcher":{"enabled":false}}}`))
	f.actions.patchNative = func(*DiscordInstall) error { return errors.New("unsupported build") }
	if err := runPhoenixSetup(context.Background(), f.root, func(string) {}, f.actions); err == nil || !strings.Contains(err.Error(), "unsupported build") {
		t.Fatal(err)
	}
	launcher, _ := os.ReadFile(filepath.Join(f.root, "launcher_settings.toml"))
	if string(launcher) != "distribution = \"app\"\r\n" {
		t.Fatal("previous distribution not restored", string(launcher))
	}
	data, _ := os.ReadFile(settings)
	if !strings.Contains(string(data), `"enabled": false`) {
		t.Fatal("previous plugin preference not restored", string(data))
	}
	for _, event := range f.events {
		if event == "launch-managed" {
			t.Fatal("failed setup launched native client")
		}
	}
}

func TestPhoenixUnlockCancellationCleansRequestAndNeverLaunchesPhoenix(t *testing.T) {
	f := newSetupFixture(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.actions.launchClassic = func(string) error { cancel(); return nil }
	err := runPhoenixSetup(ctx, f.root, func(string) {}, f.actions)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if ExistsFile(filepath.Join(BaseDir, "phoenix", "setup", "request.json")) {
		t.Fatal("cancelled request remains active")
	}
	for _, event := range f.events {
		if event == "launch-managed" || event == "patch-native" {
			t.Fatal(f.events)
		}
	}
}

func TestPhoenixUnlockLaunchFailureRestoresNativePreferenceAndPreviousDistribution(t *testing.T) {
	f := newSetupFixture(t, true)
	settings := filepath.Join(os.Getenv("APPDATA"), "Vencord", "phoenix", "native-settings.json")
	f.write(settings, []byte(`{"plugins":{"PhoenixSwitcher":{"enabled":false},"Other":{"enabled":true}}}`))
	f.actions.launchNative = func(string) error { return errors.New("launch failed") }
	if err := runPhoenixSetup(context.Background(), f.root, func(string) {}, f.actions); err == nil {
		t.Fatal("launch failure ignored")
	}
	launcher, _ := os.ReadFile(filepath.Join(f.root, "launcher_settings.toml"))
	if phoenixSelectedInLauncher(launcher) {
		t.Fatal("failed launch changed the default Discord distribution")
	}
	data, _ := os.ReadFile(settings)
	var value struct {
		Plugins map[string]struct {
			Enabled bool `json:"enabled"`
		} `json:"plugins"`
	}
	_ = json.Unmarshal(data, &value)
	if value.Plugins["PhoenixSwitcher"].Enabled || !value.Plugins["Other"].Enabled {
		t.Fatal("plugin preferences were not restored")
	}
}

func TestPhoenixSetupWaitIgnoresAnotherSessionAndSurfacesPluginErrors(t *testing.T) {
	f := newSetupFixture(t, false)
	directory := filepath.Join(BaseDir, "phoenix", "setup")
	request, cleanup, err := beginPhoenixSetupRequest(context.Background(), directory, f.root)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	data, _ := json.Marshal(phoenixSetupStatus{SchemaVersion: 1, Token: "another-session", Stage: "ready"})
	f.write(filepath.Join(directory, "status.json"), data)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := waitForPhoenixSetup(ctx, directory, request, func(string) {}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	data, _ = json.Marshal(phoenixSetupStatus{SchemaVersion: 1, Token: request.Token, Stage: "failed", Message: "download refused"})
	f.write(filepath.Join(directory, "status.json"), data)
	if err := waitForPhoenixSetup(context.Background(), directory, request, func(string) {}); err == nil || !strings.Contains(err.Error(), "download refused") {
		t.Fatal(err)
	}
}

func TestPhoenixLauncherSelectionPreservesRootAndTableSettings(t *testing.T) {
	before := []byte("# root\r\ndistribution = \"app\" # selected\r\nchannel = \"stable\"\r\n[other]\r\ndistribution = \"app\"\r\n")
	after, err := phoenixLauncherSelection(before, "phoenix")
	if err != nil {
		t.Fatal(err)
	}
	expected := "# root\r\ndistribution = \"phoenix\"\r\nchannel = \"stable\"\r\n[other]\r\ndistribution = \"app\"\r\n"
	if string(after) != expected || !phoenixSelectedInLauncher(after) {
		t.Fatal(string(after))
	}
	if phoenixSelectedInLauncher([]byte("[other]\ndistribution = \"phoenix\"\n")) {
		t.Fatal("table value confused with root selection")
	}
	for _, invalid := range []string{"distribution = \"app\"\ndistribution = \"phoenix\"", "distribution = [1]", "[other]\n[other]", "x = \"unterminated", "x = 99999999999999999999999999999", "x = \"escaped\\value\""} {
		if _, err := phoenixLauncherSelection([]byte(invalid), "phoenix"); err == nil {
			t.Fatal("invalid launcher settings accepted:", invalid)
		}
	}
}

func TestPhoenixUnlockCommitsManagedBootstrapForTheSameDiscordRoot(t *testing.T) {
	di, _ := phoenixFixture(t)
	previousBase := BaseDir
	BaseDir = filepath.Dir(FilesDir)
	t.Cleanup(func() { BaseDir = previousBase })
	root := filepath.Dir(di.path)
	if err := os.WriteFile(filepath.Join(root, "Discord.exe"), []byte("fixture-launcher"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "launcher_settings.toml"), []byte("distribution = \"app\"\r\n"), 0644); err != nil {
		t.Fatal(err)
	}
	launched := false
	actions := phoenixSetupActions{
		stop:        func(string) error { return nil },
		patchNative: func(target *DiscordInstall) error { return target.patch() },
		launchNative: func(actualRoot string) error {
			if actualRoot != resolvePath(root) || !phoenixBootstrapIsInstalled(di.path) {
				t.Fatal("managed installation did not target the original directory")
			}
			bootstrap, _ := phoenixBootstrapDir()
			data, _ := os.ReadFile(filepath.Join(bootstrap, "launch.json"))
			var config struct {
				Root string `json:"discordRoot"`
			}
			_ = json.Unmarshal(data, &config)
			if resolvePath(config.Root) != resolvePath(root) {
				t.Fatal("a separate client root was selected")
			}
			if !ExistsFile(filepath.Join(bootstrap, "entrypoints.json")) {
				t.Fatal("normal launch entries were not managed")
			}
			launcher, _ := os.ReadFile(filepath.Join(root, "launcher_settings.toml"))
			if !phoenixSelectedInLauncher(launcher) {
				t.Fatal("normal Discord launches still select classic")
			}
			launched = true
			return nil
		},
	}
	if err := runPhoenixSetup(context.Background(), root, func(string) {}, actions); err != nil {
		t.Fatal(err)
	}
	if !launched {
		t.Fatal("managed Phoenix was not launched")
	}
}
