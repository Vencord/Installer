package main

import (
	"strings"
	"testing"
)

func TestReleaseDefaultsStayOnOfficialRepositories(t *testing.T) {
	if VencordRepository != "Vendicated/Vencord" || InstallerRepository != "Vencord/Installer" || ReleaseChannel != "" {
		t.Fatal("source defaults changed away from upstream")
	}
	if ReleaseUrl != "https://api.github.com/repos/Vendicated/Vencord/releases/latest" {
		t.Fatal("normal Vencord release endpoint changed:", ReleaseUrl)
	}
	if !strings.HasPrefix(GetInstallerDownloadLink(), "https://github.com/Vencord/Installer/releases/latest/download/") {
		t.Fatal("normal installer download endpoint changed")
	}
}

func TestForkChannelDoesNotFallBackToOfficialBuilds(t *testing.T) {
	previous := ReleaseChannel
	ReleaseChannel = "test-beta"
	t.Cleanup(func() { ReleaseChannel = previous })
	if got := releaseAPI("example/client"); got != "https://api.github.com/repos/example/client/releases/tags/test-beta" {
		t.Fatal(got)
	}
	if got := releaseFallback("example/client", "Vendicated/Vencord", "https://vencord.dev/releases/vencord"); got != releaseAPI("example/client") {
		t.Fatal("fork would silently fall back upstream:", got)
	}
}
