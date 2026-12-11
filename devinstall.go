/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 *
 * Development-build support (Vencord-Phoenix fork): installs a locally
 * built Vencord bundle (e.g. from `pnpm build --dev` / `pnpm watch`) into
 * the Vencord data dir and patches Discord against it, without ever
 * downloading the stable release over your local files.
 *
 * A dist dir is accepted when it contains patcher.js (+ preload.js and a
 * renderer bundle). Two layouts are supported:
 *   - flat:      <dir>/patcher.js, preload.js, renderer.js, renderer.css
 *   - dev kit:   <dir>/dist-desktop/ + <dir>/dist-web/   (Vencord-Phoenix releases)
 *
 * Installing a dev build sets IsDevInstall=true for the rest of the run,
 * which is the existing upstream mechanism (VENCORD_DEV_INSTALL=1) that
 * skips the GitHub release fetch. Uninstalling a dev build simply
 * unpatches Discord; the local bundle files are left untouched.
 */

package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	path "path/filepath"
	"sort"
	"strings"
)

var devBundleFiles = []string{
	"patcher.js",
	"preload.js",
	"renderer.js",
	"renderer.css",
	"vencordDesktopMain.js",
	"vencordDesktopPreload.js",
	"vencordDesktopRenderer.js",
	"vencordDesktopRenderer.css",
}

type devBundle struct {
	desktopDir string // dir holding patcher.js + preload.js
	webDir     string // dir holding renderer.js   (may equal desktopDir)
}

// resolveDevBundle locates the bundle files under a user-supplied dist dir.
// Accepts either a flat dist dir or a dev-kit dir with dist-desktop/dist-web.
func resolveDevBundle(dir string) (*devBundle, error) {
	if dir == "" {
		return nil, fmt.Errorf("no dev dist directory given")
	}
	abs, err := path.Abs(dir)
	if err != nil {
		return nil, err
	}
	if !ExistsFile(abs) {
		return nil, fmt.Errorf("dev dist directory not found: %s", abs)
	}

	desktop := abs
	web := abs
	if !ExistsFile(path.Join(abs, "patcher.js")) {
		desktop = path.Join(abs, "dist-desktop")
		web = path.Join(abs, "dist-web")
	}

	if !ExistsFile(path.Join(desktop, "patcher.js")) {
		return nil, fmt.Errorf("%s does not contain patcher.js (need a Vencord dist dir with patcher.js, preload.js and renderer.js; got %s)", dir, describeDevDir(abs))
	}
	if !ExistsFile(path.Join(desktop, "preload.js")) {
		return nil, fmt.Errorf("%s is missing preload.js next to patcher.js", desktop)
	}
	if !ExistsFile(path.Join(web, "renderer.js")) {
		return nil, fmt.Errorf("%s is missing renderer.js (looked in %s and %s)", dir, web, desktop)
	}
	return &devBundle{desktopDir: desktop, webDir: web}, nil
}

func describeDevDir(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "unreadable directory"
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if len(names) > 8 {
		names = append(names[:8], fmt.Sprintf("(+%d more)", len(names)-8))
	}
	return "contains: " + strings.Join(names, ", ")
}

// copyDevBundle copies the bundle files into FilesDir. It only overwrites
// known Vencord bundle filenames, never deletes anything else in the dir.
func copyDevBundle(bundle *devBundle) error {
	if err := os.MkdirAll(FilesDir, 0o755); err != nil {
		return err
	}
	copied := 0
	for _, name := range devBundleFiles {
		src := path.Join(bundle.desktopDir, name)
		if !ExistsFile(src) {
			src = path.Join(bundle.webDir, name)
		}
		if !ExistsFile(src) {
			continue
		}
		if err := copyFile(src, path.Join(FilesDir, name)); err != nil {
			return fmt.Errorf("copying %s: %w", name, err)
		}
		copied++
	}
	// Safety net: a package.json must exist so Node does not walk up and
	// pick up a stray "type":"module" from a parent folder.
	pkgJSON := path.Join(FilesDir, "package.json")
	if !ExistsFile(pkgJSON) {
		if err := os.WriteFile(pkgJSON, []byte("{}"), 0o644); err != nil {
			Log.Warn("Failed to create", pkgJSON, err)
		}
	}
	if copied == 0 {
		return fmt.Errorf("no bundle files copied from %s", bundle.desktopDir)
	}
	_ = FixOwnership(FilesDir)
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	info, err := in.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("expected a file, found a directory: %s", src)
	}

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// installDevBuild resolves + copies a local dev bundle, flips the process
// into dev mode, and patches the given install against Patcher (which
// points into FilesDir). On failure nothing is patched.
func installDevBuild(di *DiscordInstall, distDir string) error {
	if di == nil {
		return fmt.Errorf("no Discord install selected")
	}
	bundle, err := resolveDevBundle(distDir)
	if err != nil {
		return err
	}
	Log.Info("Installing local DEVELOPMENT build from", bundle.desktopDir, "->", FilesDir)
	if err := copyDevBundle(bundle); err != nil {
		return err
	}
	// From here on everything must behave like VENCORD_DEV_INSTALL=1.
	IsDevInstall = true
	LatestHash = InstalledHash
	Log.Info("Patching", di.path, "with the local dev build...")
	if err := di.patch(); err != nil {
		return err
	}
	Log.Info("Development build installed. Settings -> Vencord should show (Dev).")
	return nil
}

// findDevBundleInDir is a small helper for tests/tools: returns the sorted
// names of recognized bundle files present anywhere under dir (max depth 2).
func findDevBundleFiles(dir string) []string {
	found := map[string]bool{}
	_ = path.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, rerr := path.Rel(dir, p)
		if rerr != nil {
			return nil
		}
		if strings.Count(rel, string(os.PathSeparator)) > 1 {
			return nil
		}
		for _, name := range devBundleFiles {
			if d.Name() == name {
				found[name] = true
			}
		}
		return nil
	})
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
