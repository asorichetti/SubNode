package journeys

import (
	"fmt"

	"subnode-ui-cli/internal/uxgates"
)

func init() {
	Register(Journey{
		Name:  "gate-pagestate-fires",
		Suite: "gates",
		Desc:  "Proves pagestate gate fires on broken page",
		Run: func(ctx *Context) error {
			// Navigate directly to broken page (bypassing gotoAndGates)
			_, err := ctx.Page.Goto(ctx.BaseURL + "/broken")
			if err != nil {
				return err
			}

			// Replace ctx.Gates with a fresh recorder to avoid journey runner gate check
			ctx.Gates = uxgates.NewRecorder(uxgates.ModeOff)

			// Run pagestate gate
			uxgates.RunPageState(ctx.Page, ctx.Gates)

			// Verify gate failed
			results := ctx.Gates.Results()
			if len(results) == 0 {
				return errNoResults
			}

			last := results[len(results)-1]
			if last.Pass {
				return errGateShouldFail
			}

			return nil
		},
	})

	Register(Journey{
		Name:  "gate-all-fires",
		Suite: "gates",
		Desc:  "Proves all gates fire when page is broken",
		Run: func(ctx *Context) error {
			// Navigate directly to broken page (bypassing gotoAndGates)
			if _, err := ctx.Page.Goto(ctx.BaseURL + "/broken"); err != nil {
				return err
			}
			// The page has no content marker, logs an error and makes a request
			// that fails. Break what the other gates check too.
			if _, err := ctx.Page.Evaluate(`() => {
				document.body.style.margin = "8px";
				document.body.appendChild(document.createElement("button"));
			}`); err != nil {
				return err
			}

			// A fresh recorder, so that these failures don't fail the journey
			gates := uxgates.NewRecorder(uxgates.ModeOff)
			uxgates.RunPageState(ctx.Page, gates)
			uxgates.RunRender(ctx.Page, gates)
			uxgates.RunA11y(ctx.Page, gates)
			uxgates.RunConsole(ctx.Page, ctx.Events, gates)
			uxgates.RunNetwork(ctx.Page, ctx.Events, gates)
			if n := len(gates.Results()); n != 5 {
				return fmt.Errorf("got %d gate results, want 5", n)
			}
			for _, r := range gates.Results() {
				if r.Pass || len(r.Findings) == 0 {
					return fmt.Errorf("the %s gate passed on a broken page", r.Gate)
				}
			}
			return nil
		},
	})
}

var errNoResults = &journeyError{msg: "no gate results returned"}
var errGateShouldFail = &journeyError{msg: "gate should have failed but passed"}

type journeyError struct {
	msg string
}

func (e *journeyError) Error() string {
	return e.msg
}
