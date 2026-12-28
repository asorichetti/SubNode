package cmd

import (
	"subnode-ui-cli/internal/uxgates"

	"github.com/spf13/cobra"
)

var smokeCmd = &cobra.Command{
	Use:   "smoke",
	Short: "Run all journeys with strict gates",
	Long:  `Run all journeys with --ux-gates fail in headless mode.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Override flags for smoke tests
		gateMode = uxgates.ModeFail
		headless = true

		return runJourneys([]string{})
	},
}
