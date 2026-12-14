// SPDX-License-Identifier: GPL-3.0
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type phoenixTarget struct {
	Channel   string `json:"channel"`
	Version   string `json:"version"`
	ExeSHA256 string `json:"exeSha256"`
}
type phoenixBuild struct {
	Targets       []phoenixTarget   `json:"targets,omitempty"`
	SchemaVersion int               `json:"schemaVersion"`
	Version       string            `json:"version"`
	ExeSHA256     string            `json:"exeSha256"`
	Files         map[string]string `json:"files"`
	Revision      string            `json:"revision,omitempty"`
}

var phoenixFiles = []string{"winmm.dll", "phoenix_mod_host.dll", "phoenix_switcher_test.dll", "plugin.json"}

func phoenixHash(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func readPhoenixBuild(file string) (*phoenixBuild, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return parsePhoenixBuild(data)
}

func parsePhoenixBuild(data []byte) (*phoenixBuild, error) {
	var build phoenixBuild
	if err := json.Unmarshal(data, &build); err != nil {
		return nil, err
	}
	exeHash, hashErr := hex.DecodeString(build.ExeSHA256)
	if build.SchemaVersion != 1 || hashErr != nil || len(exeHash) != 32 || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(build.Version) {
		return nil, errors.New("invalid Phoenix build manifest")
	}
	seenTargets := make(map[string]bool)
	for _, target := range build.Targets {
		key := target.Channel + ":" + target.Version
		sum, err := hex.DecodeString(target.ExeSHA256)
		if (target.Channel != "stable" && target.Channel != "ptb" && target.Channel != "canary") || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(target.Version) || err != nil || len(sum) != 32 || seenTargets[key] {
			return nil, errors.New("invalid or duplicate Phoenix channel target")
		}
		seenTargets[key] = true
	}
	if len(build.Targets) > 0 && build.Files["phoenix_compatibility.exe"] == "" {
		return nil, errors.New("multi-channel build requires a compatibility checker")
	}
	for _, name := range append(append([]string{}, phoenixFiles...), "phoenix_mod_loader.exe") {
		sum, err := hex.DecodeString(build.Files[name])
		if err != nil || len(sum) != 32 {
			return nil, fmt.Errorf("invalid checksum: %s", name)
		}
	}
	for name, value := range build.Files {
		if filepath.Base(name) != name || name == "." || name == ".." || strings.ContainsAny(name, `/\:`) {
			return nil, fmt.Errorf("invalid bundle filename: %s", name)
		}
		if sum, err := hex.DecodeString(value); err != nil || len(sum) != 32 {
			return nil, fmt.Errorf("invalid checksum: %s", name)
		}
	}
	return &build, nil
}
func ParsePhoenix(root string) *DiscordInstall {
	clientRoot := root
	if strings.HasPrefix(filepath.Base(clientRoot), "phoenix-") {
		clientRoot = filepath.Dir(clientRoot)
	}

	var candidates []string
	if strings.HasPrefix(filepath.Base(root), "phoenix-") {
		candidates = append(candidates, root)
	} else {
		entries, _ := os.ReadDir(root)
		for _, entry := range entries {
			if entry.IsDir() && strings.HasPrefix(entry.Name(), "phoenix-") {
				candidates = append(candidates, filepath.Join(root, entry.Name()))
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		return phoenixVersionLess(filepath.Base(candidates[j]), filepath.Base(candidates[i]))
	})
	state, _ := os.ReadFile(filepath.Join(clientRoot, "install-state", "phoenix.toml"))
	for _, line := range strings.Split(string(state), "\n") {
		key, value, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(key) != "next" {
			continue
		}
		active := "phoenix-" + strings.Trim(strings.TrimSpace(value), `"`)
		if !strings.HasPrefix(filepath.Base(root), "phoenix-") {
			// The launcher-selected installation is authoritative; stale caches are not targets.
			candidates = []string{filepath.Join(clientRoot, active)}
		}
		break
	}
	for _, dir := range candidates {
		data, err := os.ReadFile(filepath.Join(dir, "discord-packaging.json"))
		if err != nil {
			continue
		}
		var packaging struct {
			RuntimeExecutable string `json:"runtime_executable"`
			Platform          string `json:"platform"`
			Channel           string `json:"channel"`
		}
		if json.Unmarshal(data, &packaging) != nil || packaging.Platform != "win" {
			continue
		}
		channel := packaging.Channel
		if channel == "" {
			channel = GetBranch(clientRoot)
		}
		if channel != "stable" && channel != "ptb" && channel != "canary" {
			continue
		}
		switch strings.ToLower(filepath.Base(clientRoot)) {
		case "discord", "discordptb", "discordcanary":
			if GetBranch(clientRoot) != channel {
				continue
			}
		}
		branch := phoenixBranch(channel)
		if packaging.RuntimeExecutable != phoenixExecutable(branch) || !ExistsFile(filepath.Join(dir, packaging.RuntimeExecutable)) {
			continue
		}
		_, err = readPhoenixBuild(filepath.Join(dir, ".vencord", "install.json"))
		return &DiscordInstall{path: dir, resourcesPath: dir, branch: branch, isPatched: phoenixBootstrapIsInstalled(dir) || (err == nil && ExistsFile(filepath.Join(dir, "winmm.dll")))}
	}
	return nil
}
func phoenixVersionLess(a, b string) bool {
	aa, bb := strings.Split(strings.TrimPrefix(a, "phoenix-"), "."), strings.Split(strings.TrimPrefix(b, "phoenix-"), ".")
	for i := 0; i < len(aa) && i < len(bb); i++ {
		x, _ := strconv.Atoi(aa[i])
		y, _ := strconv.Atoi(bb[i])
		if x != y {
			return x < y
		}
	}
	return len(aa) < len(bb)
}
func regularPhoenixFile(name string) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing non-regular file: %s", name)
	}
	return nil
}
func copyPhoenixFile(from, to string) error {
	if err := regularPhoenixFile(from); err != nil {
		return err
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0644)
}
func removePhoenixFiles(dir string) {
	for _, name := range append(append([]string{}, phoenixFiles...), "install.json", "SUNBIRD-LICENSE.txt", "boot.log") {
		_ = os.Remove(filepath.Join(dir, name))
	}
	_ = os.Remove(dir)
}
func (di *DiscordInstall) patchPhoenix() (err error) {
	bundle := filepath.Join(FilesDir, "phoenix")
	build, err := readPhoenixBuild(filepath.Join(bundle, "build.json"))
	if err != nil {
		return fmt.Errorf("build the local Phoenix target first (pnpm buildPhoenix --dev): %w", err)
	}
	sum, err := phoenixHash(filepath.Join(di.path, phoenixExecutable(di.branch)))
	if err != nil {
		return err
	}
	if sum != build.ExeSHA256 || filepath.Base(di.path) != "phoenix-"+build.Version {
		return errors.New("this Phoenix build is not supported by the bundled native mod; rebuild and verify compatibility first")
	}
	for _, name := range phoenixFiles {
		if err := regularPhoenixFile(filepath.Join(bundle, name)); err != nil {
			return err
		}
		sum, err := phoenixHash(filepath.Join(bundle, name))
		if err != nil || sum != build.Files[name] {
			return fmt.Errorf("bundle checksum mismatch: %s", name)
		}
	}
	proxy := filepath.Join(di.path, "winmm.dll")
	installed := filepath.Join(di.path, ".vencord")
	if _, err := os.Lstat(proxy); err == nil {
		if err := regularPhoenixFile(proxy); err != nil {
			return err
		}
		old, err := readPhoenixBuild(filepath.Join(installed, "install.json"))
		if err != nil {
			return errors.New("refusing to overwrite an unowned winmm.dll")
		}
		sum, err := phoenixHash(proxy)
		if err != nil || sum != old.Files["winmm.dll"] {
			return errors.New("existing winmm.dll differs from the installed Vencord proxy")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info, err := os.Lstat(installed); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("refusing redirected .vencord directory")
		}
		if _, err := readPhoenixBuild(filepath.Join(installed, "install.json")); err != nil {
			return errors.New("refusing to replace an unowned .vencord directory")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	stage, err := os.MkdirTemp(di.path, ".vencord-stage-")
	if err != nil {
		return err
	}
	defer removePhoenixFiles(stage)
	for _, name := range append(append([]string{}, phoenixFiles...), "SUNBIRD-LICENSE.txt") {
		if err := copyPhoenixFile(filepath.Join(bundle, name), filepath.Join(stage, name)); err != nil {
			return err
		}
	}
	if err := copyPhoenixFile(filepath.Join(bundle, "build.json"), filepath.Join(stage, "install.json")); err != nil {
		return err
	}
	backup := stage + "-previous"
	proxyBackup := stage + "-winmm.dll"
	hadDir, hadProxy := false, false
	defer func() {
		if err != nil {
			if hadProxy {
				_ = os.Remove(proxy)
				_ = os.Rename(proxyBackup, proxy)
			}
			if hadDir {
				removePhoenixFiles(installed)
				_ = os.Rename(backup, installed)
			}
		} else {
			if hadDir {
				removePhoenixFiles(backup)
			}
			if hadProxy {
				_ = os.Remove(proxyBackup)
			}
		}
	}()
	if _, e := os.Lstat(installed); e == nil {
		if err = os.Rename(installed, backup); err != nil {
			return err
		}
		hadDir = true
	}
	if _, e := os.Lstat(proxy); e == nil {
		if err = os.Rename(proxy, proxyBackup); err != nil {
			return err
		}
		hadProxy = true
	}
	if err = os.Mkdir(installed, 0755); err != nil {
		return err
	}
	for _, name := range append(append([]string{}, phoenixFiles[1:]...), "SUNBIRD-LICENSE.txt", "install.json") {
		if err = os.Rename(filepath.Join(stage, name), filepath.Join(installed, name)); err != nil {
			if !hadDir {
				removePhoenixFiles(installed)
			}
			return err
		}
	}
	if err = os.Rename(filepath.Join(stage, "winmm.dll"), proxy); err != nil {
		if !hadDir {
			removePhoenixFiles(installed)
		}
		return err
	}
	di.isPatched = true
	Log.Info("Installed Vencord for Phoenix. Normal launches validate native compatibility before loading it; restart when ready.")
	return nil
}
func (di *DiscordInstall) unpatchPhoenix() error {
	installed := filepath.Join(di.path, ".vencord")
	build, err := readPhoenixBuild(filepath.Join(installed, "install.json"))
	if err != nil {
		return err
	}
	proxy := filepath.Join(di.path, "winmm.dll")
	if err := regularPhoenixFile(proxy); err != nil {
		return err
	}
	sum, err := phoenixHash(proxy)
	if err != nil || sum != build.Files["winmm.dll"] {
		return errors.New("refusing to remove an unowned winmm.dll")
	}
	if err := os.Remove(proxy); err != nil {
		return err
	}
	removePhoenixFiles(installed)
	di.isPatched = false
	return nil
}
