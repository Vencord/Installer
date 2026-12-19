/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	path "path/filepath"
	"strconv"
	"vencordinstaller/log"
)

const openAsarDownloadLink = "https://github.com/GooseMod/OpenAsar/releases/download/nightly/app.asar"

func findAsarFile(dir string) (*os.File, error) {
	for _, file := range []string{"_app.asar", "app.asar"} {
		f, err := os.Open(path.Join(dir, file))
		if err != nil {
			continue
		}
		stats, err := f.Stat()
		if err == nil && !stats.IsDir() {
			return f, nil
		}
		_ = f.Close()
	}
	return nil, errors.New("Install at " + dir + " has no asar file")
}

func (di *DiscordInstall) IsOpenAsar() (retBool bool) {
	if di.isOpenAsar != nil {
		return *di.isOpenAsar
	}

	defer func() {
		log.Debug("Checking if", di.Path, "is using OpenAsar:", retBool)
		di.isOpenAsar = &retBool
	}()

	asarFile, err := findAsarFile(di.resourcesPath)
	if err != nil {
		log.Error(err.Error())
		return false
	}

	b, err := io.ReadAll(asarFile)
	_ = asarFile.Close()
	if err != nil {
		log.Error(err.Error())
		return false
	}

	if bytes.Contains(b, []byte("OpenAsar")) {
		return true
	}

	return false
}

func (di *DiscordInstall) InstallOpenAsar() error {
	preparePatch(di)
	return di.withQuarantinePreserved(di.replaceWithOpenAsar)
}

func (di *DiscordInstall) replaceWithOpenAsar() error {
	asarFile, err := findAsarFile(di.resourcesPath)
	if err != nil {
		return err
	}
	_ = asarFile.Close()

	if err = os.Rename(asarFile.Name(), path.Join(di.resourcesPath, "app.asar.backup")); err != nil {
		return err
	}

	res, err := http.Get(openAsarDownloadLink)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return errors.New("Failed to fetch OpenAsar - " + strconv.Itoa(res.StatusCode) + ": " + res.Status)
	}

	outFile, err := os.Create(asarFile.Name())
	if err != nil {
		return err
	}

	if _, err = io.Copy(outFile, res.Body); err != nil {
		_ = outFile.Close()
		return err
	}
	if err := outFile.Close(); err != nil {
		return err
	}

	di.isOpenAsar = new(true)
	return nil
}

func (di *DiscordInstall) UninstallOpenAsar() error {
	preparePatch(di)

	dir := di.resourcesPath
	// .original is our old name
	// OpenAsar's updater uses .backup, so we now also use that - .original is deprecated
	for _, file := range []string{path.Join(dir, "app.asar.backup"), path.Join(dir, "app.asar.original")} {
		if !existsFile(file) {
			continue
		}

		asarFile, err := findAsarFile(dir)
		if err != nil {
			return err
		}
		_ = asarFile.Close()

		if err = os.Rename(file, asarFile.Name()); err != nil {
			return err
		}

		di.isOpenAsar = new(false)
		return nil
	}

	return errors.New("No app.asar.backup. Reinstall Discord")
}
