package journeys

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

func init() {
	Register(Journey{
		Name:  "post-create-button",
		Suite: "posts",
		Desc:  "New Post button visible on node page only when authenticated",
		Run: func(ctx *Context) error {
			button := testID("node-new-post-btn")
			if err := steps(
				func() error { return ctx.Goto("/node/welcome") },
				func() error { return ctx.visible(testID("node-header")) },
			); err != nil {
				return err
			}
			if count, err := ctx.Page.Locator(button).Count(); err != nil || count > 0 {
				return errors.Join(err, errors.New("New Post is visible when logged out"))
			}
			return steps(
				ctx.login,
				func() error { return ctx.Goto("/node/welcome") },
				func() error { return ctx.visible(button) },
			)
		},
	})

	Register(Journey{
		Name:  "post-create-and-vote",
		Suite: "posts",
		Desc:  "Can create a post, vote on it, take the vote back and return to the node",
		Run: func(ctx *Context) error {
			title := fmt.Sprintf("Post %d", time.Now().UnixNano())
			count := func(want string) string { return testID("post-vote-count") + ":text-is('" + want + "')" }
			return steps(
				ctx.login,
				func() error { return ctx.click(testID("home-node-card") + ":has-text('Welcome')") },
				func() error { return ctx.click(testID("node-new-post-btn")) },
				func() error { return ctx.fill("new-post-title", title) },
				func() error { return ctx.fill("new-post-body", "A body") },
				func() error { return ctx.fill("new-post-tags", "Go, web") },
				func() error { return ctx.click(testID("new-post-submit")) },
				func() error {
					return ctx.visible(testID("post-title")+":text-is('"+title+"')", "span:text-is('go')", count("0"))
				},
				func() error { return ctx.click(testID("post-vote-up")) },
				func() error { return ctx.visible(count("1")) },
				func() error { return ctx.click(testID("post-vote-down")) },
				func() error { return ctx.visible(count("-1")) },
				func() error { return ctx.click(testID("post-vote-down")) },
				func() error { return ctx.visible(count("0")) },
				func() error { return ctx.click(testID("post-back-to-node")) },
				func() error { return ctx.path("/node/welcome") },
				func() error { return ctx.visible(testID("node-posts-list") + " :text-is('" + title + "')") },
			)
		},
	})

	Register(Journey{
		Name:         "auth-expired-session",
		Suite:        "auth",
		Desc:         "Opening a protected page with an expired session leads to the login",
		ExpectStatus: []int{http.StatusUnauthorized},
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/") },
				func() error {
					_, err := ctx.Page.Evaluate(`() => localStorage.setItem("token", "expired")`)
					return err
				},
				func() error { return ctx.Goto("/dashboard") },
				func() error { return ctx.path("/login") },
				ctx.submitLogin,
				func() error { return ctx.path("/dashboard") },
				func() error { return ctx.visible("h1") },
			)
		},
	})

	Register(Journey{
		Name:         "post-draft-survives-expiry",
		Suite:        "posts",
		Desc:         "A post being written is still there after the session expired",
		ExpectStatus: []int{http.StatusUnauthorized},
		Run: func(ctx *Context) error {
			title := ctx.Page.Locator(testID("new-post-title"))
			return steps(
				ctx.login,
				func() error { return ctx.Goto("/node/welcome/new-post") },
				func() error { return ctx.fill("new-post-title", "My draft") },
				func() error {
					_, err := ctx.Page.Evaluate(`() => localStorage.setItem("token", "expired")`)
					return err
				},
				func() error { return ctx.click(testID("new-post-submit")) },
				func() error { return ctx.path("/login") },
				ctx.submitLogin,
				func() error { return ctx.path("/node/welcome/new-post") },
				func() error {
					if value, err := title.InputValue(); err != nil || value != "My draft" {
						return errors.Join(err, fmt.Errorf("the title is %q, want the draft", value))
					}
					return nil
				},
			)
		},
	})

	Register(Journey{
		Name:  "post-vote-buttons",
		Suite: "posts",
		Desc:  "Post pages show vote up/down buttons",
		Run: func(ctx *Context) error {
			return steps(
				ctx.openWelcomePost,
				func() error { return ctx.visible(testID("post-vote-up"), testID("post-vote-down")) },
			)
		},
	})

	Register(Journey{
		Name:  "post-vote-aria",
		Suite: "posts",
		Desc:  "Vote buttons have accessible names",
		Run: func(ctx *Context) error {
			return steps(
				ctx.openWelcomePost,
				func() error {
					return ctx.visible(testID("post-vote-up")+"[aria-label]", testID("post-vote-down")+"[aria-label]")
				},
			)
		},
	})

	Register(Journey{
		Name:  "post-comments-section",
		Suite: "posts",
		Desc:  "Post detail page shows comments section",
		Run: func(ctx *Context) error {
			return steps(
				ctx.openWelcomePost,
				func() error { return ctx.visible(testID("post-comments")) },
			)
		},
	})
}
