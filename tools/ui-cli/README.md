# SubNode UI-CLI

A browser-automation CLI that proves UI changes actually work. Generates evidence bundles with screenshots, DOM snapshots, console logs, and network failures for every command run.

## Installation

```bash
# Install the Playwright driver and browser
go run github.com/mxschmitt/playwright-go/cmd/playwright@v0.6201.1 install chromium

# Build
go build -o ui-cli .

# Or run directly
go run .
```

## Commands

### `navigate`
Open a URL and capture evidence bundle.

```bash
./ui-cli navigate --url /login --viewport mobile
```

Outputs:
- `screenshots/navigate-<timestamp>/` with:
  - `screenshot.png` - Full page screenshot
  - `dom.html` - Rendered DOM
  - `console.json` - All console output
  - `network.json` - Failed requests only
  - `gates.json` - UX gate results

### `journey [name]`
Run test journeys.

```bash
# List available journeys
./ui-cli journey --list

# Run specific journeys
./ui-cli journey auth-login-page home-404

# Run all journeys
./ui-cli journey

# Filter by suite
./ui-cli journey --suite auth,core

# Filter by name
./ui-cli journey --grep "login"
```

Journeys need a running backend and frontend. They log in with
`SUBNODE_ADMIN_USERNAME` and `SUBNODE_ADMIN_PASSWORD` (default `admin`/`admin`,
the development account) and leave invites and accounts behind, so don't run them
against a real instance.

Each run makes hundreds of requests from one address. Start the backend with
`RATE_LIMIT_ENABLED=false`.

### `smoke`
Run all journeys in headless mode with `--ux-gates fail`.

```bash
./ui-cli smoke
```

### `screenshot`
Take screenshots across viewports and color schemes.

```bash
./ui-cli screenshot / --viewports desktop,mobile --schemes light,dark
```

### `interact`
Perform single browser interactions for poking.

```bash
./ui-cli interact click --selector "[data-testid=nav-login]"
./ui-cli interact fill testuser --url /login --selector "[data-testid=auth-username]"
./ui-cli interact press Enter --url /login --selector "[data-testid=auth-password]"
./ui-cli interact screenshot --url /node/welcome --selector "[data-testid=node-page-title]"
```

## Global Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--env` | `local` | Environment (local, preview) |
| `--base-url` | - | Override base URL |
| `--headless` | computed | Run headless (auto-detected) |
| `--screenshot-dir` | `./screenshots` | Bundle output directory |
| `--ux-gates` | `warn` | Gate mode: off, warn (report findings), fail (findings fail the journey) |
| `--viewport` | `desktop` | Viewport: desktop, tablet, mobile |
| `--color-scheme` | - | Color scheme: light, dark |

## UX Gates

Gates check that the page is working correctly, not just that assertions pass.

| Gate | Checks |
|------|--------|
| `pagestate` | Content marker present within timeout |
| `render` | CSS applied, fonts loaded, images loaded, no overflow |
| `console` | No page or console errors |
| `network` | No failed requests (except expected 404s) |
| `a11y` | At most one h1, heading levels, alt text, accessible names |

## Adding Journeys

```go
package journeys // in internal/journeys

func init() {
    Register(Journey{
        Name: "home-auth",
        Suite: "auth",
        Desc: "User can navigate from home to login",
        Run: func(ctx *Context) error {
            return steps(
                func() error { return ctx.Goto("/") },
                func() error { return ctx.click(testID("nav-login")) },
                func() error { return ctx.visible(testID("auth-login-form")) },
            )
        },
    })
}
```

## Running Against SubNode

```bash
# Start SubNode, each in its own terminal, from the repository root
RATE_LIMIT_ENABLED=false make dev-backend
make dev-frontend

# Run UI tests
cd tools/ui-cli
./ui-cli navigate --url /
./ui-cli journey --list
./ui-cli smoke
```

## Definition of Done

- [x] `go build ./...` passes
- [x] `go vet ./...` passes  
- [x] `gofmt -l .` is clean
- [x] `journey --list` prints all journeys
- [x] All commands work and write bundles
- [x] **All journeys pass** against a running backend, including the gate proofs
- [x] All journeys pass with `--ux-gates fail` (except gate proof journeys)
- [x] Gates proven to fire on broken page (§8)
- [x] README documents setup and commands
