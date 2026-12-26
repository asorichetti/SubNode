package journeys

import (
	"errors"
	"fmt"
	"net/http"
)

func init() {
	Register(Journey{
		Name:  "keyboard-tab-order",
		Suite: "keyboard",
		Desc:  "Tab order follows logical reading order",
		Run: func(ctx *Context) error {
			if err := ctx.Goto("/"); err != nil {
				return err
			}
			for _, want := range []string{"nav-home", "nav-login", "nav-register", "home-node-card"} {
				if err := ctx.Page.Keyboard().Press("Tab"); err != nil {
					return err
				}
				got, err := ctx.Page.Evaluate(`() => document.activeElement.getAttribute("data-testid")`)
				if err != nil {
					return err
				}
				if got != want {
					return fmt.Errorf("Tab moved to %v, want %s", got, want)
				}
			}
			return nil
		},
	})

	Register(Journey{
		Name:  "keyboard-escape",
		Suite: "keyboard",
		Desc:  "Escape doesn't clear a form",
		Run: func(ctx *Context) error {
			if err := steps(
				func() error { return ctx.Goto("/login") },
				func() error { return ctx.fill("auth-username", "testuser") },
			); err != nil {
				return err
			}
			username := ctx.Page.Locator(testID("auth-username"))
			if err := username.Press("Escape"); err != nil {
				return err
			}
			if value, err := username.InputValue(); err != nil || value != "testuser" {
				return errors.Join(err, fmt.Errorf("username is %q after Escape", value))
			}
			return nil
		},
	})

	Register(Journey{
		Name:         "keyboard-enter-submit",
		Suite:        "keyboard",
		Desc:         "Enter key submits forms",
		ExpectStatus: []int{http.StatusUnauthorized},
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/login") },
				func() error { return ctx.fill("auth-username", "nonexistent") },
				func() error { return ctx.fill("auth-password", "wrongpassword") },
				func() error { return ctx.Page.Locator(testID("auth-password")).Press("Enter") },
				func() error { return ctx.text("Invalid credentials") },
			)
		},
	})

	Register(Journey{
		Name:  "focus-visible-rings",
		Suite: "keyboard",
		Desc:  "Focusable elements show visible focus indicators",
		Run: func(ctx *Context) error {
			if err := ctx.Goto("/"); err != nil {
				return err
			}
			if err := ctx.Page.Keyboard().Press("Tab"); err != nil {
				return err
			}
			visible, err := ctx.Page.Evaluate(`() => {
				const style = getComputedStyle(document.activeElement);
				return style.outlineStyle !== "none" || style.boxShadow !== "none";
			}`)
			if err != nil {
				return err
			}
			if visible != true {
				return errors.New("the focused link has no visible outline")
			}
			return nil
		},
	})
}
