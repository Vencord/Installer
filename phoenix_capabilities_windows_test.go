package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPhoenixCompatibilityCacheIsBoundToBothFileHashes(t *testing.T) {
	di, bundle := phoenixFixture(t)
	scanner := filepath.Join(bundle, "phoenix_compatibility.exe")
	if err := os.WriteFile(scanner, []byte("not an executable; cache must avoid execution"), 0644); err != nil {
		t.Fatal(err)
	}
	sum, _ := phoenixHash(scanner)
	build := &phoenixBuild{Files: map[string]string{"phoenix_compatibility.exe": sum}}
	client := filepath.Join(di.path, "Discord.exe")
	clientHash, _ := phoenixHash(client)
	dir, _ := phoenixBootstrapDir(di.branch)
	cache := filepath.Join(filepath.Dir(dir), "compatibility", clientHash+"-"+sum+".json")
	data, _ := json.Marshal(map[string]any{"schemaVersion": 1, "checked": 59, "supported": true, "criticalFailures": []string{}})
	if err := writePhoenixSetupFile(cache, data); err != nil {
		t.Fatal(err)
	}
	if report, err := validatePhoenixCapabilities(di, bundle, build); err != nil || report.Checked != 59 {
		t.Fatalf("cached scan: %v %v", report, err)
	}
	if err := os.WriteFile(client, []byte("different client"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := validatePhoenixCapabilities(di, bundle, build); err == nil {
		t.Fatal("changed client reused old scan")
	}
	if err := os.WriteFile(client, []byte("official-test-executable"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scanner, []byte("different checker"), 0644); err != nil {
		t.Fatal(err)
	}
	build.Files["phoenix_compatibility.exe"], _ = phoenixHash(scanner)
	if _, err := validatePhoenixCapabilities(di, bundle, build); err == nil {
		t.Fatal("changed checker reused old scan")
	}
}
