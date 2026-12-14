// SPDX-License-Identifier: GPL-3.0
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func phoenixBranchForVersion(dir string) string {
	var packaging struct {
		Channel string `json:"channel"`
	}
	data, _ := os.ReadFile(filepath.Join(dir, "discord-packaging.json"))
	if json.Unmarshal(data, &packaging) == nil && (packaging.Channel == "stable" || packaging.Channel == "ptb" || packaging.Channel == "canary") {
		return phoenixBranch(packaging.Channel)
	}
	return phoenixBranchAt(filepath.Dir(dir))
}
