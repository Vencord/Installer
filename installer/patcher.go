/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package installer

import (
	"errors"
	"os"
	"os/exec"
	path "path/filepath"
	"strings"
	"vencordinstaller/log"
)

var baseDir string
var filesDir string
var FilesDirErr error
var patcher string

func init() {
	if dir := os.Getenv("VENCORD_USER_DATA_DIR"); dir != "" {
		log.Files.Debug("Using VENCORD_USER_DATA_DIR")
		baseDir = dir
	} else if dir = os.Getenv("DISCORD_USER_DATA_DIR"); dir != "" {
		log.Files.Debug("Using DISCORD_USER_DATA_DIR/../VencordData")
		baseDir = path.Join(dir, "..", "VencordData")
	} else {
		log.Files.Debug("Using UserConfig")
		configDir, err := os.UserConfigDir()
		log.FatalIfErr(err)
		baseDir = path.Join(configDir, "Vencord")
	}
	filesDir = path.Join(baseDir, "dist")
	if !existsFile(filesDir) {
		FilesDirErr = os.MkdirAll(filesDir, 0755)
		if FilesDirErr != nil {
			log.Files.Error("Failed to create", filesDir, FilesDirErr)
		} else {
			FilesDirErr = fixOwnership(baseDir)
		}
	}
	patcher = path.Join(filesDir, "patcher.js")
}

//region Patch

func patchAppAsar(dir string) (err error) {
	appAsar := path.Join(dir, "app.asar")
	_appAsar := path.Join(dir, "_app.asar")

	var renamesDone [][]string
	defer func() {
		if err != nil && len(renamesDone) > 0 {
			log.Patch.Error("Failed to patch. Undoing partial patch")
			for _, rename := range renamesDone {
				if innerErr := os.Rename(rename[1], rename[0]); innerErr != nil {
					log.Patch.Error("Failed to undo partial patch. This install is probably bricked.", innerErr)
				} else {
					log.Patch.Info("Successfully undid all changes")
				}
			}
		}
	}()

	log.Patch.Debug("Renaming", appAsar, "to", _appAsar)
	if err := os.Rename(appAsar, _appAsar); err != nil {
		err = checkSharingViolation(err)
		log.Patch.Error(err.Error())
		return err
	}
	renamesDone = append(renamesDone, []string{appAsar, _appAsar})

	log.Patch.Debug("Writing custom app.asar to", appAsar)
	if err := writeAppAsar(appAsar, patcher); err != nil {
		return err
	}

	return nil
}

type DownloadError struct{ error }

func (e DownloadError) Unwrap() error {
	return e.error
}

func (d *Download) UpdateBuilds() error {
	if err := d.installLatestBuilds(); err != nil {
		return DownloadError{err}
	}
	return nil
}

func (di *DiscordInstall) Patch(download *Download, repair bool) error {
	if !IsDevInstall && (repair || LatestHash != InstalledHash || !BuildsComplete()) {
		if err := download.UpdateBuilds(); err != nil {
			return err
		}
	} else if err := download.beginApply(); err != nil {
		return err
	}

	log.Patch.Info("Patching " + di.Path + "...")
	preparePatch(di)

	settingsPath := di.launcherSettingsPath()
	settings, err := appLauncherSettings(settingsPath)
	if err != nil {
		return err
	}

	if err := di.withQuarantinePreserved(di.injectVencord); err != nil {
		return err
	}

	if settings != nil {
		log.Patch.Info("Switching Discord from Phoenix to the classic app")
		if err := os.WriteFile(settingsPath, settings, 0644); err != nil {
			return err
		}
		di.switchedFromPhoenix = true
	}

	log.Patch.Info("Successfully patched", di.Path)
	return nil
}

func (di *DiscordInstall) injectVencord() error {
	if di.IsPatched {
		log.Patch.Info(di.Path, "is already patched. Unpatching first...")
		if err := di.Unpatch(); err != nil {
			if errors.Is(err, os.ErrPermission) {
				return err
			}
			return errors.New("patch: Failed to unpatch already patched install '" + di.Path + "':\n" + err.Error())
		}
	}

	if err := patchAppAsar(di.resourcesPath); err != nil {
		return err
	}

	di.IsPatched = true

	if di.IsFlatpak {
		name := getFlatpakAppId(di.Path)

		log.Patch.Debug("Granting Flatpak access to", filesDir)

		isSystemFlatpak := strings.HasPrefix(di.Path, "/var")
		var args []string
		if !isSystemFlatpak {
			args = append(args, "--user")
		}
		args = append(args, "override", name, "--filesystem="+filesDir)
		fullCmd := "flatpak " + strings.Join(args, " ")

		log.Patch.Debug("Running", fullCmd)

		var err error
		if !isSystemFlatpak && os.Getuid() == 0 {
			// We are operating on a user flatpak but are root
			actualUser := os.Getenv("SUDO_USER")
			log.Patch.Debug("This is a user install but we are root. Using su to run as", actualUser)
			cmd := exec.Command("su", "-", actualUser, "-c", "sh", "-c", fullCmd)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			err = cmd.Run()
		} else {
			cmd := exec.Command("flatpak", args...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			err = cmd.Run()
		}
		if err != nil {
			return errors.New("Failed to grant Discord Flatpak access to " + filesDir + ": " + err.Error())
		}
	}
	return nil
}

//endregion

// region Unpatch

func unpatchAppAsar(dir string) (errOut error) {
	appAsar := path.Join(dir, "app.asar")
	appAsarTmp := path.Join(dir, "app.asar.tmp")
	_appAsar := path.Join(dir, "_app.asar")

	var renamesDone [][]string
	defer func() {
		if errOut != nil && len(renamesDone) > 0 {
			log.Patch.Error("Failed to unpatch. Undoing partial unpatch")
			for _, rename := range renamesDone {
				if innerErr := os.Rename(rename[1], rename[0]); innerErr != nil {
					log.Patch.Error("Failed to undo partial unpatch. This install is probably bricked.", innerErr)
				} else {
					log.Patch.Info("Successfully undid all changes")
				}
			}
		} else if errOut == nil {
			if innerErr := os.RemoveAll(appAsarTmp); innerErr != nil {
				log.Patch.Warn("Failed to delete the temporary app.asar backup:", innerErr)
			}
		}
	}()

	log.Patch.Debug("Renaming", appAsar, "to", appAsarTmp)
	if err := os.Rename(appAsar, appAsarTmp); err != nil {
		err = checkSharingViolation(err)
		log.Patch.Error(err.Error())
		errOut = err
	} else {
		renamesDone = append(renamesDone, []string{appAsar, appAsarTmp})
	}

	log.Patch.Debug("Renaming", _appAsar, "to", appAsar)
	if err := os.Rename(_appAsar, appAsar); err != nil {
		err = checkSharingViolation(err)
		log.Patch.Error(err.Error())
		errOut = err
	} else {
		renamesDone = append(renamesDone, []string{_appAsar, appAsar})
	}
	return
}

func (di *DiscordInstall) Unpatch() error {
	log.Patch.Info("Unpatching " + di.Path + "...")

	preparePatch(di)

	if err := unpatchAppAsar(di.resourcesPath); err != nil {
		return err
	}

	log.Patch.Info("Successfully unpatched", di.Path)
	di.IsPatched = false
	return nil
}

//endregion
