// SPDX-License-Identifier: GPL-3.0
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type phoenixCapabilityReport struct {
	SchemaVersion    int      `json:"schemaVersion"`
	Checked          int      `json:"checked"`
	Failed           int      `json:"failed"`
	Supported        bool     `json:"supported"`
	CriticalFailures []string `json:"criticalFailures"`
	Failures         []struct {
		Check   string `json:"check"`
		Feature string `json:"feature"`
		Reason  string `json:"reason"`
	} `json:"failures"`
}

func validatePhoenixCapabilities(di *DiscordInstall, bundle string, build *phoenixBuild) (*phoenixCapabilityReport, error) {
	expected := build.Files["phoenix_compatibility.exe"]
	if expected == "" {
		if len(build.Targets) > 0 {
			return nil, fmt.Errorf("this multi-channel build has no compatibility checker")
		}
		return nil, nil
	}
	scanner := filepath.Join(bundle, "phoenix_compatibility.exe")
	actual, err := phoenixHash(scanner)
	if err != nil || actual != expected {
		return nil, fmt.Errorf("compatibility checker checksum mismatch")
	}
	dir, err := phoenixBootstrapDir(di.branch)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(filepath.Dir(dir), "compatibility-install.json")
	if err = os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return nil, err
	}
	clientPath := filepath.Join(di.path, phoenixExecutable(di.branch))
	clientHash, err := phoenixHash(clientPath)
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(filepath.Dir(dir), "compatibility")
	cached := filepath.Join(cache, clientHash+"-"+actual+".json")
	data, cacheErr := os.ReadFile(cached)
	var prior phoenixCapabilityReport
	if cacheErr == nil && json.Unmarshal(data, &prior) == nil && prior.SchemaVersion == 1 && prior.Checked > 0 && !(prior.Supported && len(prior.CriticalFailures) > 0) {
		if err = writePhoenixSetupFile(file, data); err != nil {
			return nil, err
		}
		Log.Info("Reusing compatibility checks for the exact client and checker hashes.")
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, scanner, clientPath, "--compatibility", "--report", file)
		cmd.SysProcAttr = phoenixSetupProcessAttributes()
		if output, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("native compatibility check failed: %w: %.1000s", err, output)
		}
	}
	data, err = os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var report phoenixCapabilityReport
	if err = json.Unmarshal(data, &report); err != nil {
		return nil, err
	}
	if report.SchemaVersion != 1 || report.Checked == 0 || (report.Supported && len(report.CriticalFailures) > 0) {
		return nil, fmt.Errorf("invalid native compatibility report")
	}
	afterHash, err := phoenixHash(clientPath)
	if err != nil || afterHash != clientHash {
		return nil, fmt.Errorf("Phoenix changed during compatibility validation; retry installation")
	}
	if err := os.MkdirAll(cache, 0755); err != nil {
		return nil, err
	}
	// Reuse this exact scan on the first launch, still invalidated by either file hash.
	if err := writePhoenixSetupFile(filepath.Join(cache, clientHash+"-"+actual+".json"), data); err != nil {
		return nil, err
	}
	Log.Info(fmt.Sprintf("Phoenix compatibility: %d checks; %d failures. Details: %s", report.Checked, report.Failed, file))
	for _, failure := range report.Failures {
		Log.Warn(failure.Feature + ": " + failure.Check + ": " + failure.Reason)
	}
	if !report.Supported {
		return &report, fmt.Errorf("%d native checks failed; critical features unavailable: %v. Check for a compatibility update. Details: %s", report.Failed, report.CriticalFailures, file)
	}
	return &report, nil
}
