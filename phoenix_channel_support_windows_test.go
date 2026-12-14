package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPhoenixChannelHomesAndManifestTargets(t *testing.T) {
	dirs := map[string]bool{}
	for _, branch := range []string{"phoenix", "phoenix-ptb", "phoenix-canary"} {
		dir, err := phoenixBootstrapDir(branch)
		if err != nil || dirs[dir] {
			t.Fatalf("channel bootstrap collision: %s %v", dir, err)
		}
		dirs[dir] = true
		if filepath.Base(filepath.Dir(dir)) != branch {
			t.Fatal(dir)
		}
	}
	di, bundle := phoenixFixture(t)
	build, _ := readPhoenixBuild(filepath.Join(bundle, "build.json"))
	build.Files["phoenix_compatibility.exe"] = build.ExeSHA256
	build.Targets = []phoenixTarget{{Channel: "stable", Version: build.Version, ExeSHA256: build.ExeSHA256}, {Channel: "ptb", Version: "2.0.999", ExeSHA256: build.ExeSHA256}}
	data, _ := json.Marshal(build)
	if _, err := parsePhoenixBuild(data); err != nil {
		t.Fatal(err)
	}
	build.Targets = append(build.Targets, build.Targets[0])
	data, _ = json.Marshal(build)
	if _, err := parsePhoenixBuild(data); err == nil {
		t.Fatal("duplicate target accepted")
	}
	build.Targets = build.Targets[:2]
	build.Targets[1].Version = "../../bad"
	data, _ = json.Marshal(build)
	if _, err := parsePhoenixBuild(data); err == nil {
		t.Fatal("invalid target accepted")
	}
	unknown := filepath.Join(filepath.Dir(di.path), "phoenix-2.0.999999")
	_ = os.MkdirAll(unknown, 0755)
	_ = os.WriteFile(filepath.Join(unknown, "DiscordPTB.exe"), []byte("unverified client"), 0644)
	di.path = unknown
	di.branch = "phoenix-ptb"
	delete(build.Files, "phoenix_compatibility.exe")
	if err := phoenixCompatible(di, build); err == nil {
		t.Fatal("unknown client accepted without structural checker")
	}
}

func TestPhoenixCustomRootUsesPackagingChannel(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "custom", "phoenix-2.0.123")
	_ = os.MkdirAll(dir, 0755)
	_ = os.WriteFile(filepath.Join(dir, "discord-packaging.json"), []byte(`{"channel":"canary"}`), 0644)
	if phoenixBranchForVersion(dir) != "phoenix-canary" {
		t.Fatal("packaging channel lost")
	}
}
