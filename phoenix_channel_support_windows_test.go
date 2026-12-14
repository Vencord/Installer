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

func TestPhoenixTargetsRequireAnInstalledExecutableForTheirOwnChannel(t *testing.T) {
	for _, channel := range []string{"stable", "ptb", "canary"} {
		t.Run(channel, func(t *testing.T) {
			parent := t.TempDir()
			name := map[string]string{"stable": "Discord", "ptb": "DiscordPTB", "canary": "DiscordCanary"}[channel]
			root := filepath.Join(parent, name)
			_ = os.MkdirAll(filepath.Join(root, "app-1.0.1", "resources"), 0755)
			if ParsePhoenix(root) != nil {
				t.Fatal("classic-only channel advertised Phoenix")
			}
			version := filepath.Join(root, "phoenix-2.0.123")
			_ = os.MkdirAll(version, 0755)
			packaging, _ := json.Marshal(map[string]string{"platform": "win", "channel": channel, "runtime_executable": phoenixExecutable(channel)})
			_ = os.WriteFile(filepath.Join(version, "discord-packaging.json"), packaging, 0644)
			if ParsePhoenix(root) != nil {
				t.Fatal("incomplete download advertised Phoenix")
			}
			_ = os.WriteFile(filepath.Join(version, phoenixExecutable(channel)), []byte("installed-fixture"), 0644)
			actual := ParsePhoenix(root)
			if actual == nil || actual.branch != phoenixBranch(channel) {
				t.Fatal("installed matching target missing", actual)
			}
			_ = os.MkdirAll(filepath.Join(root, "install-state"), 0755)
			_ = os.WriteFile(filepath.Join(root, "install-state", "phoenix.toml"), []byte(`next = "2.0.124"`+"\n"), 0644)
			if ParsePhoenix(root) != nil {
				t.Fatal("stale cached build substituted for an absent selected installation")
			}
		})
	}
}
