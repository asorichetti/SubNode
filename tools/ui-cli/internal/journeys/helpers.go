package journeys

import (
	"cmp"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

const waitMs = 5000

func testID(id string) string { return "[data-testid=" + id + "]" }

// visible waits until the first match for each selector is on screen.
func (c *Context) visible(selectors ...string) error {
	for _, selector := range selectors {
		if err := waitVisible(c.Page.Locator(selector).First()); err != nil {
			return fmt.Errorf("%s is not visible: %w", selector, err)
		}
	}
	return nil
}

// text waits until the text is on screen.
func (c *Context) text(text string) error {
	if err := waitVisible(c.Page.GetByText(text).First()); err != nil {
		return fmt.Errorf("text %q is not visible: %w", text, err)
	}
	return nil
}

func waitVisible(l playwright.Locator) error {
	return l.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateVisible, Timeout: playwright.Float(waitMs)})
}

func (c *Context) click(selector string) error {
	if err := c.Page.Locator(selector).First().Click(playwright.LocatorClickOptions{Timeout: playwright.Float(waitMs)}); err != nil {
		return fmt.Errorf("click %s: %w", selector, err)
	}
	return nil
}

func (c *Context) fill(id, value string) error {
	if err := c.Page.Locator(testID(id)).Fill(value, playwright.LocatorFillOptions{Timeout: playwright.Float(waitMs)}); err != nil {
		return fmt.Errorf("fill %s: %w", id, err)
	}
	return nil
}

// path waits until the browser is at the given path.
func (c *Context) path(want string) error {
	var got string
	for deadline := time.Now().Add(waitMs * time.Millisecond); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if got = strings.TrimPrefix(c.Page.URL(), c.BaseURL); got == want {
			return nil
		}
	}
	return fmt.Errorf("at %q, want %q", got, want)
}

// login signs in as the admin from SUBNODE_ADMIN_USERNAME and
// SUBNODE_ADMIN_PASSWORD, or the development default.
func (c *Context) login() error {
	return steps(
		func() error { return c.Goto("/login") },
		c.submitLogin,
	)
}

// submitLogin signs in on the login page that is already open.
func (c *Context) submitLogin() error {
	return steps(
		func() error { return c.fill("auth-username", cmp.Or(os.Getenv("SUBNODE_ADMIN_USERNAME"), "admin")) },
		func() error { return c.fill("auth-password", cmp.Or(os.Getenv("SUBNODE_ADMIN_PASSWORD"), "admin")) },
		func() error { return c.click(testID("auth-submit")) },
		func() error { return c.visible(testID("nav-logout")) },
	)
}

// createInvite creates an invite from the dashboard and returns its code.
func (c *Context) createInvite() (string, error) {
	const created = "Invite code created: "
	err := steps(
		func() error { return c.click(testID("nav-dashboard")) },
		func() error { return c.click("button:has-text('New Invite')") },
		func() error { return c.click("button:has-text('Generate Invite Code')") },
		func() error { return c.text(created) },
	)
	if err != nil {
		return "", err
	}
	toast, err := c.Page.GetByText(created).First().InnerText()
	if err != nil {
		return "", err
	}
	code := strings.TrimPrefix(toast, created)
	return code, c.visible(inviteRow(code))
}

func inviteRow(code string) string { return "code:text-is('" + code + "')" }

const welcomePost = "[data-testid=node-posts-list] a:has-text('Welcome to SubNode!')"

// findWelcomePost loads more posts until the oldest one is on the page. Earlier
// runs may have added many.
func (c *Context) findWelcomePost() error {
	if err := c.visible(testID("node-posts-list")); err != nil {
		return err
	}
	for {
		if found, err := c.Page.Locator(welcomePost).Count(); err != nil || found > 0 {
			return err
		}
		posts := c.Page.Locator(testID("node-posts-list") + " a")
		before, err := posts.Count()
		if err != nil {
			return err
		}
		if err := c.click(testID("node-load-more")); err != nil {
			return fmt.Errorf("the welcome post isn't listed: %w", err)
		}
		if err := waitVisible(posts.Nth(before)); err != nil {
			return fmt.Errorf("no more posts were loaded: %w", err)
		}
	}
}

// openWelcomePost opens the post that every new instance starts with.
func (c *Context) openWelcomePost() error {
	return steps(
		func() error { return c.Goto("/node/welcome") },
		c.findWelcomePost,
		func() error { return c.click(welcomePost) },
		func() error { return c.visible(testID("post-article")) },
	)
}

func steps(fns ...func() error) error {
	for _, fn := range fns {
		if err := fn(); err != nil {
			return err
		}
	}
	return nil
}
