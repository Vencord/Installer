/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package main

import (
	"os"
	path "path/filepath"
	"testing"
)

func writeStubFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(path.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveDevBundleFlat(t *testing.T) {
	dir := t.TempDir()
	writeStubFile(t, path.Join(dir, "patcher.js"), "// patcher")
	writeStubFile(t, path.Join(dir, "preload.js"), "// preload")
	writeStubFile(t, path.Join(dir, "renderer.js"), "// renderer")
	writeStubFile(t, path.Join(dir, "renderer.css"), "/* css */")

	bundle, err := resolveDevBundle(dir)
	if err != nil {
		t.Fatalf("resolveDevBundle: %v", err)
	}
	if bundle.desktopDir != dir || bundle.webDir != dir {
		t.Errorf("flat layout: got desktop=%q web=%q, want both %q", bundle.desktopDir, bundle.webDir, dir)
	}
}

func TestResolveDevBundleDevKit(t *testing.T) {
	root := t.TempDir()
	writeStubFile(t, path.Join(root, "dist-desktop", "patcher.js"), "// patcher")
	writeStubFile(t, path.Join(root, "dist-desktop", "preload.js"), "// preload")
	writeStubFile(t, path.Join(root, "dist-web", "renderer.js"), "// renderer")
	writeStubFile(t, path.Join(root, "dist-web", "renderer.css"), "/* css */")

	bundle, err := resolveDevBundle(root)
	if err != nil {
		t.Fatalf("resolveDevBundle: %v", err)
	}
	if bundle.desktopDir != path.Join(root, "dist-desktop") {
		t.Errorf("desktopDir = %q", bundle.desktopDir)
	}
	if bundle.webDir != path.Join(root, "dist-web") {
		t.Errorf("webDir = %q", bundle.webDir)
	}
}

func TestResolveDevBundleMissingPatcher(t *testing.T) {
	dir := t.TempDir()
	writeStubFile(t, path.Join(dir, "renderer.js"), "// renderer")

	if _, err := resolveDevBundle(dir); err == nil {
		t.Error("expected error when patcher.js is missing")
	}
	if _, err := resolveDevBundle(""); err == nil {
		t.Error("expected error for empty dir")
	}
	if _, err := resolveDevBundle(path.Join(dir, "does-not-exist")); err == nil {
		t.Error("expected error for nonexistent dir")
	}
}

func TestCopyDevBundle(t *testing.T) {
	src := t.TempDir()
	writeStubFile(t, path.Join(src, "patcher.js"), "PATCHER")
	writeStubFile(t, path.Join(src, "preload.js"), "PRELOAD")
	writeStubFile(t, path.Join(src, "renderer.js"), "RENDERER")
	writeStubFile(t, path.Join(src, "renderer.css"), "CSS")
	writeStubFile(t, path.Join(src, "notes.txt"), "must not be copied")

	oldFilesDir := FilesDir
	FilesDir = path.Join(t.TempDir(), "dist")
	t.Cleanup(func() { FilesDir = oldFilesDir })

	bundle, err := resolveDevBundle(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := copyDevBundle(bundle); err != nil {
		t.Fatalf("copyDevBundle: %v", err)
	}

	for _, name := range []string{"patcher.js", "preload.js", "renderer.js", "renderer.css", "package.json"} {
		if !ExistsFile(path.Join(FilesDir, name)) {
			t.Errorf("expected %s in FilesDir", name)
		}
	}
	if ExistsFile(path.Join(FilesDir, "notes.txt")) {
		t.Error("non-bundle file must not be copied")
	}
	got, _ := os.ReadFile(path.Join(FilesDir, "patcher.js"))
	if string(got) != "PATCHER" {
		t.Errorf("patcher.js content = %q", got)
	}
}

func TestInstallDevBuildRejectsPhoenix(t *testing.T) {
	src := t.TempDir()
	writeStubFile(t, path.Join(src, "patcher.js"), "// patcher")
	writeStubFile(t, path.Join(src, "preload.js"), "// preload")
	writeStubFile(t, path.Join(src, "renderer.js"), "// renderer")

	phoenix := &DiscordInstall{path: "/nonexistent/Discord.app", branch: "stable", isPhoenix: true}
	if err := installDevBuild(phoenix, src); err == nil {
		t.Error("expected Phoenix install to be refused even for dev builds")
	}
}

func TestFindDevBundleFiles(t *testing.T) {
	root := t.TempDir()
	writeStubFile(t, path.Join(root, "dist-desktop", "patcher.js"), "x")
	writeStubFile(t, path.Join(root, "dist-web", "renderer.js"), "x")
	writeStubFile(t, path.Join(root, "dist-web", "README-DEV.md"), "x")

	got := findDevBundleFiles(root)
	want := map[string]bool{"patcher.js": true, "renderer.js": true}
	for _, name := range got {
		delete(want, name)
	}
	if len(want) != 0 {
		t.Errorf("missing %v (got %v)", want, got)
	}
}
