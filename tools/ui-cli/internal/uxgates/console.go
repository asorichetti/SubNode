package uxgates

import (
	"strings"

	"subnode-ui-cli/internal/browser"

	"github.com/mxschmitt/playwright-go"
)

const consoleGateName = "console"

// RunConsole runs the console gate
func RunConsole(page playwright.Page, snapshots *browser.Snapshots, recorder *Recorder) {
	duration := NewDuration()

	result := Result{
		Gate:       consoleGateName,
		Target:     "console",
		Pass:       true,
		DurationMs: 0,
	}

	console, _, errors := snapshots.Snapshot()

	for _, entry := range console {
		// The browser logs failed requests here too; those are for the network
		// gate, which knows the expected ones
		if entry.Type != "error" || strings.HasPrefix(entry.Text, "Failed to load resource:") {
			continue
		}
		result.Pass = false
		result.Findings = append(result.Findings, Finding{
			Gate:     consoleGateName,
			Severity: "error",
			Message:  "Console error: " + entry.Text,
		})
	}

	for _, errMsg := range errors {
		result.Pass = false
		result.Findings = append(result.Findings, Finding{
			Gate:     consoleGateName,
			Severity: "error",
			Message:  "Page error: " + errMsg,
		})
	}

	result.DurationMs = duration.Elapsed()
	recorder.Add(result)
}
