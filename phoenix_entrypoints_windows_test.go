package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhoenixShortcutMigrationAndRestore(t *testing.T) {
	di, _ := phoenixFixture(t)
	folder := filepath.Join(os.Getenv("APPDATA"), "Microsoft/Windows/Start Menu/Programs")
	if err := os.MkdirAll(folder, 0755); err != nil {
		t.Fatal(err)
	}
	script := `$s=New-Object -ComObject WScript.Shell;$a=$s.CreateShortcut($env:TEST_NORMAL);$a.TargetPath=$env:TEST_ROOT+'\Discord.exe';$a.Arguments='--processStart Discord.exe';$a.Save();$b=$s.CreateShortcut($env:TEST_CANARY);$b.TargetPath=$env:TEST_ROOT+'Canary\DiscordCanary.exe';$b.Save()`
	normal := filepath.Join(folder, "Discord.lnk")
	canary := filepath.Join(folder, "Discord Canary.lnk")
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	command.Env = append(os.Environ(), "TEST_NORMAL="+normal, "TEST_CANARY="+canary, "TEST_ROOT="+filepath.Dir(di.path))
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create shortcuts: %v %s", err, out)
	}
	read := func() map[string]string {
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `$s=New-Object -ComObject WScript.Shell;@{Normal=$s.CreateShortcut($env:TEST_NORMAL).TargetPath;Canary=$s.CreateShortcut($env:TEST_CANARY).TargetPath;Icon=$s.CreateShortcut($env:TEST_NORMAL).IconLocation}|ConvertTo-Json`)
		cmd.Env = command.Env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("read shortcuts: %v %s", err, out)
		}
		var result map[string]string
		if err := json.Unmarshal(out, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := read()
	if err := di.patch(); err != nil {
		t.Fatal(err)
	}
	current := read()
	dir, _ := phoenixBootstrapDir()
	actualInfo, actualErr := os.Stat(current["Normal"])
	expectedInfo, expectedErr := os.Stat(filepath.Join(dir, "phoenix_mod_loader.exe"))
	if actualErr != nil || expectedErr != nil || !os.SameFile(actualInfo, expectedInfo) {
		t.Fatal("normal shortcut was not redirected", current)
	}
	if current["Canary"] != before["Canary"] {
		t.Fatal("Canary shortcut was modified")
	}
	// Repair an existing managed shortcut, retaining the original target for uninstall.
	brokenIcon := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `$s=New-Object -ComObject WScript.Shell;$a=$s.CreateShortcut($env:TEST_NORMAL);$a.IconLocation=$env:TEST_ROOT+'\missing.ico,0';$a.Save()`)
	brokenIcon.Env = command.Env
	if out, err := brokenIcon.CombinedOutput(); err != nil {
		t.Fatalf("fixture icon: %v %s", err, out)
	}
	if err := di.patch(); err != nil {
		t.Fatal("repair existing managed shortcut:", err)
	}
	wantIcon := filepath.Join(filepath.Dir(di.path), "app.ico")
	if err := os.WriteFile(wantIcon, []byte("fixture-icon"), 0644); err != nil {
		t.Fatal(err)
	}
	gotIcon := read()["Icon"]
	gotFile, gotErr := os.Stat(strings.TrimSuffix(gotIcon, ",0"))
	wantFile, wantErr := os.Stat(wantIcon)
	if gotErr != nil || wantErr != nil || !os.SameFile(gotFile, wantFile) || !strings.HasSuffix(gotIcon, ",0") {
		t.Fatalf("managed icon repair: got %q, want %q, errors %v %v", gotIcon, wantIcon, gotErr, wantErr)
	}
	if err := di.unpatch(); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after["Normal"] != before["Normal"] || after["Canary"] != before["Canary"] {
		t.Fatal("shortcuts were not restored")
	}
}
