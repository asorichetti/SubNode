package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"subnode-ui-cli/internal/browser"
	"subnode-ui-cli/internal/journeys"
	"subnode-ui-cli/internal/uxgates"

	"github.com/mxschmitt/playwright-go"
	"github.com/spf13/cobra"
)

var journeyList bool
var journeyGrep string
var journeySuites []string

var journeyCmd = &cobra.Command{
	SilenceUsage: true,
	Use:          "journey [name] | --list | --suite X | --grep X",
	Short:        "Run test journeys",
	Long:         `Run UI test journeys against the running application.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if journeyList {
			return listJourneys()
		}
		return runJourneys(args)
	},
}

func init() {
	journeyCmd.Flags().BoolVar(&journeyList, "list", false, "List available journeys")
	journeyCmd.Flags().StringVar(&journeyGrep, "grep", "", "Filter journeys by name")
	journeyCmd.Flags().StringSliceVar(&journeySuites, "suite", nil, "Run only journeys in these suites")
}

func listJourneys() error {
	allJourneys := journeys.All()
	fmt.Fprintf(os.Stdout, "Available journeys:\n")
	for _, j := range allJourneys {
		fmt.Fprintf(os.Stdout, "  %-30s [%s] %s\n", j.Name, j.Suite, j.Desc)
	}
	return nil
}

func runJourneys(args []string) error {
	selected, err := selectJourneys(journeys.All(), args, journeyGrep, journeySuites)
	if err != nil {
		return err
	}
	failed := 0
	for _, j := range selected {
		fmt.Fprintf(os.Stderr, "Running journey: %s\n", j.Name)
		if err := runJourney(j); err != nil {
			// Reported as it happens; one failure doesn't stop the rest
			fmt.Fprintf(os.Stderr, "✗ %v\n", err)
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d journeys failed", failed)
	}
	return nil
}

// selectJourneys returns the named journeys, or all that match the filters. It
// is an error to select none: a typo must not look like a passing run.
func selectJourneys(all []journeys.Journey, names []string, grep string, suites []string) ([]journeys.Journey, error) {
	var selected []journeys.Journey
	for _, name := range names {
		i := slices.IndexFunc(all, func(j journeys.Journey) bool { return j.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("unknown journey %q; see journey --list", name)
		}
		selected = append(selected, all[i])
	}
	if len(names) > 0 {
		return selected, nil
	}
	for _, suite := range suites {
		if !slices.ContainsFunc(all, func(j journeys.Journey) bool { return j.Suite == suite }) {
			return nil, fmt.Errorf("unknown suite %q; see journey --list", suite)
		}
	}
	for _, j := range all {
		if strings.Contains(strings.ToLower(j.Name), strings.ToLower(grep)) && (len(suites) == 0 || slices.Contains(suites, j.Suite)) {
			selected = append(selected, j)
		}
	}
	if len(selected) == 0 {
		return nil, errors.New("no journeys match")
	}
	return selected, nil
}

func runJourney(j journeys.Journey) error {
	// Create browser
	browserInstance, err := browser.New(headless)
	if err != nil {
		return fmt.Errorf("failed to create browser: %w", err)
	}
	defer browserInstance.Close()

	// Create page
	vp := browser.SizeFromPreset(viewport)
	page, err := browserInstance.NewPage(vp, colorScheme)
	if err != nil {
		return fmt.Errorf("failed to create page: %w", err)
	}

	// Attach listeners
	snapshots := browser.NewSnapshots()
	browser.Attach(page, snapshots)

	// Create recorder
	recorder := uxgates.NewRecorder(gateMode)

	// Create context
	ctx := &journeys.Context{
		Page:    page,
		BaseURL: GetBaseURL(),
		Gates:   recorder,
		Events:  snapshots,
		Logf:    func(format string, args ...any) {},
	}

	// Goto helper
	ctx.Goto = func(url string) error {
		return gotoAndGates(page, GetBaseURL()+url, snapshots, recorder)
	}

	// Run journey
	if err := j.Run(ctx); err != nil {
		if file, shotErr := browser.Screenshot(page, filepath.Join(screenshotDir, "failed-"+j.Name+".png")); shotErr == nil {
			fmt.Fprintf(os.Stderr, "Screenshot: %s\n", file)
		}
		return fmt.Errorf("journey %s failed: %w", j.Name, err)
	}

	// Skip gate checking for gate test journeys
	if j.Suite == "gates" {
		fmt.Fprintf(os.Stderr, "✓ Journey %s passed\n", j.Name)
		return nil
	}

	// Run console and network gates at the end
	uxgates.RunConsole(page, snapshots, recorder)
	uxgates.RunNetwork(page, snapshots, recorder, j.ExpectStatus...)

	if recorder.Failed() && gateMode != uxgates.ModeOff {
		fmt.Fprintf(os.Stderr, "\n⚠️ Gate failures:\n")
		for _, finding := range recorder.Findings() {
			fmt.Fprintf(os.Stderr, "  - [%s] %s: %s\n", finding.Gate, finding.Severity, finding.Message)
		}
		if gateMode == uxgates.ModeFail {
			return fmt.Errorf("journey %s failed: gate failures detected", j.Name)
		}
	}

	fmt.Fprintf(os.Stderr, "✓ Journey %s passed\n", j.Name)
	return nil
}

func gotoAndGates(page playwright.Page, url string, snapshots *browser.Snapshots, recorder *uxgates.Recorder) error {
	_, err := page.Goto(url)
	if err != nil {
		return err
	}

	// Run gates
	uxgates.RunPageState(page, recorder)
	uxgates.RunRender(page, recorder)
	uxgates.RunA11y(page, recorder)

	return nil
}
