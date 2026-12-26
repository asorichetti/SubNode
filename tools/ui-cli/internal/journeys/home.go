package journeys

func init() {
	Register(Journey{
		Name:  "home-pagestate",
		Suite: "core",
		Desc:  "Home page loads with content and proper styling",
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/") },
				func() error {
					return ctx.visible(testID("home-hero-title"), testID("home-hero-description"), testID("common-header"))
				},
			)
		},
	})

	Register(Journey{
		Name:  "home-nodes-list",
		Suite: "core",
		Desc:  "Home page links to the default Welcome node",
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/") },
				func() error { return ctx.click(testID("home-node-card") + ":has-text('Welcome')") },
				func() error { return ctx.path("/node/welcome") },
				func() error { return ctx.visible(testID("node-header")) },
			)
		},
	})

	Register(Journey{
		Name:  "home-404",
		Suite: "core",
		Desc:  "Unknown routes show 404 page",
		Run: func(ctx *Context) error {
			return steps(
				func() error { return ctx.Goto("/this-route-does-not-exist") },
				func() error { return ctx.visible(testID("common-not-found")) },
			)
		},
	})
}
