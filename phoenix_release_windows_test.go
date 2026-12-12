package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func phoenixReleaseFixture(t *testing.T, bundle string) (*atomic.Int32, func()) {
	t.Helper()
	var downloads atomic.Int32
	server := httptest.NewUnstartedServer(nil)
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/release":
			_ = json.NewEncoder(w).Encode(map[string]any{"assets": []map[string]string{
				{"name": "phoenix-build.json", "browser_download_url": server.URL + "/manifest"},
				{"name": phoenixArchiveName, "browser_download_url": server.URL + "/bundle"},
			}})
		case "/manifest":
			http.ServeFile(w, r, filepath.Join(bundle, "build.json"))
		case "/bundle":
			downloads.Add(1)
			var contents bytes.Buffer
			archive := zip.NewWriter(&contents)
			entries, _ := os.ReadDir(bundle)
			for _, entry := range entries {
				writer, _ := archive.Create(entry.Name())
				data, _ := os.ReadFile(filepath.Join(bundle, entry.Name()))
				_, _ = writer.Write(data)
			}
			_ = archive.Close()
			_, _ = w.Write(contents.Bytes())
		default:
			http.NotFound(w, r)
		}
	})
	server.Start()
	oldURL, oldDev := PhoenixReleaseUrl, IsDevInstall
	PhoenixReleaseUrl, IsDevInstall = server.URL+"/release", false
	t.Cleanup(func() { PhoenixReleaseUrl, IsDevInstall = oldURL, oldDev; server.Close() })
	return &downloads, func() { server.Close() }
}

func TestPhoenixReleaseInstallsAndRepairsTheDownloadedBundle(t *testing.T) {
	di, bundle := phoenixFixture(t)
	downloads, _ := phoenixReleaseFixture(t, bundle)
	if err := di.patch(); err != nil {
		t.Fatal(err)
	}
	status, err := checkPhoenixUpdateStatus(di)
	if err != nil || status.UpdateAvailable || !status.Supported {
		t.Fatalf("installed status: %+v %v", status, err)
	}
	if downloads.Load() != 1 {
		t.Fatal("checking for updates downloaded the entire bundle")
	}
	build, _ := readPhoenixBuild(filepath.Join(bundle, "build.json"))
	build.Revision = "fixture-2"
	_ = os.WriteFile(filepath.Join(bundle, "phoenix_mod_host.dll"), []byte("second-native-host"), 0644)
	build.Files["phoenix_mod_host.dll"], _ = phoenixHash(filepath.Join(bundle, "phoenix_mod_host.dll"))
	data, _ := json.Marshal(build)
	_ = os.WriteFile(filepath.Join(bundle, "build.json"), data, 0644)
	status, err = checkPhoenixUpdateStatus(di)
	if err != nil || !status.UpdateAvailable {
		t.Fatalf("update not offered: %+v %v", status, err)
	}
	if err := di.patch(); err != nil {
		t.Fatal(err)
	}
	if phoenixInstalledRevision() != "fixture-2" {
		t.Fatal("repair did not install the new revision")
	}
	if err := di.unpatch(); err != nil {
		t.Fatal("uninstall:", err)
	}
}

func TestPhoenixFailedDownloadPreservesTheInstalledBundle(t *testing.T) {
	di, bundle := phoenixFixture(t)
	if err := di.patch(); err != nil {
		t.Fatal(err)
	}
	dir, _ := phoenixBootstrapDir()
	before, _ := os.ReadFile(filepath.Join(dir, "phoenix_mod_host.dll"))
	_, _ = phoenixReleaseFixture(t, bundle)
	_ = os.WriteFile(filepath.Join(bundle, "phoenix_mod_host.dll"), []byte("tampered-download"), 0644)
	if err := di.patch(); err == nil {
		t.Fatal("tampered update accepted")
	}
	after, _ := os.ReadFile(filepath.Join(dir, "phoenix_mod_host.dll"))
	if !bytes.Equal(before, after) || phoenixInstalledRevision() != "fixture-1" {
		t.Fatal("a failed update changed the installed bundle")
	}
}

func TestPhoenixOfflineCheckDoesNotBreakUninstall(t *testing.T) {
	di, bundle := phoenixFixture(t)
	if err := di.patch(); err != nil {
		t.Fatal(err)
	}
	_, closeServer := phoenixReleaseFixture(t, bundle)
	closeServer()
	if _, err := checkPhoenixUpdateStatus(di); err == nil {
		t.Fatal("offline check unexpectedly succeeded")
	}
	if err := di.unpatch(); err != nil {
		t.Fatal("offline uninstall:", err)
	}
}

func TestPhoenixUnsupportedClientIsNotDownloadedOrChanged(t *testing.T) {
	di, bundle := phoenixFixture(t)
	downloads, _ := phoenixReleaseFixture(t, bundle)
	_ = os.WriteFile(filepath.Join(di.path, "Discord.exe"), []byte("changed-client"), 0644)
	if err := di.patch(); err == nil {
		t.Fatal("unsupported client accepted")
	}
	if downloads.Load() != 0 {
		t.Fatal("incompatible bundle was downloaded")
	}
	dir, _ := phoenixBootstrapDir()
	if ExistsFile(filepath.Join(dir, "launch.json")) {
		t.Fatal("unsupported client was patched")
	}
}

func TestPhoenixManifestRejectsPathEntriesAndInvalidVersions(t *testing.T) {
	_, bundle := phoenixFixture(t)
	build, _ := readPhoenixBuild(filepath.Join(bundle, "build.json"))
	build.Files["../outside.dll"] = build.ExeSHA256
	data, _ := json.Marshal(build)
	if _, err := parsePhoenixBuild(data); err == nil {
		t.Fatal("path traversal metadata accepted")
	}
	delete(build.Files, "../outside.dll")
	build.Version = "../../outside"
	data, _ = json.Marshal(build)
	if _, err := parsePhoenixBuild(data); err == nil {
		t.Fatal("path traversal version accepted")
	}
}
