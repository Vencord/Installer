package main

import (
	"strings"
	"testing"
)

func TestDownloadNoticeFollowsReleaseRepositories(t *testing.T) {
	client, installer := VencordRepository, InstallerRepository
	t.Cleanup(func() { VencordRepository, InstallerRepository = client, installer })
	for _, repositories := range [][2]string{
		{"Vendicated/Vencord", "Vencord/Installer"},
		{"example/Vencord", "Vencord/Installer"},
		{"Vendicated/Vencord", "example/Installer"},
		{"example/Vencord", "example/Installer"},
	} {
		VencordRepository, InstallerRepository = repositories[0], repositories[1]
		title, body := downloadNotice()
		official := repositories == [2]string{"Vendicated/Vencord", "Vencord/Installer"}
		if official != (title == "Official Download Notice") || official == strings.Contains(body, "unofficial community build") {
			t.Fatalf("incorrect notice for %v: %s / %s", repositories, title, body)
		}
	}
}
