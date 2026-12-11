/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 *
 * Phoenix support (Vencord-Phoenix fork): Discord's native Rust desktop
 * client ("Phoenix", GPUI-based) has no Electron, no app.asar and no
 * JavaScript surface for Vencord to patch. Installs of it are therefore
 * detected and reported instead of being silently skipped or, worse,
 * "patched" by renaming files that do not exist.
 *
 * Detection is deliberately conservative and cross-platform:
 *   - macOS:   <App>.app/Contents/Resources/version matches the Phoenix
 *              "0.x.y" / "2.x.y" scheme and Contents/Resources/app.asar
 *              is absent (the Squirrel launcher.conf may also say so).
 *   - Windows: a Discord folder, app-<ver>/Discord.exe (or the
 *              Development executable) with no resources asar next to it.
 *   - Linux:   a bare DiscordDevelopment / discord-phoenix executable
 *              (AppImage extraction or distro layout) with no resources/app.asar.
 *
 * The --phoenix flow downloads the official Phoenix build from Discord's
 * update CDN, verifies its SHA-256 manifest digest, applies Vendicated's
 * access-gate + Experiments binary patches (embedded TypeScript sources,
 * run under the user's Node.js >= 22 via type stripping), and can launch
 * the result. It never modifies your stock Discord install in place.
 */

package main

import (
	"bufio"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	osexec "os/exec"
	path "path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

//go:embed phoenixpatcher
var phoenixPatcherFS embed.FS

// phoenixManifestURL is Discord's public Phoenix distribution manifest.
// The channel is "development" upstream; stable Phoenix follows the same
// URL scheme once Discord promotes it.
const phoenixManifestBase = "https://updates.discord.com/distributions/phoenix/manifests/latest"

type phoenixPackage struct {
	HostVersion []int  `json:"host_version"`
	SHA256      string `json:"package_sha256"`
	Size        int64  `json:"package_size"`
	URL         string `json:"url"`
}

type phoenixManifest struct {
	Full phoenixPackage `json:"full"`
}

func phoenixPlatformArch() (string, string, error) {
	var platform string
	switch runtime.GOOS {
	case "darwin":
		platform = "osx"
	case "windows":
		platform = "win"
	case "linux":
		platform = "linux"
	default:
		return "", "", fmt.Errorf("unsupported operating system %q for Phoenix", runtime.GOOS)
	}
	var arch string
	switch runtime.GOARCH {
	case "amd64":
		arch = "x64"
	case "arm64":
		arch = "arm64"
	default:
		return "", "", fmt.Errorf("unsupported architecture %q for Phoenix (need x64 or arm64)", runtime.GOARCH)
	}
	return platform, arch, nil
}

func phoenixPlatformArchFor(goos, goarch string) (string, string, error) {
	var platform string
	switch goos {
	case "darwin", "osx":
		platform = "osx"
	case "windows", "win":
		platform = "win"
	case "linux":
		platform = "linux"
	default:
		return "", "", fmt.Errorf("unsupported operating system %q for Phoenix", goos)
	}
	var arch string
	switch goarch {
	case "amd64", "x64":
		arch = "x64"
	case "arm64":
		arch = "arm64"
	default:
		return "", "", fmt.Errorf("unsupported architecture %q for Phoenix (need x64 or arm64)", goarch)
	}
	return platform, arch, nil
}

// --- detection helpers (pure path logic, unit-testable) ---

// isPhoenixVersionString reports whether a launcher.conf `version =` value
// (or a Resources/version file) looks like a Phoenix host version rather
// than a classic Electron Discord version. Classic versions are 1.x.y.z
// (e.g. 1.0.9200); Phoenix dev builds seen so far are 0.x.y and 2.0.x.
func isPhoenixVersionString(v string) bool {
	v = strings.TrimSpace(strings.Trim(v, "\"'"))
	if v == "" {
		return false
	}
	parts := strings.Split(v, ".")
	major := parts[0]
	if major == "0" && len(parts) >= 2 {
		return true
	}
	if major == "2" && len(parts) >= 3 {
		rest := strings.Join(parts[1:], ".")
		if rest != "" && strings.Trim(rest, "0123456789.") == "" {
			return true
		}
	}
	return false
}

func readFirstLine(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	if sc.Scan() {
		return strings.TrimSpace(sc.Text())
	}
	return ""
}

func readLauncherConfVersion(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "version") {
			if idx := strings.Index(line, "="); idx >= 0 {
				return strings.TrimSpace(line[idx+1:])
			}
		}
	}
	return ""
}

// detectPhoenixAppBundle inspects a macOS .app path.
func detectPhoenixAppBundle(appPath string) bool {
	resources := path.Join(appPath, "Contents", "Resources")
	if !ExistsFile(resources) {
		return false
	}
	if ExistsFile(path.Join(resources, "app.asar")) {
		return false // classic Electron install
	}
	if v := readLauncherConfVersion(path.Join(resources, "launcher.conf")); isPhoenixVersionString(v) {
		return true
	}
	if v := readFirstLine(path.Join(resources, "version")); isPhoenixVersionString(v) {
		return true
	}
	return false
}

// detectPhoenixWindowsDir inspects a %LOCALAPPDATA%\Discord* directory.
func detectPhoenixWindowsDir(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "app-") {
			continue
		}
		if ExistsFile(path.Join(dir, e.Name(), "resources", "app.asar")) {
			return false // classic Electron layout wins everywhere
		}
		for _, exe := range []string{"Discord.exe", "DiscordDevelopment.exe"} {
			if ExistsFile(path.Join(dir, e.Name(), exe)) {
				return true
			}
		}
	}
	return false
}

// --- user-facing Phoenix explanations ---

func phoenixUnsupportedExplanation() string {
	return "This is a Discord Phoenix install (the new native Rust/GPUI client), not the classic Electron Discord.\n" +
		"Vencord patches Discord's JavaScript, and Phoenix has no JavaScript/Electron layer to patch, " +
		"so Vencord cannot be injected into it.\n" +
		"Options:\n" +
		"  • Run classic Vencord on the Electron Discord build (this installer patches that as usual), or\n" +
		"  • Use --phoenix to download an unlocked Phoenix build (access gate + Experiments patched,\n" +
		"    all platforms), or the Vencord browser build (extension / userscript) for web Discord."
}

var errPhoenixInstall = errors.New("phoenix install detected")

// ensureNotPhoenix refuses Electron patching on a Phoenix install with a
// clear explanation instead of a cryptic rename failure.
func (di *DiscordInstall) ensureNotPhoenix() error {
	if di != nil && di.isPhoenix {
		return fmt.Errorf("%s\n%s", phoenixUnsupportedExplanation(), "Install: "+di.path)
	}
	return nil
}

func (di *DiscordInstall) phoenixSuffix() string {
	if di != nil && di.isPhoenix {
		return " (Phoenix/Rust)"
	}
	return ""
}

// --- --phoenix download + patch flow ---

func fetchPhoenixManifest(platform, arch string) (*phoenixManifest, string, error) {
	url := phoenixManifestBase + "?platform=" + platform + "&arch=" + arch + "&channel=development"
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("Discord Phoenix manifest returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	var m phoenixManifest
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, "", err
	}
	if len(m.Full.HostVersion) == 0 || m.Full.SHA256 == "" || m.Full.Size <= 0 || m.Full.URL == "" {
		return nil, "", errors.New("Discord Phoenix manifest is missing the full package")
	}
	versionParts := make([]string, len(m.Full.HostVersion))
	for i, n := range m.Full.HostVersion {
		versionParts[i] = strconv.Itoa(n)
	}
	return &m, strings.Join(versionParts, "."), nil
}

func writePhoenixPatcherTree(root string) error {
	return writeEmbeddedTree(phoenixPatcherFS, "phoenixpatcher", root)
}

func writeEmbeddedTree(fsys embed.FS, srcDir, dstDir string) error {
	entries, err := fsys.ReadDir(srcDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		src := srcDir + "/" + e.Name()
		dst := path.Join(dstDir, e.Name())
		if e.IsDir() {
			if err := writeEmbeddedTree(fsys, src, dst); err != nil {
				return err
			}
			continue
		}
		data, err := fsys.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func findNodeBinary() string {
	if p, err := osexec.LookPath("node"); err == nil {
		_ = p
		return p
	}
	return ""
}

func nodeMajorVersion(node string) int {
	out, err := osexec.Command(node, "--version").Output()
	if err != nil {
		return 0
	}
	v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(out)), "v"))
	major, _, _ := strings.Cut(v, ".")
	n, _ := strconv.Atoi(major)
	return n
}

// runPhoenixPatcher extracts the embedded patcher sources to a temp dir and
// runs patchDesktop.ts with the user's Node.js (type stripping, no deps).
func runPhoenixPatcher(args ...string) error {
	node := findNodeBinary()
	if node == "" {
		return errors.New("Node.js was not found on PATH. The Phoenix patcher needs Node.js >= 22 (https://nodejs.org). Alternatively use the prebuilt Phoenix ZIPs from the Vencord-Phoenix release.")
	}
	if major := nodeMajorVersion(node); major > 0 && major < 22 {
		return fmt.Errorf("Node.js %d is too old for the Phoenix patcher; need >= 22 (https://nodejs.org)", major)
	}

	tmp, err := os.MkdirTemp("", "vencord-phoenix-patcher-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	if err := writePhoenixPatcherTree(tmp); err != nil {
		return fmt.Errorf("failed to extract embedded Phoenix patcher: %w", err)
	}

	fullArgs := append([]string{path.Join(tmp, "scripts", "patchDesktop.ts")}, args...)
	Log.Info("Running Phoenix patcher:", node, strings.Join(fullArgs, " "))
	cmd := osexec.Command(node, fullArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Phoenix patcher failed: %w", err)
	}
	return nil
}

// phoenixDefaultOutputDir returns the default install dir for a patched
// Phoenix build: alongside the other Vencord data, never over stock Discord.
func phoenixDefaultOutputDir(platform, arch string) string {
	home, _ := os.UserHomeDir()
	switch platform {
	case "osx":
		return path.Join(home, "Applications", "Discord Phoenix")
	case "win":
		return path.Join(home, "AppData", "Local", "DiscordPhoenix")
	default:
		return path.Join(home, ".local", "share", "discord-phoenix")
	}
}

func phoenixLaunchHint(platform, output string) string {
	switch platform {
	case "osx":
		return "Launch it with: open \"" + output + ".app\"  (or run the executable inside Contents/MacOS)"
	case "win":
		if strings.HasSuffix(strings.ToLower(output), ".zip") {
			return "Unzip, then run DiscordDevelopment.exe inside the Discord folder"
		}
		return "Launch it with: \"" + path.Join(output, "DiscordDevelopment.exe") + "\""
	default:
		return "Launch it with: \"" + path.Join(output, "bin", "DiscordDevelopment") + "\""
	}
}

// installPhoenix implements the --phoenix CLI flow.
func installPhoenix(output string, noExperiments bool, launch bool) error {
	platform, arch, err := phoenixPlatformArch()
	if err != nil {
		return err
	}

	manifest, version, err := fetchPhoenixManifest(platform, arch)
	if err != nil {
		return fmt.Errorf("looking up the latest Phoenix build: %w", err)
	}
	Log.Info("Latest Discord Phoenix build for", platform, arch, "is version", version, "(", manifest.Full.Size, "bytes)")

	if output == "" {
		output = phoenixDefaultOutputDir(platform, arch)
	}

	args := []string{"--platform", platform, "--architecture", arch, "--output", output, "--force"}
	if noExperiments {
		args = append(args, "--no-experiments")
	}
	if err := runPhoenixPatcher(args...); err != nil {
		return err
	}

	Log.Info("Patched Phoenix build ready at", output)
	Log.Info(phoenixLaunchHint(platform, output))
	Log.Info("Note: Phoenix is a native Rust app with no JavaScript surface, so Vencord plugins do not run inside it.")
	Log.Info("For Vencord plugins use classic Electron Discord, or the browser/userscript build on discord.com.")

	if launch {
		Log.Info("Launching patched Phoenix...")
		launchPhoenixBuild(platform, output)
	}
	return nil
}

func launchPhoenixBuild(platform, output string) {
	switch platform {
	case "osx":
		app := output
		if !strings.HasSuffix(app, ".app") {
			// ZIP/dir output: find the .app inside
			entries, _ := os.ReadDir(output)
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), ".app") {
					app = path.Join(output, e.Name())
					break
				}
			}
		}
		cmd := osexec.Command("open", "-a", app)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		_ = cmd.Run()
	case "win":
		exe := path.Join(output, "DiscordDevelopment.exe")
		if !ExistsFile(exe) {
			exe = path.Join(output, "Discord.exe")
		}
		_ = osexec.Command(exe).Start()
	default:
		exe := path.Join(output, "bin", "DiscordDevelopment")
		cmd := osexec.Command(exe)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		_ = cmd.Start()
	}
}
