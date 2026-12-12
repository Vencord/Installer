package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

//go:embed phoenix_entrypoints.ps1
var phoenixEntrypoints []byte

func phoenixBootstrapDir() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "Vencord", "phoenix", "bootstrap"), nil
}
func phoenixLaunchEntries(mode, root, dir string) error {
	script := filepath.Join(dir, "entrypoints.ps1")
	if err := os.WriteFile(script, phoenixEntrypoints, 0644); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, "-Mode", mode, "-Root", root, "-Launcher", filepath.Join(dir, "phoenix_mod_loader.exe"), "-Backup", filepath.Join(dir, "entrypoints.json"))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("Phoenix launch entries: %w: %s", err, output)
	}
	Log.Info(string(output))
	return nil
}
func (di *DiscordInstall) installPhoenixBootstrap(bundle string, build *phoenixBuild) error {
	dir, err := phoenixBootstrapDir()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, name := range []string{"phoenix_mod_loader.exe", "phoenix_mod_host.dll", "phoenix_switcher_test.dll", "plugin.json", "SUNBIRD-LICENSE.txt"} {
		if err = copyPhoenixFile(filepath.Join(bundle, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	config := map[string]any{"discordRoot": filepath.Dir(di.path), "version": build.Version, "exeSha256": build.ExeSHA256, "files": build.Files}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "launch.json"), data, 0644); err != nil {
		return err
	}
	if err = phoenixLaunchEntries("install", filepath.Dir(di.path), dir); err != nil {
		return err
	}
	return nil
}

func phoenixBootstrapIsInstalled(versionDir string) bool {
	dir, err := phoenixBootstrapDir()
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
	return filepath.Clean(config.Root) == filepath.Clean(filepath.Dir(versionDir)) && "phoenix-"+config.Version == filepath.Base(versionDir) && ExistsFile(filepath.Join(dir, "phoenix_mod_loader.exe"))
}

func (di *DiscordInstall) patchPhoenixBootstrap() error {
	bundle := filepath.Join(FilesDir, "phoenix")
	build, err := readPhoenixBuild(filepath.Join(bundle, "build.json"))
	if err != nil {
		return err
	}
	sum, err := phoenixHash(filepath.Join(di.path, "Discord.exe"))
	if err != nil {
		return err
	}
	if sum != build.ExeSHA256 || filepath.Base(di.path) != "phoenix-"+build.Version {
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
	dir, err := phoenixBootstrapDir()
	if err != nil {
		return err
	}
	if ExistsFile(filepath.Join(dir, "launch.json")) {
		if err := phoenixLaunchEntries("uninstall", filepath.Dir(di.path), dir); err != nil {
			return err
		}
		for _, name := range []string{"phoenix_mod_loader.exe", "phoenix_mod_host.dll", "phoenix_switcher_test.dll", "plugin.json", "SUNBIRD-LICENSE.txt", "launch.json", "entrypoints.json", "entrypoints.ps1", "bootstrap.log"} {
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
