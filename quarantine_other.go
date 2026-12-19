//go:build !darwin

package main

func (di *DiscordInstall) withQuarantinePreserved(patch func() error) error {
	return patch()
}
