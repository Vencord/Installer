//go:build !windows

package main

import "errors"

func (di *DiscordInstall) patchPhoenixBootstrap() error {
	return errors.New("Phoenix V1 currently supports Windows x64 only")
}
func (di *DiscordInstall) unpatchPhoenixBootstrap() error {
	return errors.New("Phoenix V1 currently supports Windows x64 only")
}

func checkPhoenixUpdateStatus(_ *DiscordInstall) (any, error) {
	return nil, errors.New("Phoenix currently supports Windows x64 only")
}

func phoenixInstalledRevision(branch ...string) string { return "Not installed" }
