package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhoenixClassicSetupVerifiesAllRuntimeAssetsBeforeChangingDiscord(t *testing.T) {
	for _, mode := range []string{"valid", "missing-protocol", "mismatched-renderer"} {
		t.Run(mode, func(t *testing.T) {
			fixture := newSetupFixture(t, false)
			classic := ParseDiscord(fixture.root, "stable")
			oldURL, oldDev := ReleaseUrl, IsDevInstall
			IsDevInstall = false
			t.Cleanup(func() { ReleaseUrl, IsDevInstall = oldURL, oldDev })
			files := map[string][]byte{"patcher.js": []byte("// Vencord setup-fixture\nfixture"), "preload.js": []byte("preload"), "renderer.js": []byte("renderer"), "renderer.css": []byte("styles")}
			capability := phoenixSetupCapability{SchemaVersion: 1, ProtocolVersion: 1, Revision: "setup-fixture", Files: map[string]string{}}
			for name, data := range files {
				sum := sha256.Sum256(data)
				capability.Files[name] = hex.EncodeToString(sum[:])
			}
			server := httptest.NewUnstartedServer(nil)
			server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/release":
					assets := []map[string]string{}
					for name := range files {
						assets = append(assets, map[string]string{"name": name, "browser_download_url": server.URL + "/" + name})
					}
					if mode != "missing-protocol" {
						assets = append(assets, map[string]string{"name": "phoenix-setup.json", "browser_download_url": server.URL + "/setup.json"})
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"assets": assets})
				case "/setup.json":
					_ = json.NewEncoder(w).Encode(capability)
				default:
					name := strings.TrimPrefix(r.URL.Path, "/")
					data := files[name]
					if mode == "mismatched-renderer" && name == "renderer.js" {
						data = []byte("other-release-renderer")
					}
					_, _ = w.Write(data)
				}
			})
			server.Start()
			t.Cleanup(server.Close)
			ReleaseUrl = server.URL + "/release"
			committed := false
			err := preparePhoenixClassic(context.Background(), classic, func() { committed = true })
			if mode == "valid" {
				if err != nil || !committed || !classic.isPatched {
					t.Fatalf("valid setup failed: %v", err)
				}
				if !ExistsFile(filepath.Join(classic.resourcesPath, "_app.asar")) {
					t.Fatal("normal classic patch path was not used")
				}
				for name, expected := range files {
					actual, _ := os.ReadFile(filepath.Join(FilesDir, name))
					if string(actual) != string(expected) {
						t.Fatal("classic asset differs", name)
					}
				}
			} else {
				if err == nil || committed {
					t.Fatalf("bad release changed Discord: %v", err)
				}
				if ExistsFile(Patcher) || ExistsFile(filepath.Join(classic.resourcesPath, "_app.asar")) {
					t.Fatal("failed preflight deployed files")
				}
			}
		})
	}
}
