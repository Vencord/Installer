package main

import (
	"encoding/json"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"testing"
)

func phoenixFixture(t *testing.T) (*DiscordInstall, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(root, "config"))
	old := FilesDir
	oldDev := IsDevInstall
	IsDevInstall = true
	FilesDir = filepath.Join(root, "dist")
	t.Cleanup(func() { FilesDir = old; IsDevInstall = oldDev })
	bundle := filepath.Join(FilesDir, "phoenix")
	if err := os.MkdirAll(bundle, 0755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "Discord", "phoenix-2.0.101321")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		if err := os.WriteFile(name, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "Discord.exe"), []byte("official-test-executable"))
	write(filepath.Join(dir, "discord-packaging.json"), []byte(`{"platform":"win","runtime_executable":"Discord.exe"}`))
	build := phoenixBuild{SchemaVersion: 1, Version: "2.0.101321", Revision: "fixture-1", Files: map[string]string{}}
	build.ExeSHA256, _ = phoenixHash(filepath.Join(dir, "Discord.exe"))
	for _, name := range phoenixFiles {
		write(filepath.Join(bundle, name), []byte("fixture-"+name))
		build.Files[name], _ = phoenixHash(filepath.Join(bundle, name))
	}
	write(filepath.Join(bundle, "SUNBIRD-LICENSE.txt"), []byte("EUPL-1.2"))
	for _, name := range []string{"THIRD-PARTY-NOTICES.txt", "LICENSE.txt"} {
		write(filepath.Join(bundle, name), []byte("fixture-"+name))
		build.Files[name], _ = phoenixHash(filepath.Join(bundle, name))
	}
	write(filepath.Join(bundle, "phoenix_mod_loader.exe"), []byte("fixture-bootstrap"))
	build.Files["phoenix_mod_loader.exe"], _ = phoenixHash(filepath.Join(bundle, "phoenix_mod_loader.exe"))
	write(filepath.Join(bundle, "VencordInstallerCli.exe"), []byte("fixture-updater-helper"))
	build.Files["VencordInstallerCli.exe"], _ = phoenixHash(filepath.Join(bundle, "VencordInstallerCli.exe"))
	data, _ := json.Marshal(build)
	write(filepath.Join(bundle, "build.json"), data)
	return ParsePhoenix(filepath.Dir(dir)), bundle
}
func TestPhoenixInstallRepairUninstall(t *testing.T) {
	di, _ := phoenixFixture(t)
	if di == nil || branchDisplayName(di.branch) != "Phoenix" {
		t.Fatal("Phoenix target missing")
	}
	before, _ := phoenixHash(filepath.Join(di.path, "Discord.exe"))
	if err := di.patch(); err != nil {
		t.Fatal(err)
	}
	if !ParsePhoenix(filepath.Dir(di.path)).isPatched {
		t.Fatal("installed status missing")
	}
	if err := di.patch(); err != nil {
		t.Fatal("repair:", err)
	}
	bootstrap, _ := phoenixBootstrapDir()
	if !ExistsFile(filepath.Join(bootstrap, "THIRD-PARTY-NOTICES.txt")) || !ExistsFile(filepath.Join(bootstrap, "LICENSE.txt")) {
		t.Fatal("distribution license notices missing")
	}
	if err := os.WriteFile(filepath.Join(bootstrap, "bootstrap.log"), []byte("startup"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := di.unpatch(); err != nil {
		t.Fatal(err)
	}
	if ExistsFile(filepath.Join(di.path, "winmm.dll")) || ExistsFile(filepath.Join(di.path, ".vencord")) {
		t.Fatal("owned install files remain")
	}
	after, _ := phoenixHash(filepath.Join(di.path, "Discord.exe"))
	if before != after {
		t.Fatal("official executable changed")
	}
	if err := di.patch(); err != nil {
		t.Fatal("reinstall:", err)
	}
}

func TestPhoenixInstallsManagedBootstrapInsteadOfAdjacentDLL(t *testing.T) {
	di, bundle := phoenixFixture(t)
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "config"))
	if err := os.WriteFile(filepath.Join(bundle, "phoenix_mod_loader.exe"), []byte("fixture-bootstrap"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := di.patch(); err != nil {
		t.Fatal(err)
	}
	if ExistsFile(filepath.Join(di.path, "winmm.dll")) {
		t.Fatal("adjacent DLL cannot autoload with Phoenix's DependentLoadFlags=0x800")
	}
}
func TestPhoenixRefusesChangedBuild(t *testing.T) {
	di, _ := phoenixFixture(t)
	if err := os.WriteFile(filepath.Join(di.path, "Discord.exe"), []byte("updated-build"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := di.patch(); err == nil {
		t.Fatal("changed executable accepted")
	}
	if ExistsFile(filepath.Join(di.path, "winmm.dll")) {
		t.Fatal("proxy installed on unsupported build")
	}
}
func TestPhoenixRefusesUnownedProxy(t *testing.T) {
	di, _ := phoenixFixture(t)
	proxy := filepath.Join(di.path, "winmm.dll")
	_ = os.WriteFile(proxy, []byte("another-mod"), 0644)
	if err := di.patch(); err == nil {
		t.Fatal("unowned proxy overwritten")
	}
	data, _ := os.ReadFile(proxy)
	if string(data) != "another-mod" {
		t.Fatal("unowned proxy changed")
	}
}
func TestPhoenixRefusesTamperedBundle(t *testing.T) {
	di, bundle := phoenixFixture(t)
	_ = os.WriteFile(filepath.Join(bundle, "phoenix_mod_host.dll"), []byte("changed"), 0644)
	if err := di.patch(); err == nil {
		t.Fatal("tampered bundle accepted")
	}
}
func TestPhoenixRepairRefusesLockedBootstrap(t *testing.T) {
	di, bundle := phoenixFixture(t)
	if err := di.patch(); err != nil {
		t.Fatal(err)
	}
	dir, _ := phoenixBootstrapDir()
	previousLoader, _ := os.ReadFile(filepath.Join(dir, "phoenix_mod_loader.exe"))
	build, _ := readPhoenixBuild(filepath.Join(bundle, "build.json"))
	_ = os.WriteFile(filepath.Join(bundle, "phoenix_mod_loader.exe"), []byte("new-bootstrap-must-not-replace-old-on-failure"), 0644)
	build.Files["phoenix_mod_loader.exe"], _ = phoenixHash(filepath.Join(bundle, "phoenix_mod_loader.exe"))
	metadata, _ := json.Marshal(build)
	_ = os.WriteFile(filepath.Join(bundle, "build.json"), metadata, 0644)
	proxy := filepath.Join(dir, "phoenix_mod_host.dll")
	name, _ := windows.UTF16PtrFromString(proxy)
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)
	if err := di.patch(); err == nil {
		t.Fatal("repair unexpectedly replaced locked proxy")
	}
	if _, err := os.ReadFile(filepath.Join(dir, "launch.json")); err != nil {
		t.Fatal("previous install was not restored:", err)
	}
	currentLoader, _ := os.ReadFile(filepath.Join(dir, "phoenix_mod_loader.exe"))
	if string(currentLoader) != string(previousLoader) {
		t.Fatal("failed repair left a mixed old/new native bundle")
	}
}
func TestPhoenixVersionOrdering(t *testing.T) {
	if !phoenixVersionLess("phoenix-2.0.99", "phoenix-2.0.100") {
		t.Fatal("numeric version ordering failed")
	}
}

func TestPhoenixDiscoveryPrefersTheActiveClientOverCachedVersions(t *testing.T) {
	di, _ := phoenixFixture(t)
	root := filepath.Dir(di.path)
	newer := filepath.Join(root, "phoenix-2.0.999999")
	_ = os.MkdirAll(newer, 0755)
	_ = os.WriteFile(filepath.Join(newer, "Discord.exe"), []byte("cached-client"), 0644)
	_ = os.WriteFile(filepath.Join(newer, "discord-packaging.json"), []byte(`{"platform":"win","runtime_executable":"Discord.exe"}`), 0644)
	_ = os.MkdirAll(filepath.Join(root, "install-state"), 0755)
	_ = os.WriteFile(filepath.Join(root, "install-state/phoenix.toml"), []byte("next = \"2.0.101321\"\n"), 0644)
	actual := ParsePhoenix(root)
	if actual == nil || actual.path != di.path {
		t.Fatal("cached version was selected instead of the active client")
	}
}

func TestPhoenixDiscoveryEligibility(t *testing.T) {
	cases := []struct {
		name        string
		roots       []string
		native      bool
		wantPhoenix bool
	}{
		{"empty", nil, false, false},
		{"ptb only", []string{"DiscordPTB"}, true, true},
		{"canary only", []string{"DiscordCanary"}, true, true},
		{"testing channels", []string{"DiscordPTB", "DiscordCanary", "DiscordDevelopment"}, true, true},
		{"stable classic", []string{"Discord"}, false, false},
		{"stable native", []string{"Discord"}, true, true},
		{"mixed channels", []string{"Discord", "DiscordPTB", "DiscordCanary"}, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			local := t.TempDir()
			t.Setenv("LOCALAPPDATA", local)
			t.Setenv("APPDATA", filepath.Join(local, "profile"))
			write := func(file, data string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(data), 0644); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range tc.roots {
				root := filepath.Join(local, name)
				write(filepath.Join(root, phoenixExecutable(GetBranch(root))), "fixture-launcher")
				write(filepath.Join(root, "app-1.0.1", "resources", "app.asar"), "fixture-classic")
				if tc.native {
					native := filepath.Join(root, "phoenix-2.0.101321")
					write(filepath.Join(native, phoenixExecutable(GetBranch(root))), "fixture-native")
					write(filepath.Join(native, "discord-packaging.json"), `{ "platform":"win", "runtime_executable":"`+phoenixExecutable(GetBranch(root))+`", "channel":"`+GetBranch(root)+`"}`)
					if name == "DiscordDevelopment" && (ParsePhoenix(root) != nil || ParsePhoenix(native) != nil) {
						t.Fatal("unsupported channel accepted as a custom Phoenix target", name)
					}
				}
			}
			found := false
			for _, item := range FindDiscords() {
				di := item.(*DiscordInstall)
				if isPhoenixBranch(di.branch) {
					found = true
					if GetBranch(filepath.Dir(di.path)) != phoenixChannel(di.branch) {
						t.Fatal("Phoenix discovery left the Stable root", di.path)
					}
				}
				eligible := phoenixSetupRootForInstall(di) != ""
				if eligible != (di.branch == "stable" || di.branch == "ptb" || di.branch == "canary" || isPhoenixBranch(di.branch)) {
					t.Fatal("setup eligibility did not match the supported channel", di.branch)
				}
			}
			if found != tc.wantPhoenix {
				t.Fatalf("Phoenix target present: %v; want %v", found, tc.wantPhoenix)
			}
			if phoenixSetupRootForInstall(nil) != "" {
				t.Fatal("setup allowed without an installed target")
			}
		})
	}
}
