package journeys

import (
	"fmt"
	"strconv"

	"github.com/mxschmitt/playwright-go"
)

func init() {
	Register(Journey{
		Name:  "dashboard-protected",
		Suite: "dashboard",
		Desc:  "Dashboard is only accessible when authenticated",
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/dashboard") },
				func() error { return ctx.path("/login") },
				func() error { return ctx.visible(testID("auth-login-form")) },
			)
		},
	})

	Register(Journey{
		Name:  "dashboard-invites-list",
		Suite: "dashboard",
		Desc:  "Dashboard shows invite codes, also after a page reload",
		Run: func(ctx *Context) error {
			if err := ctx.login(); err != nil {
				return err
			}
			code, err := ctx.createInvite()
			if err != nil {
				return err
			}
			return steps(
				func() error { return ctx.Goto("/dashboard") },
				func() error { return ctx.visible(inviteRow(code)) },
			)
		},
	})

	Register(Journey{
		Name:  "dashboard-create-invite",
		Suite: "dashboard",
		Desc:  "Can create new invite code from dashboard",
		Run: func(ctx *Context) error {
			if err := ctx.login(); err != nil {
				return err
			}
			_, err := ctx.createInvite()
			return err
		},
	})

	Register(Journey{
		Name:  "dashboard-revoke-invite",
		Suite: "dashboard",
		Desc:  "Can revoke existing invite code",
		Run: func(ctx *Context) error {
			if err := ctx.login(); err != nil {
				return err
			}
			code, err := ctx.createInvite()
			if err != nil {
				return err
			}
			row := ctx.Page.Locator("div.justify-between", playwright.PageLocatorOptions{Has: ctx.Page.Locator(inviteRow(code))})
			if err := row.GetByText("Revoke").Click(); err != nil {
				return err
			}
			return ctx.Page.Locator(inviteRow(code)).WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateDetached, Timeout: playwright.Float(waitMs)})
		},
	})

	Register(Journey{
		Name:  "dashboard-stats",
		Suite: "dashboard",
		Desc:  "Dashboard statistics count the invites",
		Run: func(ctx *Context) error {
			if err := ctx.login(); err != nil {
				return err
			}
			if _, err := ctx.createInvite(); err != nil {
				return err
			}
			listed, err := ctx.Page.Locator("code").Count()
			if err != nil {
				return err
			}
			total, err := ctx.Page.Locator("h3:text-is('Total Invites') + p").InnerText()
			if err != nil {
				return err
			}
			if total != strconv.Itoa(listed) {
				return fmt.Errorf("total invites shows %s, but %d are listed", total, listed)
			}
			return ctx.visible("h3:text-is('Active Invites')", "h3:text-is('Total Uses')")
		},
	})
}
