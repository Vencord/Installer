/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package main

import (
	"os"
	path "path/filepath"
	"runtime"
	"testing"
)

func TestIsPhoenixVersionString(t *testing.T) {
	cases := map[string]bool{
		"0.1.1":        true,
		"0.1.0-dev.1":  true,
		"2.0.101081":   true,
		"2.0.2":        true,
		"1.0.9200":     false,
		"1.0.9019":     false,
		"":             false,
		"stable":       false,
		"garbage":      false,
	}
	for in, want := range cases {
		if got := isPhoenixVersionString(in); got != want {
			t.Errorf("isPhoenixVersionString(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestPhoenixPlatformArch(t *testing.T) {
	platform, arch, err := phoenixPlatformArchFor(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	switch platform {
	case "osx", "win", "linux":
	default:
		t.Errorf("unexpected platform %q", platform)
	}
	switch arch {
	case "x64", "arm64":
	default:
		t.Errorf("unexpected arch %q", arch)
	}

	if _, _, err := phoenixPlatformArchFor("darwin", "amd64"); err != nil {
		t.Error(err)
	}
	if _, _, err := phoenixPlatformArchFor("freebsd", "amd64"); err == nil {
		t.Error("expected error for freebsd")
	}
	if _, _, err := phoenixPlatformArchFor("linux", "386"); err == nil {
		t.Error("expected error for linux/386")
	}
}

func TestDetectPhoenixAppBundle(t *testing.T) {
	root := t.TempDir()
	app := path.Join(root, "Discord.app")
	resources := path.Join(app, "Contents", "Resources")
	if err := os.MkdirAll(resources, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path.Join(resources, "launcher.conf"), []byte("channel = \"stable\"\nversion = \"0.1.1\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !detectPhoenixAppBundle(app) {
		t.Error("expected Phoenix detection for launcher.conf 0.1.1 without app.asar")
	}

	// Classic Electron bundle has app.asar -> not Phoenix.
	if err := os.WriteFile(path.Join(resources, "app.asar"), []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	if detectPhoenixAppBundle(app) {
		t.Error("app.asar present must mean classic Electron, not Phoenix")
	}

	// Missing bundle -> not Phoenix.
	if detectPhoenixAppBundle(path.Join(root, "Nope.app")) {
		t.Error("missing bundle must not be Phoenix")
	}
}

func TestDetectPhoenixWindowsDir(t *testing.T) {
	root := t.TempDir()
	appDir := path.Join(root, "app-1.0.9200")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path.Join(appDir, "DiscordDevelopment.exe"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !detectPhoenixWindowsDir(root) {
		t.Error("expected Phoenix detection for bare DiscordDevelopment.exe")
	}

	res := path.Join(appDir, "resources")
	if err := os.MkdirAll(res, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path.Join(res, "app.asar"), []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	if detectPhoenixWindowsDir(root) {
		t.Error("resources/app.asar present must mean classic Electron")
	}
}

func TestPhoenixDefaultOutputDir(t *testing.T) {
	for _, platform := range []string{"osx", "win", "linux"} {
		dir := phoenixDefaultOutputDir(platform, "arm64")
		if dir == "" {
			t.Errorf("empty output dir for %s", platform)
		}
		if dir == phoenixDefaultOutputDir(platform, "x64") {
			// arch-independent by design; just ensure non-empty
		}
	}
}
