package cmd

import (
	"errors"
	"fmt"
	"log"
	"os"

	"subnode-ui-cli/internal/browser"
	"subnode-ui-cli/internal/uxgates"

	"github.com/mxschmitt/playwright-go"
	"github.com/spf13/cobra"
)

var navigateURL string

var navigateCmd = &cobra.Command{
	Use:   "navigate [flags] --url /path",
	Short: "Open a URL and capture evidence",
	Long: `Navigate to a URL and capture a full debug bundle:
- Screenshot
- DOM HTML
- Console logs
- Network failures
- UX gate results

Example:
  ui-cli navigate --url /login --viewport mobile`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if navigateURL == "" {
			return fmt.Errorf("--url is required")
		}

		return runNavigate(navigateURL)
	},
}

func init() {
	navigateCmd.Flags().StringVar(&navigateURL, "url", "", "URL to navigate to (required)")
}

func runNavigate(url string) error {
	// Create browser
	browserInstance, err := browser.New(headless)
	if err != nil {
		return fmt.Errorf("failed to create browser: %w", err)
	}
	defer browserInstance.Close()

	baseURL := GetBaseURL()
	fullURL := baseURL + url

	fmt.Fprintf(os.Stderr, "Navigating to %s...\n", fullURL)

	// Create run bundle
	vp := browser.SizeFromPreset(viewport)
	page, err := browserInstance.NewPage(vp, colorScheme)
	if err != nil {
		return fmt.Errorf("failed to create page: %w", err)
	}

	// Attach listeners before navigating
	snapshots := browser.NewSnapshots()
	browser.Attach(page, snapshots)

	// Create run
	bundle, err := browser.NewRun("navigate", screenshotDir, snapshots)
	if err != nil {
		return fmt.Errorf("failed to create run: %w", err)
	}
	defer bundle.Close()
	bundle.SetPage(page)

	// Navigate
	_, err = page.Goto(fullURL)
	if err != nil {
		return fmt.Errorf("navigation failed: %w", err)
	}

	// Wait for content
	timeout := float64(5000)
	locator := page.Locator("[data-testid]")
	if err := locator.First().WaitFor(playwright.LocatorWaitForOptions{Timeout: &timeout}); err != nil {
		log.Printf("Warning: no testid found within 5s (page may not have testids)\n")
	}

	// Take screenshot
	if err := bundle.WriteScreenshot(page); err != nil {
		log.Printf("Warning: screenshot failed: %v\n", err)
	}

	// Run gates
	recorder := uxgates.NewRecorder(gateMode)
	if gateMode != uxgates.ModeOff {
		uxgates.RunPageState(page, recorder)
		uxgates.RunRender(page, recorder)
		uxgates.RunA11y(page, recorder)
		uxgates.RunConsole(page, snapshots, recorder)
		uxgates.RunNetwork(page, snapshots, recorder)
		for _, finding := range recorder.Findings() {
			fmt.Fprintf(os.Stderr, "  - [%s] %s: %s\n", finding.Gate, finding.Severity, finding.Message)
		}
	}
	if _, err := bundle.WriteGateResults(recorder); err != nil {
		log.Printf("Warning: %v\n", err)
	}

	// Finish run
	artifacts := bundle.FinishOrLog()

	// Output JSON to stdout
	fmt.Fprintf(os.Stdout, "{\"run_dir\":\"%s\",\"screenshot\":\"%s\"}\n",
		artifacts.RunDir, artifacts.ScreenshotPath)

	fmt.Fprintf(os.Stderr, "✓ Bundle written to %s\n", artifacts.RunDir)
	if gateMode == uxgates.ModeFail && recorder.Failed() {
		return errors.New("gate failures detected")
	}
	return nil
}
