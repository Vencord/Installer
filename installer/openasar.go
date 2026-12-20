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
	"os"
	path "path/filepath"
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
		log.Scan.Debug("Checking if", di.Path, "is using OpenAsar:", retBool)
		di.isOpenAsar = &retBool
	}()

	asarFile, err := findAsarFile(di.resourcesPath)
	if err != nil {
		log.Scan.Error(err.Error())
		return false
	}

	b, err := io.ReadAll(asarFile)
	_ = asarFile.Close()
	if err != nil {
		log.Scan.Error(err.Error())
		return false
	}

	if bytes.Contains(b, []byte("OpenAsar")) {
		return true
	}

	return false
}

func (di *DiscordInstall) InstallOpenAsar(download *Download) error {
	tmp, err := os.CreateTemp(di.resourcesPath, ".openasar-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	log.Updates.Info("Downloading OpenAsar")
	if err := download.fetch(openAsarDownloadLink, tmp, 0); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0644); err != nil {
		return err
	}
	if err := download.beginApply(); err != nil {
		return err
	}
	preparePatch(di)
	return di.withQuarantinePreserved(func() error {
		return di.replaceWithOpenAsar(tmp.Name())
	})
}

func (di *DiscordInstall) replaceWithOpenAsar(source string) error {
	asarFile, err := findAsarFile(di.resourcesPath)
	if err != nil {
		return err
	}
	_ = asarFile.Close()

	backup := path.Join(di.resourcesPath, "app.asar.backup")
	if err := os.Rename(asarFile.Name(), backup); err != nil {
		return err
	}
	if err := os.Rename(source, asarFile.Name()); err != nil {
		return errors.Join(err, os.Rename(backup, asarFile.Name()))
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
