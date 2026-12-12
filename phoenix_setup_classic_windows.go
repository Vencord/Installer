// SPDX-License-Identifier: GPL-3.0
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

type phoenixSetupCapability struct {
	SchemaVersion   int               `json:"schemaVersion"`
	ProtocolVersion int               `json:"protocolVersion"`
	Revision        string            `json:"revision"`
	Files           map[string]string `json:"files"`
}

func phoenixSetupProcessAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
}

func preparePhoenixClassic(ctx context.Context, di *DiscordInstall, committing func()) error {
	var capability phoenixSetupCapability
	if IsDevInstall {
		data, err := os.ReadFile(filepath.Join(FilesDir, "phoenix-setup.json"))
		if err != nil {
			return errors.New("build this checkout's classic Vencord first; automatic Phoenix setup metadata is missing")
		}
		if err := json.Unmarshal(data, &capability); err != nil {
			return err
		}
	} else {
		data, err := phoenixDownloadContext(ctx, ReleaseUrl, 1<<20)
		if err != nil {
			return err
		}
		var release GithubRelease
		if err := json.Unmarshal(data, &release); err != nil {
			return err
		}
		capabilityURL := ""
		for _, asset := range release.Assets {
			if asset.Name == "phoenix-setup.json" {
				capabilityURL = asset.DownloadURL
			}
		}
		if capabilityURL == "" {
			return errors.New("the configured Vencord release does not include automatic Phoenix setup yet")
		}
		data, err = phoenixDownloadContext(ctx, capabilityURL, 4096)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &capability); err != nil {
			return err
		}
		if err := validatePhoenixSetupCapability(capability); err != nil {
			return err
		}
		staged := map[string][]byte{}
		for _, asset := range release.Assets {
			name := asset.Name
			if !strings.HasPrefix(name, "patcher.js") && !strings.HasPrefix(name, "preload.js") && !strings.HasPrefix(name, "renderer.js") && !strings.HasPrefix(name, "renderer.css") {
				continue
			}
			if filepath.Base(name) != name || strings.ContainsAny(name, `/\:`) {
				return errors.New("invalid classic Vencord asset name")
			}
			data, err := phoenixDownloadContext(ctx, asset.DownloadURL, 64<<20)
			if err != nil {
				return fmt.Errorf("download %s: %w", name, err)
			}
			staged[name] = data
		}
		for _, name := range []string{"patcher.js", "preload.js", "renderer.js", "renderer.css"} {
			if len(staged[name]) == 0 {
				return fmt.Errorf("the classic release is missing %s", name)
			}
		}
		if !phoenixSetupPatcherMatches(staged["patcher.js"], capability.Revision) {
			return errors.New("classic release metadata and patcher revisions differ; wait for publication to finish and retry")
		}
		if err := verifyPhoenixSetupClassicFiles(capability, func(name string) ([]byte, error) { return staged[name], nil }); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		committing()
		PreparePatch(di)
		for name, data := range staged {
			if err := writePhoenixSetupFile(filepath.Join(FilesDir, name), data); err != nil {
				return err
			}
		}
		if err := writePhoenixSetupFile(filepath.Join(FilesDir, "package.json"), []byte("{}")); err != nil {
			return err
		}
	}
	if err := validatePhoenixSetupCapability(capability); err != nil {
		return err
	}
	if err := verifyPhoenixSetupClassicFiles(capability, func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(FilesDir, name)) }); err != nil {
		return err
	}
	patcher, err := os.ReadFile(Patcher)
	if err != nil || !phoenixSetupPatcherMatches(patcher, capability.Revision) {
		return errors.New("rebuild classic Vencord; its setup metadata and patcher must match")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	committing()
	PreparePatch(di)
	if di.isPatched {
		if err := di.unpatch(); err != nil {
			return err
		}
	}
	if err := patchAppAsar(di.resourcesPath); err != nil {
		return err
	}
	di.isPatched = true
	return nil
}

func validatePhoenixSetupCapability(capability phoenixSetupCapability) error {
	if capability.SchemaVersion != 1 || capability.ProtocolVersion != 1 || capability.Revision == "" {
		return errors.New("the configured classic Vencord build does not support this Phoenix setup protocol")
	}
	for _, name := range []string{"patcher.js", "preload.js", "renderer.js", "renderer.css"} {
		sum, err := hex.DecodeString(capability.Files[name])
		if err != nil || len(sum) != 32 {
			return fmt.Errorf("automatic setup is missing its classic checksum: %s", name)
		}
	}
	return nil
}

func verifyPhoenixSetupClassicFiles(capability phoenixSetupCapability, read func(string) ([]byte, error)) error {
	for _, name := range []string{"patcher.js", "preload.js", "renderer.js", "renderer.css"} {
		data, err := read(name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != capability.Files[name] {
			return fmt.Errorf("classic Vencord release files changed during publication (%s); retry after publication finishes", name)
		}
	}
	return nil
}

func phoenixSetupPatcherMatches(data []byte, revision string) bool {
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(line) == "// Vencord "+revision
}
