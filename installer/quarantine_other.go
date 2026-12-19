//go:build !darwin

package installer

func (di *DiscordInstall) withQuarantinePreserved(patch func() error) error {
	return patch()
}
