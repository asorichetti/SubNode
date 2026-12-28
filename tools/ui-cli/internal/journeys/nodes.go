package journeys

import (
	"errors"
	"net/http"
)

func init() {
	Register(Journey{
		Name:  "node-page",
		Suite: "nodes",
		Desc:  "Node page renders with title, description, and rules",
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/node/welcome") },
				func() error {
					return ctx.visible(testID("node-header"), testID("node-page-title")+":text-is('Welcome')")
				},
				func() error { return ctx.text("This is your first node.") },
				func() error { return ctx.text("Be kind") },
			)
		},
	})

	Register(Journey{
		Name:  "node-posts-list",
		Suite: "nodes",
		Desc:  "Node shows its posts",
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/node/welcome") },
				ctx.findWelcomePost,
			)
		},
	})

	Register(Journey{
		Name:  "node-post-detail",
		Suite: "nodes",
		Desc:  "Post detail page shows title, body, author",
		Run: func(ctx *Context) error {
			return steps(
				ctx.openWelcomePost,
				func() error { return ctx.visible(testID("post-title") + ":text-is('Welcome to SubNode!')") },
				func() error { return ctx.text("This is your first post.") },
				func() error { return ctx.text("Posted by") },
			)
		},
	})

	Register(Journey{
		Name:         "node-post-missing",
		Suite:        "nodes",
		Desc:         "A post that doesn't exist shows not found",
		ExpectStatus: []int{http.StatusNotFound},
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/post/nonexistent-id") },
				func() error { return ctx.visible(testID("common-not-found")) },
			)
		},
	})

	Register(Journey{
		Name:         "node-malformed-link",
		Suite:        "nodes",
		Desc:         "Links with special characters show not found",
		ExpectStatus: []int{http.StatusNotFound},
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/node/%3F") },
				func() error { return ctx.visible(testID("common-not-found")) },
				func() error { return ctx.Goto("/node/welcome%3Fx") },
				func() error { return ctx.visible(testID("common-not-found")) },
			)
		},
	})

	Register(Journey{
		Name:  "node-back-navigation",
		Suite: "nodes",
		Desc:  "Back link on the node page returns home",
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/node/welcome") },
				func() error { return ctx.click(testID("node-back-home")) },
				func() error { return ctx.path("/") },
				func() error { return ctx.visible(testID("home-hero-title")) },
			)
		},
	})

	Register(Journey{
		Name:  "node-responsive",
		Suite: "nodes",
		Desc:  "Node page fits a mobile viewport",
		Run: func(ctx *Context) error {
			if err := ctx.Page.SetViewportSize(390, 844); err != nil {
				return err
			}
			if err := ctx.Goto("/node/welcome"); err != nil {
				return err
			}
			if err := ctx.visible(testID("node-posts-list")); err != nil {
				return err
			}
			overflow, err := ctx.Page.Evaluate(`() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1`)
			if err != nil {
				return err
			}
			if overflow != false {
				return errors.New("the page is wider than the screen")
			}
			return nil
		},
	})
}
