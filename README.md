# gohtmxelm

`gohtmxelm` is a Go-first integration kit for server-owned, real-time
hypermedia apps. It helps existing Go applications combine HTMX, Datastar, Elm
islands, immediate-mode canvas islands, and Server-Sent Events without letting
multiple browser runtimes fight over the same DOM.

It is not a web framework. It does not own your router, database, templates,
auth, validation, i18n policy, deployment platform, or application structure.
The package provides reusable bridge pieces: SSE response helpers, Datastar
patch helpers, HTMX response helpers, Elm island HTML conventions,
immediate-mode canvas conventions, and embedded browser runtimes.

Use the pieces you need. A small app can use only `Stream` and `Broadcaster`.
An admin workflow might use HTMX plus server-rendered interactions. A richer
screen can add Datastar signals, one Elm island, or one IMUI canvas without
turning the whole app into a single-page application.

## What It Is For

`gohtmxelm` is a good fit when:

- You want Go to remain the source of truth for durable state and validation.
- You want server-rendered HTML for most workflows, with real-time updates over
  SSE.
- You need a few richer islands without adopting a full frontend framework.
- You care about explicit ownership boundaries between HTMX, Datastar, Elm, and
  canvas tooling.
- You want reconnect-and-rehydrate semantics instead of pretending every SSE
  event is guaranteed to arrive.

It is probably not the right fit when:

- You want a batteries-included framework with routing, ORM, migrations, auth,
  sessions, and component libraries.
- Your product is already a deeply client-routed React/Vue/Svelte SPA.
- You need bidirectional low-latency transport for every interaction; WebSocket
  frameworks may be a better starting point.
- Your team does not want to carry any custom browser runtime code.

## Pick A Starting Point

You do not need to adopt every layer.

| Need | Start with |
| --- | --- |
| Push Go-owned snapshots to browsers | `Stream`, `Broadcaster`, `Serve` |
| Return server-rendered fragments from normal requests | HTMX helpers and your templates |
| Push small DOM/signal changes over SSE | Datastar patch helpers |
| Mount a typed local state machine | `ElmIsland` and `BrowserScript` |
| Open dialogs, menus, pickers, drawers, or toasts | `InteractionScript` and `InteractionRoot` |
| Build a canvas-heavy tool or simulator | `CanvasIsland` and `IMUIScript` |

## Install

```sh
go get github.com/nkhine/gohtmxelm
go install github.com/nkhine/gohtmxelm/cmd/gohtmxelm@latest
```

Check local tooling:

```sh
gohtmxelm doctor
```

## Scaffold a project

`gohtmxelm init` generates a complete, runnable example — a server-owned counter
pushed to an Elm island over SSE — and wires up the toolchain for you.

```sh
# New project: scaffold + build into ./myapp, then run
gohtmxelm init myapp
cd myapp && make dev            # http://localhost:8080

# SSE-only, no Elm and no build step (runs with `go run .`)
gohtmxelm init myapp --minimal
```

Run it inside a directory that **already has a `go.mod`** and `init` instead drops
a self-contained, mountable `gohtmxelmkit/` package and prints the exact snippet
to wire it into your existing chi router — it never touches your `main.go`:

```sh
cd my-existing-app
gohtmxelm init
# then: kit := gohtmxelmkit.New("/counter"); kit.Mount(r)
```

Flags: `--module <path>` (module path for a new project), `--minimal`,
`--no-build` (write files only), `--force` (overwrite). After upgrading the
library, re-sync the Elm contract with `gohtmxelm vendor-elm`.

### Optional: deploy scaffolding

Add a streaming-correct container setup and CI with `--deploy` at init time, or
`gohtmxelm deploy` on an existing scaffold:

```sh
gohtmxelm init myapp --deploy     # scaffold + Dockerfile + CI
gohtmxelm deploy                  # add it to an app you already scaffolded
```

This writes a multi-stage `Dockerfile` (distroless, non-root), `.dockerignore`,
`docker-compose.yml`, a GitHub Actions workflow that builds, tests, and pushes
the image to **GitHub Container Registry** (`ghcr.io/<owner>/<repo>`) using the
built-in `GITHUB_TOKEN`, and a `DEPLOY.md` covering the SSE-specific gotchas
(disable proxy response buffering, long idle timeouts, prefer HTTP/2). It is
template-only — it never runs a deploy or handles credentials.

## Use In A Go App

Mount the embedded browser runtime:

```go
import "github.com/nkhine/gohtmxelm"

kit := gohtmxelm.New(gohtmxelm.Options{
	AssetPath: "/gohtmxelm",
	Sources: []gohtmxelm.Source{
		{URL: "/api/events", Events: []string{"store-hydrate", "store-change"}},
	},
})

mux.Handle("/gohtmxelm/", http.StripPrefix("/gohtmxelm/", kit.Assets()))
```

Render the broker script on pages that mount Elm islands:

```go
template.HTML(kit.BrowserScript())
```

Render the interaction runtime on pages that open server-rendered dialogs,
pickers, menus, drawers, or transient toasts:

```go
template.HTML(kit.InteractionScript())
template.HTML(gohtmxelm.InteractionRoot(""))
```

Open a server-rendered interaction fragment with normal HTML attributes:

```html
<button
  data-gohtmxelm-open="/api/interactions/confirm"
  data-gohtmxelm-status="#delete-result">
  Delete item
</button>
<span id="delete-result">awaiting click</span>
```

Render the IMUI runtime on pages that mount immediate-mode canvas tooling
surfaces. IMUI is the library's answer for UI that needs a fast redraw loop
rather than DOM ownership: graph editors, timelines, simulation views, topology
diagrams, construction tools, drawing previews, and other high-frequency
surfaces where replacing HTML fragments would be the wrong unit of work.

```go
template.HTML(kit.IMUIScript())
html, err := gohtmxelm.CanvasIsland("lattice", "LatticeTool", map[string]any{
	"snap": true,
}, gohtmxelm.CanvasOptions{
	CommandURL: "/api/lattice/commands",
	Events:     []string{"lattice-snapshot"},
	Label:      "Lattice construction canvas",
})
```

The browser resolves `LatticeTool` from
`window.GoHTMXElmIMUI.register("LatticeTool", module)`. The runtime handles
canvas lifecycle, resizing, pointer/keyboard input, redraw scheduling, SSE event
delivery, and command posting; the module owns drawing and local tool state.
This keeps the same library philosophy intact: the browser can respond
immediately to pointer movement, hover, pan, zoom, drag, or keyboard input, but
durable domain changes still flow through Go, are validated once, and return to
every surface as SSE snapshots or patches.

Register the browser-side module with the lifecycle hooks the runtime calls:

```js
window.GoHTMXElmIMUI.register("LatticeTool", {
  init(api, props) {
    return {
      snapshot: null,
      hover: null,
      drag: null,
      viewport: { x: 0, y: 0, scale: 1 },
      snap: props.snap === true,
    }
  },

  event(model, event, api) {
    if (event.name !== "lattice-snapshot") return
    model.snapshot = event.data
    api.invalidate()
  },

  input(model, input, api) {
    if (input.type === "pointermove") {
      model.hover = input.position
      api.invalidate()
    }
    if (input.type === "pointerdown") {
      model.drag = { from: input.position, to: input.position }
      api.invalidate()
    }
    if (input.type === "pointerup" && model.drag) {
      api.command({ type: "add-cover", from: model.drag.from, to: input.position })
      model.drag = null
      api.invalidate()
    }
  },

  draw(model, api) {
    const { ctx, canvas, dpr } = api
    const width = canvas.width / dpr
    const height = canvas.height / dpr
    ctx.clearRect(0, 0, width, height)

    // Draw the authoritative snapshot plus ephemeral hover/drag previews.
  },
})
```

Commands are posted as JSON to the island's `CommandURL`:

```json
{
  "islandId": "lattice",
  "command": {
    "type": "add-cover",
    "from": { "x": 100, "y": 80 },
    "to": { "x": 180, "y": 120 }
  }
}
```

The user-facing result is a canvas tool that feels local while remaining
server-coordinated. A drag preview can update at animation-frame speed, the Go
handler can reject invalid commands, and HTMX, Datastar, Elm, and other IMUI
islands can all converge on the accepted state.

Render an Elm island mount point:

```go
html, err := gohtmxelm.ElmIsland("counter", "Counter", map[string]any{
	"initial": 0,
})
```

The browser broker looks `Counter` up on `window.Elm` by name and hydrates it
with the JSON-encoded props. To build the island, vendor the canonical
`BrokerPort` contract into your Elm source directory and `import BrokerPort`:

```go
// e.g. a go:generate step or small build helper
os.WriteFile("elm/BrokerPort.elm", []byte(gohtmxelm.ElmBrokerPort()), 0o644)
```

`BrokerPort.elm` is the Elm peer of the wire contract — it stamps and validates
the same `ProtocolVersion` as `Envelope` (Go) and the broker runtime
(JavaScript), and a test in the package fails if the three drift. Re-vendoring
after a library upgrade is how you stay in sync. Each island is a normal
`Browser.element` that subscribes to `brokerIn`, classifies envelopes with
`decode`, and sends with `ready` / `sendStateSet` / `sendMessage` /
`sendHtmxSwap`.

Pass locale metadata and a scoped message bundle into an island without making
the library own your translation system:

```go
locale := gohtmxelm.LocalePropsFrom("en-GB", "Europe/London", "GBP", translator,
	"common.save",
	"counter.title",
)
props, err := gohtmxelm.LocalizedProps(map[string]any{"initial": 0}, locale)
if err != nil {
	// base props must encode as a JSON object
}
html, err := gohtmxelm.ElmIsland("counter", "Counter", props)
```

`gohtmxelm` only defines the transport convention:

```json
{
  "locale": "en-GB",
  "timezone": "Europe/London",
  "currency": "GBP",
  "messages": {
    "common.save": "Save"
  }
}
```

The host application still owns locale resolution, supported locales, catalogue
loading, fallback rules, interpolation, pluralisation, persistence, and
date/money formatting.

Stream Server-Sent Events from a handler. A `Stream` bundles the
`ResponseWriter`, its flusher, and the request context, and flushes on every
write. Pair it with a `Broadcaster[T]` and `Serve` runs the whole
subscribe → hydrate → fan-out loop:

```go
func handler(w http.ResponseWriter, r *http.Request) {
	stream, err := gohtmxelm.NewStream(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	gohtmxelm.Serve(stream, store.Events(),
		func(s *gohtmxelm.Stream) error { return s.Send("store-hydrate", store.Snapshot()) },
		func(s *gohtmxelm.Stream, e store.Event) error { return s.Send("store-change", e) },
	)
}
```

Each write method has a direct form too — `s.Send(event, data)`,
`s.PatchElements(html)`, `s.PatchSignals(data)`, `s.Ping()` — and the lower-level
`PrepareSSE` / `WriteSSE` / `WriteDatastarPatch*` functions remain available.

## Architecture

The intended ownership model is:

| Layer | Owns |
| --- | --- |
| Go | durable state, validation, commands, SSE fan-out |
| HTMX | server-rendered request/response fragments |
| Datastar | declarative local signals and server-pushed DOM/signal patches |
| Elm | typed client-side islands and local state machines |
| IMUI | canvas drawing, viewport state, pointer/keyboard state, drag previews |

Keep the DOM ownership boundaries physical:

- HTMX should not swap inside an Elm root.
- Datastar should not patch inside an Elm root.
- Elm should not render inside a Datastar-owned region.
- IMUI should own one canvas root and should not ask DOM patchers to redraw
  inside it.
- Go is the convergence point for shared state.

## Tradeoffs

This library chooses explicit composition over a single full-stack runtime.

What you gain:

- Go keeps durable state, validation, and fan-out in one place.
- Most UI can stay server-rendered HTML.
- Richer surfaces can be added as bounded islands instead of a full SPA rewrite.
- SSE reconnect-and-rehydrate is treated as part of the contract.
- The demo and tests exercise the same convergence model the package exposes.

What you still own:

- Routing, persistence, auth, sessions, authorization, and validation policy.
- Template/component organization in your application.
- Localization catalogues, fallback rules, and formatting policy.
- Deployment details for long-lived SSE streams, including proxy buffering and
  idle timeouts.
- Accessibility and fallback UI for canvas-heavy or highly dynamic surfaces.

What to watch:

- Do not mix ownership inside the same DOM region.
- Do not assume every SSE event is delivered; publish idempotent snapshots or
  rehydrate on reconnect.
- Do not add Elm or IMUI just because they exist. Use them when a screen needs a
  typed local state machine or a canvas frame loop.
- Keep custom browser modules small and bounded; shared business rules belong
  in Go.

## Repository Layout

```text
.                       public importable Go package (module root)
elm/BrokerPort.elm      canonical Elm-side wire contract (embedded; vendor via ElmBrokerPort)
runtime/                embedded browser broker, interaction, and IMUI runtimes
internal/simnet/        deterministic simulation harness (internal testing aid)
cmd/gohtmxelm/          CLI for init and doctor workflows
demo/internal/dynamo/   in-memory DynamoDB-style table (no external service)

demo/                   reference app users can copy from
demo/main.go            demo server and routes
demo/elm/               demo Elm islands and elm.json (also sources ../elm/BrokerPort.elm)
demo/static/            demo browser assets
demo/internal/store/    demo state store
demo/internal/simviz/   drives simnet live for the contract simulator card
demo/internal/ui/       demo templ shell/page composition
demo/internal/ui/components/
                        demo templ components

docs/                   architecture notes and deeper rationale
```

## Reference Demo

The `demo/` directory is a complete reference implementation that shows the
library pattern in a real Go app. It includes:

- a shared message workbench using HTMX, Datastar, Elm, Go, and SSE
- a server-owned stopwatch using HTMX controls, Datastar live patches, and Elm
  lap analytics
- a bank-statement view: an Elm range picker filters Go-owned transfers while
  HTMX renders the table and Datastar pushes the summary
- a **Seed** card that fakes account transfers (the
  demo treasury transfer-row model, with
  [gofakeit](https://github.com/brianvoe/gofakeit) counterparty names) into the
  statement's **in-memory DynamoDB-style table** (`demo/internal/dynamo`, no
  Docker/AWS). Submitting the form writes the rows and broadcasts the change, so
  the statement's HTMX table, Datastar summary, and Elm picker all update — the
  statement data is generated at runtime, not hard-coded.
- a **Localization boundary** card with a demo-owned TOML-style catalogue and
  locale registry. Changing the language uses HTMX to re-render server copy,
  Datastar to bind localized date/money signals, and Elm island flags built via
  `gohtmxelm.LocalizedProps`. The example intentionally keeps catalogue and
  formatting policy in `demo/internal/localize`, not in the reusable package.
- an **Edge Datastar SSE** card that opens same-origin
  `/api/edge-datastar/stream`, loops a visual browser-to-edge-to-Lambda trace,
  and proves Datastar applies `datastar-patch-signals` and
  `datastar-patch-elements` frames and re-binds signal/click handlers inside a
  morphed element. The same handler is wrapped by a Go Lambda
  response-streaming entrypoint and a floci/Pulumi local API Gateway stack under
  `infra/`.
- a **Local SSO login** card that runs a complete local browser redirect flow:
  `/api/sso/start` sets state, a fixture identity-provider form issues a
  one-use code after approval, `/api/sso/callback` validates state and writes an HttpOnly
  session cookie, and HTMX rehydrates the signed-in claims panel. Successful
  login/logout also drives a demo-wide auth presence signal: every card header
  shows red logged-out, green online, or orange idle, while the SSO card renders
  the same state through HTMX, Datastar signal patches, and an Elm island.
- a **Contract simulator** that runs the `simnet` harness live: it replays a
  deterministic run over the library's own `Broadcaster` and visualises the full
  request path (Go → Broadcaster → SSE → `bridge.js` → Elm/HTMX/Datastar) under
  an adversarial network — dropping, delaying, and partitioning SSE while the
  convergence invariant holds (or, with recovery off, fails reproducibly). See
  [Testing the pattern](#testing-the-pattern).
- a **Five-way lattice** card where Go, HTMX, Datastar, Elm, and IMUI all post
  the same command shape. The IMUI canvas owns immediate drawing, hover, and
  keyboard/pointer input; Go validates lattice commands and broadcasts the
  canonical snapshot back to every surface.
- local Elm source under `demo/elm`
- demo-only browser assets under `demo/static`

Run it:

```sh
make dev
```

`make dev` and `make watch` only build local browser/server assets and run the
Go demo app. They do not start floci, Pulumi, API Gateway, or Lambda resources.
Use `make edge-infra-up` only when you want the local AWS edge stack.

By default the dev server runs over HTTP/2 with a self-signed localhost
certificate (`https://localhost:8091`). HTTP/2 multiplexes every SSE stream and
request over a single connection, which matters on the `/` gallery page: it
opens one SSE stream per card plus the broker stream, and over plain HTTP/1.1
that hits the browser's ~6-connections-per-host limit and starves htmx requests
(e.g. the SSO logout POST hangs). Your browser will warn once about the
self-signed cert — accept it for the session. To fall back to plain HTTP, pass
`TLS=0` (e.g. `make watch TLS=0`).

Run with rebuild/restart while editing Go, templ, Elm, or browser assets:

```sh
make watch
```

`make watch` uses [Air](https://github.com/air-verse/air):

```sh
go install github.com/air-verse/air@latest
```

Routes:

```text
/                   all demo examples
/examples/message   message workbench only
/examples/stopwatch stopwatch only
/examples/statement bank-statement view only
/examples/seed      seed transfers only
/examples/localization i18n/l10n boundary only
/examples/edge-datastar Datastar SSE through the edge only
/examples/sso-local local SSO redirect/session demo only
/examples/simulator contract simulator only
/examples/confirm-dialog and other interaction examples
```

Run the local floci/API Gateway Lambda streaming stack:

```sh
make edge-infra-up
make edge-infra-output
```

See [Datastar over SSE through the edge](./docs/11-edge-sse.md) for the
Starbase `/api/*` origin wiring, SigV4 direct-call requirement, and Lambda
response streaming notes.

The local SSO simulator is built into `make dev`; it does not require floci or
Alcove. See [Local SSO login simulator](./docs/12-local-sso.md).

The Makefile copies Datastar from:

```sh
/Users/nkhine/go/src/github.com/starfederation/datastar/bundles/datastar.js
```

Override that path if needed:

```sh
make dev DATASTAR_SRC=/path/to/datastar/bundles/datastar.js
```

## Reusable proof package

CI runs this project's tests and separately verifies the published
[Conditional snapshot convergence 0.1.0 knowledge package](https://github.com/abakuc/unimatrix/tree/76cad7b8f96f706ccc281fbb5ca9e1757cea9b31/knowledge/snapshot-convergence).
Its [Lean statements and proofs](https://github.com/abakuc/unimatrix/blob/76cad7b8f96f706ccc281fbb5ca9e1757cea9b31/knowledge/snapshot-convergence/Snapshot.lean)
and [Allium specification](https://github.com/abakuc/unimatrix/blob/76cad7b8f96f706ccc281fbb5ca9e1757cea9b31/knowledge/snapshot-convergence/snapshot.allium)
are reusable knowledge, maintained separately from Unimatrix's implementation examples.
The [immutable release](https://github.com/abakuc/unimatrix/releases/tag/knowledge-snapshot-convergence-v0.1.0)
contains the portable proof bundle and expected verification request.

The theorem assumes delivery or rehydration of the current snapshot, bounded
versions and consistent payloads at the current version. It does not prove delivery
will occur. No formal correspondence between this project's Go/browser implementation
and that model has been established. Passing project tests and replaying the generic
proof are distinct results, not a combined proof of application convergence.
Unimatrix's separate finite Bend admission model qualifies assumption guards; it
is not a Bend proof of this project.

Original evidence stays in this repository's Actions runs. The
[verification tracking issue](https://github.com/nkhine/gohtmxelm/issues/15) links
the current default-branch report; artifacts have a 30-day retention period.
No proof implementation is copied into this project.

## Testing the pattern

The contract this library makes is **convergence**: after writes stop and the
network settles, every surface presents the same state Go owns. That guarantee
is non-trivial because `Broadcaster` is intentionally **lossy** — `Publish`
skips any subscriber whose buffer is full and never blocks, so a delivered
stream alone cannot keep surfaces in sync. Convergence depends on
**reconnect-and-rehydrate** (and/or idempotent snapshot events): a surface that
misses an event reconnects and `Serve` re-sends the current snapshot.

Two layers verify this, holding the model and the implementation to the **same
invariants** (`simnet.CheckConvergence` / `simnet.CheckMonotonic`):

- **`simnet`** — a self-contained, dependency-free deterministic simulation
  kernel (PADST in spirit: single-threaded, seed-reproducible, invariant-checked
  after every step). It models the broadcast→SSE→converge contract under a fault
  profile (drop / delay / duplicate / reorder / partition) for both snapshot and
  delta event semantics, and proves convergence holds with resync and diverges
  without it. A failing run is reproducible from its `Seed`.
- **Real-code tests** — `broadcaster_synctest_test.go` and
  `serve_contract_test.go` drive the shipped `Broadcaster` / `Stream` /
  `Serve` with Go's `testing/synctest` and `httptest`, asserting the same
  invariants against the actual goroutines and SSE wire.

```sh
go test ./... -race          # both layers
go test ./internal/simnet/   # the contract model only
PLAYWRIGHT_BASE_URL=https://localhost:8091 make test-browser
```

The **Contract simulator** card (`/examples/simulator`) runs the `simnet`
harness live and visualises it. It auto-loops new seeds, but you can drive it:
play/pause/step, change fault intensity, flip snapshot⇄delta, and **break it**
(turn resync off) to watch divergence. Each completed run is recorded in a
ledger with deterministic metrics (faults weathered, max lag); **violations are
persisted to `sim-violations.jsonl`** (override with `SIM_LOG=...`), reloaded on
startup, and **replayable** by seed straight from the ledger. See
[docs/09 — Testing the contract](./docs/09-testing-the-contract.md).

## CSP Note

Datastar v1.0.2 compiles declarative expressions such as `data-signals`,
`data-text`, and `@post(...)` in the browser. If you use those expressions,
your CSP needs to allow that evaluation path. The reference demo currently uses
`script-src 'self' 'unsafe-eval'` for this reason.

## Stability

The exported Go API of `github.com/nkhine/gohtmxelm` follows semantic
versioning — additive within a major version, breaking changes only on a major
bump. The on-the-wire broker format is versioned separately by `ProtocolVersion`.
The `gohtmxelm` CLI and everything under `internal/` (including the `simnet`
harness) carry no compatibility promise. Full policy: [STABILITY.md](./STABILITY.md).

## License

[MIT](./LICENSE) © Norman Khine.
