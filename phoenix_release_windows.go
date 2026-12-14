// SPDX-License-Identifier: GPL-3.0
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const phoenixArchiveName = "phoenix-win-x64.zip"

var phoenixHTTP = &http.Client{Timeout: 45 * time.Second}

type phoenixUpdateStatus struct {
	InstalledVersion string `json:"installedVersion"`
	LatestVersion    string `json:"latestVersion"`
	UpdateAvailable  bool   `json:"updateAvailable"`
	Supported        bool   `json:"supported"`
	Message          string `json:"message"`
}

func phoenixDownload(url string, limit int64) ([]byte, error) {
	return phoenixDownloadContext(context.Background(), url, limit)
}

func phoenixDownloadContext(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	res, err := phoenixHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Phoenix download returned %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("Phoenix download exceeds the size limit")
	}
	return data, nil
}

func latestPhoenixBuild() (*phoenixBuild, string, error) {
	data, err := phoenixDownload(PhoenixReleaseUrl, 1<<20)
	if err != nil {
		return nil, "", err
	}
	var release GithubRelease
	if err := json.Unmarshal(data, &release); err != nil {
		return nil, "", err
	}
	var manifestURL, archiveURL string
	for _, asset := range release.Assets {
		switch asset.Name {
		case "phoenix-build.json":
			manifestURL = asset.DownloadURL
		case phoenixArchiveName:
			archiveURL = asset.DownloadURL
		}
	}
	if manifestURL == "" || archiveURL == "" {
		return nil, "", fmt.Errorf("the Phoenix release is missing its native bundle")
	}
	data, err = phoenixDownload(manifestURL, 1<<20)
	if err != nil {
		return nil, "", err
	}
	build, err := parsePhoenixBuild(data)
	if err != nil {
		return nil, "", err
	}
	if build.Revision == "" || build.Files["VencordInstallerCli.exe"] == "" {
		return nil, "", fmt.Errorf("the Phoenix release is missing its revision or update helper")
	}
	return build, archiveURL, nil
}

func phoenixCompatible(di *DiscordInstall, build *phoenixBuild) error {
	if len(build.Targets) > 0 {
		if build.Files["phoenix_compatibility.exe"] == "" {
			return fmt.Errorf("client requires the structural compatibility checker")
		}
		build.Version = strings.TrimPrefix(filepath.Base(di.path), "phoenix-")
		if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(build.Version) {
			return fmt.Errorf("invalid native client directory")
		}
		var err error
		build.ExeSHA256, err = phoenixHash(filepath.Join(di.path, phoenixExecutable(di.branch)))
		if err != nil {
			return err
		}
	}
	if filepath.Base(di.path) != "phoenix-"+build.Version {
		return fmt.Errorf("this published release uses an older exact-client guard (sample %s). Update the paired installer/release for structural compatibility checks; this is not a compatibility verdict on the installed client", build.Version)
	}
	sum, err := phoenixHash(filepath.Join(di.path, phoenixExecutable(di.branch)))
	if err != nil {
		return err
	}
	if sum != build.ExeSHA256 {
		return fmt.Errorf("this published release lacks structural validation for the installed executable; update the paired release before loading it")
	}
	return nil
}

func phoenixInstalledRevision(branch ...string) string {
	dir, err := phoenixBootstrapDir(branch...)
	if err != nil {
		return "Not installed"
	}
	build, err := readPhoenixBuild(filepath.Join(dir, "build.json"))
	if err != nil {
		return "Unknown"
	}
	return build.Revision
}

func checkPhoenixUpdateStatus(di *DiscordInstall) (*phoenixUpdateStatus, error) {
	status := &phoenixUpdateStatus{InstalledVersion: phoenixInstalledRevision(di.branch)}
	build, _, err := latestPhoenixBuild()
	if err != nil {
		return nil, err
	}
	status.LatestVersion = build.Revision
	status.UpdateAvailable = status.InstalledVersion != build.Revision
	if err := phoenixCompatible(di, build); err != nil {
		status.Message = err.Error()
		return status, nil
	}
	status.Supported = true
	if len(build.Targets) > 0 {
		// Update availability is independent of compatibility; only a real local scan certifies loading.
		dir, dirErr := phoenixBootstrapDir(di.branch)
		if dirErr != nil {
			return nil, dirErr
		}
		installed, readErr := readPhoenixBuild(filepath.Join(dir, "build.json"))
		if readErr != nil {
			status.Supported = false
			status.Message = "An installation-time compatibility check is required."
			return status, nil
		}
		report, scanErr := validatePhoenixCapabilities(di, dir, installed)
		if scanErr != nil || report == nil {
			status.Supported = false
			status.Message = "Native compatibility could not be validated; check for a compatibility update."
			if scanErr != nil {
				status.Message = scanErr.Error()
			}
			if status.UpdateAvailable {
				status.Message = "A newer Vencord release is available. It will be validated before installation. Current installation: " + status.Message
			}
			return status, nil
		}
		status.Message = fmt.Sprintf("%d compatibility checks completed; %d checks failed.", report.Checked, report.Failed)
		if report.Failed > 0 {
			for _, failure := range report.Failures {
				status.Message += " " + failure.Feature + ": " + failure.Check + "."
			}
		} else {
			status.Message = fmt.Sprintf("All %d compatibility checks passed.", report.Checked)
		}
	}
	compatibility := status.Message
	status.Message = "Vencord for Phoenix is up to date."
	if status.UpdateAvailable {
		status.Message = "A Vencord for Phoenix update is available."
	}
	if compatibility != "" {
		status.Message += " " + compatibility
	}
	return status, nil
}

func preparePhoenixBundle(di *DiscordInstall) (string, func(), error) {
	noop := func() {}
	if IsDevInstall {
		return filepath.Join(FilesDir, "phoenix"), noop, nil
	}
	build, archiveURL, err := latestPhoenixBuild()
	if err != nil {
		return "", noop, fmt.Errorf("could not check for Phoenix updates: %w", err)
	}
	if err := phoenixCompatible(di, build); err != nil {
		return "", noop, err
	}
	data, err := phoenixDownload(archiveURL, 128<<20)
	if err != nil {
		return "", noop, err
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", noop, err
	}
	stage, err := os.MkdirTemp(FilesDir, ".phoenix-download-")
	if err != nil {
		return "", noop, err
	}
	cleanup := func() { _ = os.RemoveAll(stage) }
	fail := func(err error) (string, func(), error) { cleanup(); return "", noop, err }
	seen := make(map[string]bool)
	for _, file := range archive.File {
		name := file.Name
		if filepath.Base(name) != name || strings.ContainsAny(name, `/\:`) || file.FileInfo().IsDir() || file.Mode()&os.ModeSymlink != 0 || seen[name] {
			return fail(fmt.Errorf("invalid Phoenix archive entry: %s", name))
		}
		if name != "build.json" && name != "SUNBIRD-LICENSE.txt" && build.Files[name] == "" {
			return fail(fmt.Errorf("unexpected Phoenix archive entry: %s", name))
		}
		if file.UncompressedSize64 > 64<<20 {
			return fail(fmt.Errorf("Phoenix archive entry is too large"))
		}
		reader, err := file.Open()
		if err != nil {
			return fail(err)
		}
		contents, readErr := io.ReadAll(io.LimitReader(reader, (64<<20)+1))
		_ = reader.Close()
		if readErr != nil {
			return fail(readErr)
		}
		if len(contents) > 64<<20 {
			return fail(fmt.Errorf("Phoenix archive entry is too large"))
		}
		if err := os.WriteFile(filepath.Join(stage, name), contents, 0644); err != nil {
			return fail(err)
		}
		seen[name] = true
	}
	for name, expected := range build.Files {
		actual, err := phoenixHash(filepath.Join(stage, name))
		if err != nil || actual != expected {
			return fail(fmt.Errorf("Phoenix bundle checksum mismatch: %s", name))
		}
	}
	if !seen["SUNBIRD-LICENSE.txt"] {
		return fail(fmt.Errorf("Phoenix license notice is missing"))
	}
	// Install the independently fetched manifest, not untrusted duplicate archive metadata.
	manifest, err := json.Marshal(build)
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "build.json"), manifest, 0644); err != nil {
		return fail(err)
	}
	return stage, cleanup, nil
}
