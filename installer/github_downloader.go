/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	path "path/filepath"
	"slices"
	"strings"
	"sync"
	"vencordinstaller/log"
)

type githubRelease struct {
	Name    string         `json:"name"`
	TagName string         `json:"tag_name"`
	Assets  []releaseAsset `json:"assets"`
}

type releaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	Size        int64  `json:"size"`
}

var requiredBuilds = []string{"patcher.js", "preload.js", "renderer.js", "renderer.css"}

var releaseData githubRelease

var InstalledHash = "None"
var LatestHash = "Unknown"
var IsDevInstall bool

func getGithubRelease(url, fallbackUrl string) (*githubRelease, error) {
	log.Updates.Debug("Fetching", url)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Updates.Error("Failed to create request:", err)
		return nil, err
	}

	req.Header.Set("User-Agent", userAgent)

	res, err := httpClient.Do(req)
	if err != nil {
		log.Updates.Error("Failed to send request:", err)
		return nil, err
	}

	defer res.Body.Close()

	if res.StatusCode >= 300 {
		isRateLimitedOrBlocked := res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 429
		triedFallback := url == fallbackUrl

		// GitHub has a very strict 60 req/h rate limit and some (mostly indian) isps block github for some reason.
		// If that is the case, try our fallback at https://vencord.dev/releases/project
		if isRateLimitedOrBlocked && !triedFallback {
			log.Updates.Warn("Failed to fetch", url, res.Status, "Trying fallback", fallbackUrl)
			return getGithubRelease(fallbackUrl, fallbackUrl)
		}

		err = errors.New(res.Status)
		log.Updates.Error(url, "returned", err)
		return nil, err
	}

	var data githubRelease

	if err = json.NewDecoder(res.Body).Decode(&data); err != nil {
		log.Updates.Error("Failed to decode GitHub response:", err)
		return nil, err
	}

	return &data, nil
}

func FetchGithubRelease() <-chan error {
	done := make(chan error, 1)
	go func() {
		data, err := getGithubRelease(releaseUrl, releaseUrlFallback)
		if err != nil {
			done <- err
			return
		}

		releaseData = *data

		i := strings.LastIndex(data.Name, " ") + 1
		LatestHash = data.Name[i:]
		log.Updates.Debug("Latest Vencord build:", LatestHash, "Installed:", InstalledHash)
		done <- nil
	}()
	return done
}

func InitGithubDownloader() <-chan error {
	IsDevInstall = os.Getenv("VENCORD_DEV_INSTALL") == "1"
	log.Updates.Debug("Dev install:", IsDevInstall)
	if IsDevInstall {
		done := make(chan error, 1)
		done <- nil
		return done
	}

	readInstalledHash()
	return FetchGithubRelease()
}

func readInstalledHash() {
	f, err := os.Open(patcher)
	if err != nil {
		return
	}
	//goland:noinspection GoUnhandledErrorResult
	defer f.Close()

	log.Updates.Debug("Checking the installed Vencord build...")
	scanner := bufio.NewScanner(f)
	if scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "// Vencord ") {
			InstalledHash = line[11:]
			log.Updates.Debug("Installed hash:", InstalledHash)
		} else {
			log.Updates.Debug("No build hash found")
		}
	}
}

func BuildsComplete() bool {
	for _, name := range requiredBuilds {
		info, err := os.Stat(path.Join(filesDir, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	return true
}

func (d *Download) installLatestBuilds() error {
	var assets []releaseAsset
	for _, asset := range releaseData.Assets {
		name := strings.TrimSuffix(asset.Name, ".map")
		if slices.Contains(requiredBuilds, name) {
			assets = append(assets, asset)
		}
	}
	for _, name := range requiredBuilds {
		if !slices.ContainsFunc(assets, func(a releaseAsset) bool { return a.Name == name }) {
			return fmt.Errorf("release is missing %s", name)
		}
	}

	stage, err := os.MkdirTemp(filesDir, ".download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	var wg sync.WaitGroup
	var once sync.Once
	var failure error
	for _, asset := range assets {
		wg.Go(func() {
			log.Updates.Info("Downloading", asset.Name)
			err := d.downloadAsset(stage, asset)
			if err != nil {
				once.Do(func() {
					failure = fmt.Errorf("%s: %w", asset.Name, err)
					d.Cancel()
				})
			}
		})
	}
	wg.Wait()
	if failure != nil {
		return failure
	}
	if err := d.beginApply(); err != nil {
		return err
	}

	log.Updates.Info("Installing Vencord files")
	// Keep Node from inheriting "type": "module" from a parent directory.
	if err := os.WriteFile(path.Join(filesDir, "package.json"), []byte("{}"), 0644); err != nil {
		log.Updates.Warn("Failed to create package.json:", err)
	}
	for _, asset := range assets {
		src := path.Join(stage, asset.Name)
		if err := os.Rename(src, path.Join(filesDir, asset.Name)); err != nil {
			return err
		}
	}
	_ = fixOwnership(filesDir)
	InstalledHash = LatestHash
	return nil
}

func (d *Download) downloadAsset(stage string, asset releaseAsset) error {
	file, err := os.Create(path.Join(stage, asset.Name))
	if err != nil {
		return err
	}
	if err := d.fetch(asset.DownloadURL, file, asset.Size); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
