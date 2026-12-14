package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"vencordinstaller/buildinfo"
)

//go:embed phoenix_entrypoints.ps1
var phoenixEntrypoints []byte

func phoenixBootstrapDir(branch ...string) (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	name := "phoenix"
	if len(branch) > 0 {
		name = phoenixBranch(phoenixChannel(branch[0]))
	}
	return filepath.Join(config, "Vencord", name, "bootstrap"), nil
}
func phoenixLaunchEntries(mode, root, dir string) error {
	script := filepath.Join(dir, "entrypoints.ps1")
	if err := os.WriteFile(script, phoenixEntrypoints, 0644); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, "-Mode", mode, "-Root", root, "-Channel", phoenixChannel(filepath.Base(filepath.Dir(dir))), "-Launcher", filepath.Join(dir, "phoenix_mod_loader.exe"), "-Backup", filepath.Join(dir, "entrypoints.json"))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("Phoenix launch entries: %w: %s", err, output)
	}
	Log.Info(string(output))
	return nil
}
func (di *DiscordInstall) installPhoenixBootstrap(bundle string, build *phoenixBuild) (retErr error) {
	dir, err := phoenixBootstrapDir(di.branch)
	if err != nil {
		return err
	}
	parent := filepath.Dir(dir)
	if err = os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	lockName, _ := windows.UTF16PtrFromString(filepath.Join(parent, ".install.lock"))
	lock, err := windows.CreateFile(lockName, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return fmt.Errorf("another Phoenix installation may be in progress: %w", err)
	}
	defer windows.CloseHandle(lock)
	stage, err := os.MkdirTemp(parent, ".bootstrap-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	hadPrevious := false
	if info, err := os.Lstat(dir); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing a redirected Phoenix bootstrap directory")
		}
		hadPrevious = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyPhoenixFile(filepath.Join(dir, entry.Name()), filepath.Join(stage, entry.Name())); err != nil {
				return err
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for _, name := range []string{"phoenix_mod_loader.exe", "phoenix_mod_host.dll", "phoenix_switcher_test.dll", "plugin.json", "SUNBIRD-LICENSE.txt"} {
		if err = copyPhoenixFile(filepath.Join(bundle, name), filepath.Join(stage, name)); err != nil {
			return err
		}
	}
	if build.Files["phoenix_compatibility.exe"] != "" {
		if err := copyPhoenixFile(filepath.Join(bundle, "phoenix_compatibility.exe"), filepath.Join(stage, "phoenix_compatibility.exe")); err != nil {
			return err
		}
	}
	for _, name := range []string{"THIRD-PARTY-NOTICES.txt", "LICENSE.txt"} {
		if build.Files[name] != "" {
			if err = copyPhoenixFile(filepath.Join(bundle, name), filepath.Join(stage, name)); err != nil {
				return err
			}
		}
	}
	// Keep the release manifest immutable; installed resources use their own verified hashes.
	installedBuild := *build
	installedBuild.Files = make(map[string]string, len(build.Files))
	for name, hash := range build.Files {
		installedBuild.Files[name] = hash
	}
	if len(build.Targets) > 0 {
		loader := filepath.Join(stage, "phoenix_mod_loader.exe")
		if err := embedPhoenixLoaderIcon(loader, filepath.Join(filepath.Dir(di.path), "app.ico")); err != nil {
			return err
		}
		installedBuild.Files["phoenix_mod_loader.exe"], err = phoenixHash(loader)
		if err != nil {
			return err
		}
	}
	helper := filepath.Join(bundle, "VencordInstallerCli.exe")
	if build.Files["VencordInstallerCli.exe"] == "" {
		if buildinfo.UiType != buildinfo.UiTypeCli {
			return fmt.Errorf("the Phoenix bundle needs its companion CLI updater")
		}
		helper, err = os.Executable()
		if err != nil {
			return err
		}
	}
	helperHash, err := phoenixHash(helper)
	if err != nil {
		return err
	}
	helperDir := filepath.Join(parent, "installers", helperHash)
	if err := os.MkdirAll(helperDir, 0755); err != nil {
		return err
	}
	helperPath := filepath.Join(helperDir, "VencordInstallerCli.exe")
	if existing, _ := phoenixHash(helperPath); existing != helperHash {
		if err := copyPhoenixFile(helper, helperPath); err != nil {
			return err
		}
	}
	config := map[string]any{"channel": phoenixChannel(di.branch), "executable": phoenixExecutable(di.branch), "discordRoot": filepath.Dir(di.path), "version": build.Version, "exeSha256": build.ExeSHA256, "files": installedBuild.Files, "revision": build.Revision, "installerPath": helperPath}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(stage, "launch.json"), data, 0644); err != nil {
		return err
	}
	installedManifest, err := json.MarshalIndent(&installedBuild, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stage, "build.json"), installedManifest, 0644); err != nil {
		return err
	}
	defer func() {
		if retErr != nil && hadPrevious && di.relaunchInfo != nil && phoenixBootstrapIsInstalled(di.path) {
			if _, err := di.RelaunchKilled(); err != nil {
				Log.Warn("Failed to restart the previous Phoenix installation:", err)
			}
		}
	}()
	PreparePatch(di)
	previous := stage + ".previous"
	if hadPrevious {
		if err := os.Rename(dir, previous); err != nil {
			return fmt.Errorf("close Phoenix before replacing its native files: %w", err)
		}
	}
	if err := os.Rename(stage, dir); err != nil {
		if hadPrevious {
			_ = os.Rename(previous, dir)
		}
		return err
	}
	if err = phoenixLaunchEntries("install", filepath.Dir(di.path), dir); err != nil {
		_ = os.Rename(dir, stage)
		if hadPrevious {
			_ = os.Rename(previous, dir)
		}
		return err
	}
	if hadPrevious {
		_ = os.RemoveAll(previous)
	}
	return nil
}

func phoenixBootstrapIsInstalled(versionDir string) bool {
	dir, err := phoenixBootstrapDir(phoenixBranchForVersion(versionDir))
	if err != nil {
		return false
	}
	data, err := os.ReadFile(filepath.Join(dir, "launch.json"))
	if err != nil {
		return false
	}
	var config struct {
		Root    string `json:"discordRoot"`
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &config) != nil {
		return false
	}
	return strings.EqualFold(resolvePath(config.Root), resolvePath(filepath.Dir(versionDir))) && ExistsFile(filepath.Join(dir, "phoenix_mod_loader.exe"))
}

func (di *DiscordInstall) patchPhoenixBootstrap() error {
	bundle, cleanup, err := preparePhoenixBundle(di)
	if err != nil {
		return err
	}
	defer cleanup()
	build, err := readPhoenixBuild(filepath.Join(bundle, "build.json"))
	if err != nil {
		return err
	}
	sum, err := phoenixHash(filepath.Join(di.path, phoenixExecutable(di.branch)))
	if err != nil {
		return err
	}
	if compatibilityErr := phoenixCompatible(di, build); compatibilityErr != nil || sum != build.ExeSHA256 {
		return fmt.Errorf("unsupported Phoenix build")
	}
	for _, name := range append(append([]string{}, phoenixFiles...), "phoenix_mod_loader.exe") {
		if err := regularPhoenixFile(filepath.Join(bundle, name)); err != nil {
			return err
		}
		actual, err := phoenixHash(filepath.Join(bundle, name))
		if err != nil || actual != build.Files[name] {
			return fmt.Errorf("bundle checksum mismatch: %s", name)
		}
	}
	for name, expected := range build.Files {
		actual, err := phoenixHash(filepath.Join(bundle, name))
		if err != nil || actual != expected {
			return fmt.Errorf("bundle checksum mismatch: %s", name)
		}
	}
	if _, err := validatePhoenixCapabilities(di, bundle, build); err != nil {
		return err
	}
	proxy := filepath.Join(di.path, "winmm.dll")
	legacy := ExistsFile(proxy)
	if legacy {
		old, err := readPhoenixBuild(filepath.Join(di.path, ".vencord/install.json"))
		if err != nil {
			return fmt.Errorf("refusing an unowned winmm.dll")
		}
		actual, err := phoenixHash(proxy)
		if err != nil || actual != old.Files["winmm.dll"] {
			return fmt.Errorf("refusing an unowned winmm.dll")
		}
	}
	if err := di.installPhoenixBootstrap(bundle, build); err != nil {
		return err
	}
	if legacy {
		if err := di.unpatchPhoenix(); err != nil {
			return err
		}
	}
	di.isPatched = true
	Log.Info("Installed the managed Phoenix bootstrap; normal shortcuts and existing autostart now use it.")
	return nil
}

func (di *DiscordInstall) unpatchPhoenixBootstrap() error {
	dir, err := phoenixBootstrapDir(di.branch)
	if err != nil {
		return err
	}
	if ExistsFile(filepath.Join(dir, "launch.json")) {
		PreparePatch(di)
		if err := phoenixLaunchEntries("uninstall", filepath.Dir(di.path), dir); err != nil {
			return err
		}
		for _, name := range []string{"phoenix_mod_loader.exe", "phoenix_mod_host.dll", "phoenix_switcher_test.dll", "plugin.json", "SUNBIRD-LICENSE.txt", "THIRD-PARTY-NOTICES.txt", "LICENSE.txt", "build.json", "launch.json", "entrypoints.json", "entrypoints.ps1", "bootstrap.log", "phoenix_compatibility.exe"} {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		if err := os.Remove(dir); err != nil {
			return err
		}
	}
	if ExistsFile(filepath.Join(di.path, "winmm.dll")) {
		return di.unpatchPhoenix()
	}
	di.isPatched = false
	return nil
}
