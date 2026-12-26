package journeys

import (
	"fmt"
	"net/http"
	"time"
)

func init() {
	Register(Journey{
		Name:  "auth-login-page",
		Suite: "auth",
		Desc:  "Login page renders with form fields",
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/login") },
				func() error {
					return ctx.visible(testID("auth-login-form"), testID("auth-username"), testID("auth-password"), testID("auth-submit"))
				},
			)
		},
	})

	Register(Journey{
		Name:         "auth-login-invalid",
		Suite:        "auth",
		Desc:         "Login with invalid credentials shows error",
		ExpectStatus: []int{http.StatusUnauthorized},
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/login") },
				func() error { return ctx.fill("auth-username", "nonexistent") },
				func() error { return ctx.fill("auth-password", "wrongpassword") },
				func() error { return ctx.click(testID("auth-submit")) },
				func() error { return ctx.text("Invalid credentials") },
				func() error { return ctx.visible(testID("nav-login")) },
			)
		},
	})

	Register(Journey{
		Name:  "auth-register-page",
		Suite: "auth",
		Desc:  "Registration page renders with invite code field",
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/register") },
				func() error {
					return ctx.visible(testID("auth-register-form"), testID("auth-invite-code"), testID("auth-email"), testID("auth-submit"))
				},
			)
		},
	})

	Register(Journey{
		Name:  "auth-register",
		Suite: "auth",
		Desc:  "An invite code from the dashboard creates a new account",
		Run: func(ctx *Context) error {
			if err := ctx.login(); err != nil {
				return err
			}
			code, err := ctx.createInvite()
			if err != nil {
				return err
			}
			username := fmt.Sprintf("user%d", time.Now().UnixNano())
			return steps(
				func() error { return ctx.click(testID("nav-logout")) },
				func() error { return ctx.click(testID("nav-register")) },
				func() error { return ctx.register(code, username) },
				func() error { return ctx.visible(testID("nav-logout")) },
				func() error { return ctx.text(username) },
			)
		},
	})

	Register(Journey{
		Name:         "auth-invalid-code",
		Suite:        "auth",
		Desc:         "Registration with invalid invite code shows error",
		ExpectStatus: []int{http.StatusForbidden},
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/register") },
				func() error { return ctx.register("INVALID-CODE", "testuser123") },
				func() error { return ctx.text("Invalid or expired invite code") },
				func() error { return ctx.visible(testID("nav-login")) },
			)
		},
	})

	Register(Journey{
		Name:  "auth-logout",
		Suite: "auth",
		Desc:  "Logging out shows login/register links",
		Run: func(ctx *Context) error {
			return steps(
				ctx.login,
				func() error { return ctx.click(testID("nav-logout")) },
				func() error { return ctx.visible(testID("nav-login"), testID("nav-register")) },
				func() error { return ctx.Goto("/") },
				func() error { return ctx.visible(testID("nav-login")) },
			)
		},
	})
}

func (c *Context) register(code, username string) error {
	return steps(
		func() error { return c.fill("auth-invite-code", code) },
		func() error { return c.fill("auth-username", username) },
		func() error { return c.fill("auth-email", username+"@example.com") },
		func() error { return c.fill("auth-password", "password123") },
		func() error { return c.click(testID("auth-submit")) },
	)
}
