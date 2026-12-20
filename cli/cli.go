//go:build cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Vencord Installer, a cross platform gui/cli app for installing Vencord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 */

package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"vencordinstaller/buildinfo"
	"vencordinstaller/installer"
	"vencordinstaller/log"

	"github.com/fatih/color"
)

var discords []*installer.DiscordInstall
var interactive = false
var ansiSupported = false

var (
	styleBold     = color.New(color.Bold)
	styleFaint    = color.New(color.Faint)
	styleCyan     = color.New(color.FgCyan)
	styleBoldCyan = color.New(color.FgCyan, color.Bold)
	styleGreen    = color.New(color.FgGreen)
	styleRed      = color.New(color.FgRed)
	styleYellow   = color.New(color.FgYellow)
)

func selectArrowIcon() string {
	if runtime.GOOS == "windows" {
		return ">"
	}
	return "▸"
}

func checkIcon() string {
	if runtime.GOOS == "windows" {
		return "v"
	}
	return "✔"
}

func crossIcon() string {
	if runtime.GOOS == "windows" {
		return "x"
	}
	return "✗"
}

func isValidBranch(branch string) bool {
	switch branch {
	case "", "stable", "ptb", "canary", "auto":
		return true
	default:
		return false
	}
}

func die(msg string) {
	log.App.Error(msg)
	exitFailure()
}

func Run() {
	ansiSupported = initAnsiColor()

	// Used by log.go init func
	flag.Bool("debug", false, "Enable debug info")

	var helpFlag = flag.Bool("help", false, "View usage instructions")
	var versionFlag = flag.Bool("version", false, "View the program version")
	var updateSelfFlag = flag.Bool("update-self", false, "Update me to the latest version")
	var installFlag = flag.Bool("install", false, "Install Vencord")
	var updateFlag = flag.Bool("repair", false, "Repair Vencord")
	var uninstallFlag = flag.Bool("uninstall", false, "Uninstall Vencord")
	var installOpenAsarFlag = flag.Bool("install-openasar", false, "Install OpenAsar")
	var uninstallOpenAsarFlag = flag.Bool("uninstall-openasar", false, "Uninstall OpenAsar")
	var locationFlag = flag.String("location", "", "The location of the Discord install to modify")
	var branchFlag = flag.String("branch", "", "The branch of Discord to modify [auto|stable|ptb|canary]")
	flag.Parse()

	if *helpFlag {
		flag.Usage()
		return
	}

	if *versionFlag {
		fmt.Println(
			styleBoldCyan.Sprint("Vencord Installer Cli"),
			styleGreen.Sprint(buildinfo.InstallerTag),
			styleFaint.Sprint("("+buildinfo.InstallerGitHash+")"),
		)
		fmt.Println("Copyright (C) 2023 Vendicated and Vencord contributors")
		fmt.Println("License GPLv3+: GNU GPL version 3 or later <https://gnu.org/licenses/gpl.html>.")
		return
	}

	githubDone := installer.InitGithubDownloader()

	if *updateSelfFlag {
		if !<-installer.SelfUpdateCheckDoneChan {
			die("Can't update self because checking for updates failed")
		}
		if err := installer.UpdateSelf(installer.NewDownload()); err != nil {
			log.Updates.Error("Failed to update self:", err)
			exitFailure()
		}
		exitSuccess()
	}

	if *locationFlag != "" && *branchFlag != "" {
		die("The 'location' and 'branch' flags are mutually exclusive.")
	}

	if !isValidBranch(*branchFlag) {
		die("The 'branch' flag must be one of the following: [auto|stable|ptb|canary]")
	}

	if *installFlag || *updateFlag {
		if err := <-githubDone; err != nil {
			verb := "updating"
			if *installFlag {
				verb = "installing"
			}
			die("Not " + verb + " as fetching release data failed. If this issue persists, see https://vencord.dev/support")
		}
	}

	install, uninstall, update, installOpenAsar, uninstallOpenAsar := *installFlag, *uninstallFlag, *updateFlag, *installOpenAsarFlag, *uninstallOpenAsarFlag
	switches := []*bool{&install, &update, &uninstall, &installOpenAsar, &uninstallOpenAsar}
	var discord *installer.DiscordInstall

	if !slices.ContainsFunc(switches, func(b *bool) bool { return *b }) {
		interactive = true

		choices := []string{
			"Install Vencord",
			"Repair Vencord",
			"Uninstall Vencord",
			"Install OpenAsar",
			"Uninstall OpenAsar",
			"View Help Menu",
			"Update Vencord Installer",
			"Quit",
		}

		for {
			install, uninstall, update, installOpenAsar, uninstallOpenAsar = false, false, false, false, false

			_, choice, err := runSelect("What would you like to do?", choices, false, false, true)
			handlePromptError(err)

			switch choice {
			case "View Help Menu":
				flag.Usage()
				exit(0)
			case "Quit":
				return
			case "Update Vencord Installer":
				if err := installer.UpdateSelf(installer.NewDownload()); err != nil {
					log.Updates.Error("Failed to update self:", err)
					exitFailure()
				}
				exitSuccess()
			}

			*switches[slices.Index(choices, choice)] = true

			action := "patch"
			if uninstall {
				action = "unpatch"
			} else if update {
				action = "repair"
			}

			selected, err := promptDiscord(action, *locationFlag, *branchFlag, true)
			if errors.Is(err, errBack) {
				continue
			}
			handlePromptError(err)

			discord = selected
			break
		}
	}

	var err error
	var errSilent error
	if install {
		if discord == nil {
			discord, err = promptDiscord("patch", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		err = discord.Patch(installer.NewDownload(), false)
	} else if uninstall {
		if discord == nil {
			discord, err = promptDiscord("unpatch", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		errSilent = discord.Unpatch()
	} else if update {
		if discord == nil {
			discord, err = promptDiscord("repair", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		err = discord.Patch(installer.NewDownload(), true)
	} else if installOpenAsar {
		if discord == nil {
			discord, err = promptDiscord("patch", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		if !discord.IsOpenAsar() {
			err = discord.InstallOpenAsar(installer.NewDownload())
		} else {
			die("OpenAsar already installed")
		}
	} else if uninstallOpenAsar {
		if discord == nil {
			discord, err = promptDiscord("patch", *locationFlag, *branchFlag, false)
			handlePromptError(err)
		}
		if discord.IsOpenAsar() {
			err = discord.UninstallOpenAsar()
		} else {
			die("OpenAsar not installed")
		}
	}

	if err != nil {
		if discord != nil {
			discord.ClearPendingRelaunch()
		}
		log.App.Error(err)
		exitFailure()
	}
	if errSilent != nil {
		if discord != nil {
			discord.ClearPendingRelaunch()
		}
		exitFailure()
	}

	if discord != nil {
		handlePostPatchRelaunch(discord, interactive || (*locationFlag == "" && *branchFlag == ""))
	}

	exitSuccess()
}

func isStdinTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func handlePostPatchRelaunch(di *installer.DiscordInstall, canPrompt bool) {
	name := di.DisplayName()

	if runtime.GOOS == "windows" {
		relaunched, err := di.RelaunchKilled()
		if err != nil {
			log.Process.Warn("Failed to relaunch", name+":", err)
		} else if relaunched {
			log.Process.Info("Relaunched", name)
		}
		return
	}

	if !canPrompt || !isStdinTerminal() {
		return
	}

	running := di.FindRunning()
	if running == nil {
		return
	}

	_, choice, err := runSelect(
		name+" is currently running. Would you like to relaunch it?",
		[]string{"Yes", "No"},
		false,
		true,
		false,
	)
	handlePromptError(err)

	if choice == "Yes" {
		log.Process.Info("Relaunching", name+"...")
		if err := di.Relaunch(running); err != nil {
			log.Process.Warn("Failed to relaunch", name+":", err)
		}
	}
}

func exit(status int) {
	if runtime.GOOS == "windows" && isDoubleClickRun() && interactive {
		fmt.Print("Press Enter to exit")
		var b byte
		_, _ = fmt.Scanf("%v", &b)
	}
	os.Exit(status)
}

func exitSuccess() {
	if runtime.GOOS == "windows" {
		color.HiGreen("Success!")
	} else {
		color.HiGreen("✔ Success!")
	}
	exit(0)
}

func exitFailure() {
	if runtime.GOOS == "windows" {
		color.HiRed("Failed! If this issue persists, see https://vencord.dev/support")
	} else {
		color.HiRed("✗ Failed! If this issue persists, see https://vencord.dev/support")
	}
	exit(1)
}

func handlePromptError(err error) {
	if errors.Is(err, errCanceled) {
		exit(0)
	}

	log.FatalIfErr(err)
}

func promptDiscord(action, dir, branch string, allowBack bool) (*installer.DiscordInstall, error) {
	discords = installer.FindDiscords()

	if branch == "auto" {
		for _, b := range []string{"stable", "canary", "ptb"} {
			for _, install := range discords {
				if install.Branch == b {
					return install, nil
				}
			}
		}
		die("No Discord install found. Before proceeding, make sure Discord is installed. snap is not supported!")
	}

	if branch != "" {
		for _, install := range discords {
			if install.Branch == branch {
				return install, nil
			}
		}
		die("Discord " + branch + " not found")
	}

	if dir != "" {
		if discord := installer.ParseCustomInstall(dir); discord != nil {
			return discord, nil
		}

		die(dir + " is not a valid Discord install. Hint: snap is not supported")
	}

	for {
		idx, err := runDiscordSelect(action, discords, allowBack)
		if err != nil {
			return nil, err
		}

		if idx < len(discords) {
			selected := discords[idx]
			discords = installer.FindDiscords()
			if refreshed := installer.FindMatchingInstall(discords, selected); refreshed != nil {
				return refreshed, nil
			}
			return selected, nil
		}

		custom, err := runCustomLocation()
		if errors.Is(err, errBack) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return custom, nil
	}
}

func truncateEnd(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 0 {
		return ""
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-3]) + "..."
}

func truncateMiddle(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return truncateEnd(s, maxLen)
	}
	remaining := maxLen - 3
	left := remaining / 2
	right := remaining - left
	return string(runes[:left]) + "..." + string(runes[len(runes)-right:])
}

func findWrapBreak(runes []rune, limit int) int {
	if limit >= len(runes) {
		return len(runes)
	}

	minBreak := limit / 2
	for i := limit - 1; i >= minBreak; i-- {
		if runes[i] == '/' || runes[i] == '\\' || runes[i] == ' ' {
			return i + 1
		}
	}

	return limit
}

func wrapDetailLine(label, value string, maxWidth int, valueStyle *color.Color) string {
	prefix := "  " + label + ": "
	continuationIndent := "    "
	runes := []rune(value)

	styleVal := func(s string) string {
		if valueStyle != nil {
			return valueStyle.Sprint(s)
		}
		return s
	}

	if len([]rune(prefix))+len(runes) <= maxWidth {
		return "  " + styleFaint.Sprint(label+":") + " " + styleVal(value)
	}

	var lines []string
	firstLimit := maxWidth - len([]rune(prefix))
	if firstLimit >= 8 {
		end := findWrapBreak(runes, firstLimit)
		lines = append(lines, "  "+styleFaint.Sprint(label+":")+" "+styleVal(string(runes[:end])))
		runes = runes[end:]
	} else {
		lines = append(lines, styleFaint.Sprint(truncateEnd("  "+label+":", maxWidth)))
	}

	contLimit := max(maxWidth-len([]rune(continuationIndent)), 1)

	for len(runes) > 0 {
		end := findWrapBreak(runes, contLimit)
		lines = append(lines, continuationIndent+styleVal(string(runes[:end])))
		runes = runes[end:]
	}

	return strings.Join(lines, "\n")
}

func runSelect(label string, items []string, allowBack, yesNo, watchUpdate bool) (int, string, error) {
	buildItems := func(maxItemWidth, _ int) ([]selectItem, bool) {
		out := make([]selectItem, len(items))
		for i, item := range items {
			text := truncateEnd(item, maxItemWidth)
			out[i] = selectItem{
				active:   styleBoldCyan.Sprint(text),
				inactive: text,
				selected: text,
			}
		}
		return out, false
	}

	finalModel, err := runProgram(newSelectModel(label, len(items), buildItems, allowBack, yesNo, watchUpdate))
	if err != nil {
		return 0, "", err
	}

	m := finalModel.(selectModel)
	if m.canceled {
		return 0, "", errCanceled
	}
	if m.wentBack {
		return 0, "", errBack
	}

	return m.cursor, items[m.cursor], nil
}

func runDiscordSelect(action string, installs []*installer.DiscordInstall, allowBack bool) (int, error) {
	buildItems := func(maxItemWidth, maxWidth int) ([]selectItem, bool) {
		anyTruncated := false
		out := make([]selectItem, 0, len(installs)+1)
		for _, d := range installs {
			item, truncated := formatDiscordSelectItem(d, maxItemWidth, maxWidth)
			if truncated {
				anyTruncated = true
			}
			out = append(out, item)
		}

		custom := truncateEnd("Custom Location", maxItemWidth)
		out = append(out, selectItem{
			active:   styleBoldCyan.Sprint(custom),
			inactive: custom,
			selected: custom,
		})
		return out, anyTruncated
	}

	finalModel, err := runProgram(newSelectModel(
		"Select Discord install to "+action,
		len(installs)+1,
		buildItems,
		allowBack,
		false,
		false,
	))
	if err != nil {
		return 0, err
	}

	m := finalModel.(selectModel)
	if m.canceled {
		return 0, errCanceled
	}
	if m.wentBack {
		return 0, errBack
	}

	return m.cursor, nil
}

func runCustomLocation() (*installer.DiscordInstall, error) {
	finalModel, err := runProgram(newCustomLocationModel())
	if err != nil {
		return nil, err
	}

	m := finalModel.(customLocationModel)
	if m.canceled {
		return nil, errCanceled
	}
	if m.wentBack {
		return nil, errBack
	}

	return m.result, nil
}

func formatDiscordSelectItem(install *installer.DiscordInstall, maxItemWidth, maxDetailWidth int) (selectItem, bool) {
	branch := install.DisplayName()
	sep := " - "
	badge := ""
	if install.IsPatched {
		badge = " [Vencord Installed]"
	}

	full := branch + sep + install.Path + badge
	if len([]rune(full)) <= maxItemWidth {
		return selectItem{
			active:   styleBoldCyan.Sprint(branch) + styleCyan.Sprint(sep+install.Path) + styleGreen.Sprint(badge),
			inactive: styleBold.Sprint(branch) + styleFaint.Sprint(sep+install.Path) + styleGreen.Sprint(badge),
			selected: full,
		}, false
	}

	availPath := maxItemWidth - len([]rune(branch)) - len([]rune(sep)) - len([]rune(badge))
	var active, inactive, selected string
	suffixCut := false
	if availPath >= 10 {
		shortPath := truncateMiddle(install.Path, availPath)
		active = styleBoldCyan.Sprint(branch) + styleCyan.Sprint(sep+shortPath) + styleGreen.Sprint(badge)
		inactive = styleBold.Sprint(branch) + styleFaint.Sprint(sep+shortPath) + styleGreen.Sprint(badge)
		selected = branch + sep + shortPath + badge
	} else {
		truncated := truncateEnd(full, maxItemWidth)
		active = styleBoldCyan.Sprint(truncated)
		inactive = truncated
		selected = truncated
		suffixCut = install.IsPatched
	}

	details := wrapDetailLine("Path", install.Path, maxDetailWidth, nil)
	if suffixCut {
		details += "\n" + wrapDetailLine("Status", "Vencord Installed", maxDetailWidth, styleGreen)
	}

	return selectItem{
		active:   active,
		inactive: inactive,
		selected: selected,
		details:  details,
	}, true
}
