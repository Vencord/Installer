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
	"io"
	"net/http"
	"os"
	path "path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"vencordinstaller/log"
)

type githubRelease struct {
	Name    string `json:"name"`
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name        string `json:"name"`
		DownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

var releaseData githubRelease

var InstalledHash = "None"
var LatestHash = "Unknown"
var IsDevInstall bool

func getGithubRelease(url, fallbackUrl string) (*githubRelease, error) {
	log.Debug("Fetching", url)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Error("Failed to create Request", err)
		return nil, err
	}

	req.Header.Set("User-Agent", userAgent)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Error("Failed to send Request", err)
		return nil, err
	}

	defer res.Body.Close()

	if res.StatusCode >= 300 {
		isRateLimitedOrBlocked := res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 429
		triedFallback := url == fallbackUrl

		// GitHub has a very strict 60 req/h rate limit and some (mostly indian) isps block github for some reason.
		// If that is the case, try our fallback at https://vencord.dev/releases/project
		if isRateLimitedOrBlocked && !triedFallback {
			log.Error(fmt.Sprintf("Failed to fetch %s (status code %d). Trying fallback url %s", url, res.StatusCode, fallbackUrl))
			return getGithubRelease(fallbackUrl, fallbackUrl)
		}

		err = errors.New(res.Status)
		log.Error(url, "returned Non-OK status", err)
		return nil, err
	}

	var data githubRelease

	if err = json.NewDecoder(res.Body).Decode(&data); err != nil {
		log.Error("Failed to decode GitHub JSON Response", err)
		return nil, err
	}

	return &data, nil
}

func FetchGithubRelease() <-chan bool {
	done := make(chan bool, 1)
	go func() {
		data, err := getGithubRelease(releaseUrl, releaseUrlFallback)
		if err != nil {
			done <- false
			return
		}

		releaseData = *data

		i := strings.LastIndex(data.Name, " ") + 1
		LatestHash = data.Name[i:]
		log.Debug("Finished fetching GitHub Data")
		log.Debug("Latest hash is", LatestHash, "Local Install is", ternary(LatestHash == InstalledHash, "up to date!", "outdated!"))
		done <- true
	}()
	return done
}

func InitGithubDownloader() <-chan bool {
	IsDevInstall = os.Getenv("VENCORD_DEV_INSTALL") == "1"
	log.Debug("Is Dev Install: ", IsDevInstall)
	if IsDevInstall {
		done := make(chan bool, 1)
		done <- true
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

	log.Debug("Found existing Vencord Install. Checking for hash...")
	scanner := bufio.NewScanner(f)
	if scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "// Vencord ") {
			InstalledHash = line[11:]
			log.Debug("Existing hash is", InstalledHash)
		} else {
			log.Debug("Didn't find hash")
		}
	}
}

func InstallLatestBuilds() (retErr error) {
	// long error for testing
	// return errors.New("According to all known laws of aviation, there is no way a bee should be able to fly. Its wings are too small to get its fat little body off the ground. The bee, of course, flies anyway because bees don't care what humans think is impossible. Yellow, black. Yellow, black. Yellow, black. Yellow, black. Ooh, black and yellow! Let's shake it up a little. Barry! Breakfast is ready! Coming! Hang on a second. Hello? Barry? Adam? Can you believe this is happening? I can't. I'll pick you up. Looking sharp. Use the stairs, Your father paid good money for those. Sorry. I'm excited. Here's the graduate. We're very proud of you, son. A perfect report card, all B's. Very proud. Ma! I got a thing going here. You got lint on your fuzz. Ow! That's me! Wave to us! We'll be in row 118,000. Bye! Barry, I told you, stop flying in the house! Hey, Adam. Hey, Barry. Is that fuzz gel? A little. Special day, graduation. Never thought I'd make it. Three days grade school, three days high school. Those were awkward. Three days college. I'm glad I took a day and hitchhiked around The Hive. You did come back different. Hi, Barry. Artie, growing a mustache? Looks good. Hear about Frankie? Yeah. You going to the funeral? No, I'm not going. Everybody knows, sting someone, you die. Don't waste it on a squirrel. Such a hothead. I guess he could have just gotten out of the way. I love this incorporating an amusement park into our day. That's why we don't need vacations. Boy, quite a bit of pomp under the circumstances. Well, Adam, today we are men. We are! Bee-men. Amen! Hallelujah! Students, faculty, distinguished bees, please welcome Dean Buzzwell.")
	log.Debug("Installing latest builds...")

	// create an empty package.json file in our files dir.
	// without this, node will walk up the file tree and search for a package.json in the
	// parent folders. This might lead to issues if the user for example has ~/package.json
	// with type: "module" in it
	pkgJsonFile := path.Join(filesDir, "package.json")
	err := os.WriteFile(pkgJsonFile, []byte("{}"), 0644)
	if err != nil {
		log.Warn("Failed to create", pkgJsonFile, err)
	}

	var firstFailure sync.Once
	recordFailure := func(err error) {
		firstFailure.Do(func() { retErr = err })
	}

	var wg sync.WaitGroup
	var downloadedFiles atomic.Uint64

	for _, ass := range releaseData.Assets {
		if strings.HasPrefix(ass.Name, "patcher.js") ||
			strings.HasPrefix(ass.Name, "preload.js") ||
			strings.HasPrefix(ass.Name, "renderer.js") ||
			strings.HasPrefix(ass.Name, "renderer.css") {
			wg.Add(1)
			ass := ass // Need to do this to not have the variable be overwritten halfway through
			go func() {
				defer wg.Done()
				log.Debug("Downloading file", ass.Name)

				res, err := http.Get(ass.DownloadURL)
				if err == nil {
					defer res.Body.Close()
					if res.StatusCode >= 300 {
						err = errors.New(res.Status)
					}
				}
				if err != nil {
					log.Error("Failed to download", ass.Name+":", err)
					recordFailure(err)
					return
				}
				outFile := path.Join(filesDir, ass.Name)
				out, err := os.OpenFile(outFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
				if err != nil {
					log.Error("Failed to create", outFile+":", err)
					recordFailure(err)
					return
				}
				defer out.Close()
				read, err := io.Copy(out, res.Body)
				if err != nil {
					log.Error("Failed to download to", outFile+":", err)
					recordFailure(err)
					return
				}
				contentLength := res.Header.Get("Content-Length")
				expected := strconv.FormatInt(read, 10)
				if expected != contentLength {
					err = errors.New("Unexpected end of input. Content-Length was " + contentLength + ", but I only read " + expected)
					log.Error(err.Error())
					recordFailure(err)
					return
				}
				downloadedFiles.Add(1)
			}()
		}
	}

	wg.Wait()

	if retErr != nil {
		return retErr
	}
	if downloadedFiles.Load() < 4 {
		return errors.New("Couldn't find all required files")
	}

	log.Debug("Done!")
	_ = fixOwnership(filesDir)

	InstalledHash = LatestHash
	return
}
