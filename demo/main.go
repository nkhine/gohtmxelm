package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/nkhine/gohtmxelm"
	"github.com/nkhine/gohtmxelm/demo/internal/butterfly"
	"github.com/nkhine/gohtmxelm/demo/internal/canyon"
	"github.com/nkhine/gohtmxelm/demo/internal/gridwars"
	"github.com/nkhine/gohtmxelm/demo/internal/invaders"
	"github.com/nkhine/gohtmxelm/demo/internal/lattice"
	"github.com/nkhine/gohtmxelm/demo/internal/localize"
	"github.com/nkhine/gohtmxelm/demo/internal/localsso"
	"github.com/nkhine/gohtmxelm/demo/internal/presence"
	"github.com/nkhine/gohtmxelm/demo/internal/simviz"
	"github.com/nkhine/gohtmxelm/demo/internal/statement"
	"github.com/nkhine/gohtmxelm/demo/internal/stopwatch"
	"github.com/nkhine/gohtmxelm/demo/internal/store"
	"github.com/nkhine/gohtmxelm/demo/internal/ui"
	"github.com/nkhine/gohtmxelm/demo/internal/ui/components"
	"github.com/nkhine/gohtmxelm/internal/edgedatastar"
	"github.com/nkhine/gohtmxelm/internal/simnet"
)

type exampleRoute struct {
	Slug        string
	Title       string
	Description string
	NeedsBroker bool
	Render      func(stopwatch.Snapshot) templ.Component
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	kv := store.New()
	kv.Set("greeting", "hello world")
	kv.Set("status", "running")

	// Shared lifecycle context: cancels on SIGINT/SIGTERM and stops the
	// stopwatch tick goroutine cleanly alongside the HTTP server.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sw := stopwatch.New()
	go sw.Run(ctx)

	lat := lattice.New()
	bfly := butterfly.New(time.Now)
	inv := invaders.New(time.Now, invadersScorePath())
	go inv.Run(ctx.Done())
	grid := gridwars.New(time.Now)
	go grid.Run(ctx.Done())
	cany := canyon.New()
	go cany.Run(ctx.Done())
	stmt := statement.New(time.Now)
	locales := localize.MustStore()
	sso := localsso.New()
	authPresence := presence.New(20 * time.Second)
	sso.OnLogin = func(claims localsso.Claims) { authPresence.Online(claims.Email) }
	sso.OnLogout = authPresence.Logout

	// The simulator card runs the simnet contract harness live: a deterministic
	// run is recorded, then replayed frame-by-frame over the library's own
	// broadcaster. One goroutine drives playback, stopped on shutdown.
	sim := simviz.New()
	// Persist violations to a JSONL file so a failure survives the auto-loop and
	// the seed can reproduce it for a fix. Best-effort: disabled if unopenable.
	simLogPath := os.Getenv("SIM_LOG")
	if simLogPath == "" {
		simLogPath = "sim-violations.jsonl"
	}
	// Reload previously persisted failures into the ledger so they are never
	// lost across restarts.
	if data, err := os.ReadFile(simLogPath); err == nil && len(data) > 0 {
		var hist []simviz.RunResult
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var rr simviz.RunResult
			if json.Unmarshal([]byte(line), &rr) == nil {
				hist = append(hist, rr)
			}
		}
		if len(hist) > 0 {
			sim.LoadHistory(hist)
			logger.Info("reloaded simulator history", "runs", len(hist))
		}
	}
	if f, err := os.OpenFile(simLogPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		defer f.Close()
		enc := json.NewEncoder(f)
		sim.SetOnComplete(func(rr simviz.RunResult) { _ = enc.Encode(rr) })
		logger.Info("simulator violation log", "path", simLogPath)
	} else {
		logger.Warn("simulator violation log disabled", "error", err)
	}
	go sim.Run(ctx)

	exampleRoutes := []exampleRoute{
		{
			Slug:        "message",
			Title:       "Shared message workbench",
			Description: "HTMX, Datastar, Elm, and Go update one shared key.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.MessageWorkbench()
			},
		},
		{
			Slug:        "stopwatch",
			Title:       "Hello stopwatch",
			Description: "HTMX controls a Go timer while Datastar and Elm respond to SSE.",
			Render: func(snap stopwatch.Snapshot) templ.Component {
				return components.StopwatchExample(snap.Running, snap.CanLap())
			},
		},
		{
			Slug:        "statement",
			Title:       "Account statement",
			Description: "Elm range picker filters Go-owned transfers; HTMX + Datastar render.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.StatementExample()
			},
		},
		{
			Slug:        "seed",
			Title:       "Seed transfers",
			Description: "Fake transfers into the statement's in-memory DynamoDB table.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.SeedExample()
			},
		},
		{
			Slug:        "localization",
			Title:       "Localization boundary",
			Description: "HTMX swaps copy while Datastar and Elm receive locale props.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.LocalizationExample(components.BuildLocalizationVM(locales, "en-GB"))
			},
		},
		{
			Slug:        "edge-datastar",
			Title:       "Edge Datastar SSE",
			Description: "Datastar patches over same-origin /api/* through the edge.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.EdgeDatastarExample()
			},
		},
		{
			Slug:        "sso-local",
			Title:       "Local SSO login",
			Description: "Browser redirect, local IdP, callback, and session cookie.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.LocalSSOExample()
			},
		},
		{
			Slug:        "simulator",
			Title:       "Contract simulator",
			Description: "Watch simnet drop, delay & partition SSE while invariants hold.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.SimulatorExample()
			},
		},
		{
			Slug:        "fiveway",
			Title:       "Five-way lattice",
			Description: "Go, HTMX, Datastar, Elm, and IMUI command one lattice.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.FiveWayExample(lat.Snapshot())
			},
		},
		{
			Slug:        "butterfly",
			Title:       "Origami butterfly",
			Description: "HTMX, Datastar, Elm, and IMUI drive one animated canvas.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.ButterflyExample(bfly.Snapshot())
			},
		},
		{
			Slug:        "invaders",
			Title:       "Space invaders arcade",
			Description: "Go-scored arcade game with IMUI, HTMX, Datastar, Elm, and a persisted league table.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.InvadersExample(inv.Snapshot())
			},
		},
		{
			Slug:        "gridwars",
			Title:       "Grid wars",
			Description: "A Go-owned wave survival shooter rendered through IMUI.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.GridWarsExample(grid.Snapshot())
			},
		},
		{
			Slug:        "canyon-defense",
			Title:       "Canyon defense",
			Description: "Tower defense with maps, difficulty, coins, upgrades, and IMUI placement.",
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.CanyonDefenseExample(cany.Snapshot())
			},
		},
	}
	for _, spec := range components.InteractionExampleSpecs() {
		spec := spec
		exampleRoutes = append(exampleRoutes, exampleRoute{
			Slug:        spec.Slug,
			Title:       spec.Title,
			Description: spec.Description,
			NeedsBroker: false,
			Render: func(stopwatch.Snapshot) templ.Component {
				return components.InteractionExamplePage(spec)
			},
		})
	}
	for i := range exampleRoutes {
		if !isInteractionSlug(exampleRoutes[i].Slug) {
			exampleRoutes[i].NeedsBroker = true
		}
	}
	exampleNav := navItems(exampleRoutes)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8091"
	}
	addr := ":" + port

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("demo/static"))))
	// The reusable broker runtime is served straight from the package's
	// embedded assets — the demo runs the exact code it ships.
	r.Handle("/gohtmxelm/*", http.StripPrefix("/gohtmxelm/", gohtmxelm.Assets()))

	// Quiet the browser's automatic favicon request so it doesn't surface as a
	// 404 in the console.
	r.Get("/favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		snap := sw.Snapshot()
		if err := ui.IndexPage(exampleNav, snap.Running, snap.CanLap(), components.BuildLocalizationVM(locales, "en-GB")).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	r.Get("/examples/{slug}", func(w http.ResponseWriter, r *http.Request) {
		slug := chi.URLParam(r, "slug")
		example, ok := findExample(exampleRoutes, slug)
		if !ok {
			http.NotFound(w, r)
			return
		}
		if err := ui.ExamplePage(exampleNav, slug, example.Title, example.Render(sw.Snapshot()), example.NeedsBroker).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	r.Get("/message", func(w http.ResponseWriter, r *http.Request) {
		if err := ui.ServerMessage("Hello from Go via HTMX").Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	// Store fragment rendered by HTMX on load and on every store-refresh trigger.
	r.Get("/api/store/fragment", func(w http.ResponseWriter, r *http.Request) {
		if err := ui.StoreEntries(kv.Entries()).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	// Datastar owns its own DOM island. The browser opens this stream with
	// data-init="@get(...)" and applies datastar-patch-elements events directly.
	r.Get("/api/datastar/store/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = gohtmxelm.Serve(stream, kv.Events(),
			func(s *gohtmxelm.Stream) error {
				if err := s.PatchElements(render(components.DatastarStore(kv.Entries(), "Initial Datastar snapshot from Go"))); err != nil {
					return err
				}
				return s.PatchSignals(map[string]any{"writes": kv.Seq(), "lastWriter": ""})
			},
			func(s *gohtmxelm.Stream, e store.Event) error {
				note := fmt.Sprintf("Go store changed: %s (by %s)", e.Key, e.Source)
				if e.Deleted {
					note = fmt.Sprintf("Go store deleted: %s (by %s)", e.Key, e.Source)
				}
				if err := s.PatchElements(render(components.DatastarStore(kv.Entries(), note))); err != nil {
					return err
				}
				// Go also pushes signal patches: the live counters update with
				// zero client-side wiring.
				return s.PatchSignals(map[string]any{"writes": e.Seq, "lastWriter": e.Source})
			},
		)
	})

	// Datastar stopwatch stream: hydrate the whole region on connect, then push
	// the readout every tick but the lap list only when it can have changed.
	r.Get("/api/stopwatch/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = gohtmxelm.Serve(stream, sw.Events(),
			func(s *gohtmxelm.Stream) error {
				snap := sw.Snapshot()
				if err := s.PatchElements(render(components.StopwatchReadout(snap))); err != nil {
					return err
				}
				return s.PatchElements(render(components.StopwatchLaps(snap)))
			},
			func(s *gohtmxelm.Stream, ev stopwatch.Event) error {
				if err := s.PatchElements(render(components.StopwatchReadout(ev.Snapshot))); err != nil {
					return err
				}
				if ev.StateChange {
					return s.PatchElements(render(components.StopwatchLaps(ev.Snapshot)))
				}
				return nil
			},
		)
	})

	// Controls fragment GET, used both on initial load and to re-render controls
	// in tabs that did not initiate the change (HTMX hx-trigger fired by
	// demo-ui.js on the SSE state event).
	r.Get("/api/stopwatch/controls", func(w http.ResponseWriter, r *http.Request) {
		renderControls(w, r, sw.Snapshot())
	})
	r.Post("/api/stopwatch/start", func(w http.ResponseWriter, r *http.Request) {
		renderControls(w, r, sw.Start())
	})
	r.Post("/api/stopwatch/stop", func(w http.ResponseWriter, r *http.Request) {
		renderControls(w, r, sw.Stop())
	})
	r.Post("/api/stopwatch/reset", func(w http.ResponseWriter, r *http.Request) {
		renderControls(w, r, sw.Reset())
	})
	r.Post("/api/stopwatch/lap", func(w http.ResponseWriter, r *http.Request) {
		renderControls(w, r, sw.Lap())
	})

	// Set a key/value.
	// Accepts application/x-www-form-urlencoded (HTMX form, no version check) or
	// application/json (broker, optional version for optimistic locking).
	// Returns 409 Conflict when a versioned write fails.
	r.Post("/api/store", func(w http.ResponseWriter, r *http.Request) {
		key, value, source, version, err := parseStoreBody(r)
		if err != nil || key == "" {
			http.Error(w, "key required", http.StatusBadRequest)
			return
		}
		if _, ok := kv.SetIf(key, value, sanitizeSource(source), version); !ok {
			http.Error(w, "version conflict", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// Delete a key. The HTMX store table renders one hx-delete control per row.
	r.Delete("/api/store/{key}", func(w http.ResponseWriter, r *http.Request) {
		key := chi.URLParam(r, "key")
		if !kv.Delete(key, "htmx") {
			http.Error(w, "no such key", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// Datastar form writes return SSE events, because Datastar's fetch action
	// expects the response to be hypermedia it can apply immediately.
	r.Post("/api/datastar/store", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		key, value, _, version, err := parseStoreBody(r)
		if err != nil || strings.TrimSpace(key) == "" {
			_ = stream.PatchElements(render(components.DatastarWriteResult("Key is required.", true)))
			return
		}
		if _, ok := kv.SetIf(key, value, "datastar", version); !ok {
			_ = stream.PatchElements(render(components.DatastarWriteResult("Version conflict; the live stream will show the winning value.", true)))
			return
		}
		_ = stream.PatchElements(render(components.DatastarWriteResult(fmt.Sprintf("Saved %q via Datastar.", key), false)))
		_ = stream.PatchSignals(map[string]any{"messageDraft": ""})
	})

	r.Post("/api/localization/locale", func(w http.ResponseWriter, r *http.Request) {
		tag := r.FormValue("locale")
		if err := components.LocalizationExample(components.BuildLocalizationVM(locales, tag)).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	r.Get("/api/callables/{kind}", func(w http.ResponseWriter, r *http.Request) {
		kind := chi.URLParam(r, "kind")
		target := components.CallableTarget(r.URL.Query().Get("target"))
		x, _ := strconv.Atoi(r.URL.Query().Get("x"))
		y, _ := strconv.Atoi(r.URL.Query().Get("y"))
		depth, _ := strconv.Atoi(r.URL.Query().Get("depth"))
		if depth < 1 {
			depth = 1
		}
		account := "Taylor from Go"
		if claims, ok := sso.Session(r); ok && claims.Name != "" {
			account = claims.Name
		}
		if err := components.CallableFragment(kind, target, x, y, depth, account).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Post("/api/callables/save", func(w http.ResponseWriter, r *http.Request) {
		target := components.CallableTarget(r.FormValue("target"))
		name := strings.TrimSpace(r.FormValue("name"))
		switch {
		case len(name) < 3:
			_ = components.SaveMutationPanel(target, name, "Use at least three characters.", false).Render(r.Context(), w)
		case strings.Contains(strings.ToLower(name), "fail"):
			_ = components.SaveMutationPanel(target, name, "Go rejected this value. Change it and retry without losing your input.", false).Render(r.Context(), w)
		default:
			_ = components.SaveMutationPanel(target, name, fmt.Sprintf("Saved %q on the server.", name), true).Render(r.Context(), w)
		}
	})
	r.Get("/api/callables/progress-stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for i := 0; i <= 100; i += 10 {
			msg := "Starting download"
			if i > 0 && i < 100 {
				msg = fmt.Sprintf("Downloading... %d%%", i)
			}
			if i == 100 {
				msg = "Download complete"
			}
			if stream.PatchElements(render(components.ProgressToast(msg, i, i == 100))) != nil {
				return
			}
			select {
			case <-time.After(140 * time.Millisecond):
			case <-stream.Done():
				return
			}
		}
	})

	r.Get("/api/edge-datastar/stream", edgedatastar.Handler().ServeHTTP)

	r.Get("/api/sso/start", sso.Start)
	r.Get("/api/sso/idp/login", sso.IdPLogin)
	r.Post("/api/sso/idp/login", sso.IdPLogin)
	r.Get("/api/sso/callback", sso.Callback)
	r.Get("/api/sso/session", func(w http.ResponseWriter, r *http.Request) {
		claims, ok := sso.Session(r)
		if ok {
			authPresence.Touch()
		}
		if err := components.LocalSSOSession(ok, claims).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Post("/api/sso/logout", func(w http.ResponseWriter, r *http.Request) {
		sso.Logout(w, r)
		if err := components.LocalSSOSession(false, localsso.Claims{}).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Get("/api/auth/presence-dot", func(w http.ResponseWriter, r *http.Request) {
		if err := components.PresenceDotInner(authPresence.Snapshot()).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Get("/api/auth/presence-stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = gohtmxelm.Serve(
			stream,
			authPresence.Events(),
			func(s *gohtmxelm.Stream) error { return s.PatchSignals(presenceSignals(authPresence.Snapshot())) },
			func(s *gohtmxelm.Stream, snapshot presence.Snapshot) error {
				return s.PatchSignals(presenceSignals(snapshot))
			},
		)
	})

	// ── Five-way lattice example ───────────────────────────────────────────
	// HTMX, Elm, and IMUI all post the same command shape. Go validates and
	// mutates the canonical lattice, then SSE fans the snapshot to every surface.
	r.Get("/api/lattice/fragment", func(w http.ResponseWriter, r *http.Request) {
		if err := components.LatticeFragment(lat.Snapshot()).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Post("/api/lattice/command", func(w http.ResponseWriter, r *http.Request) {
		cmd, err := parseLatticeCommand(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		lat.Apply(cmd)
		w.WriteHeader(http.StatusNoContent)
	})
	r.Get("/api/lattice/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		patch := func(s *gohtmxelm.Stream, state lattice.State) error {
			return s.PatchSignals(latticeSignals(state))
		}
		_ = gohtmxelm.Serve(stream, lat.Events(),
			func(s *gohtmxelm.Stream) error { return patch(s, lat.Snapshot()) },
			func(s *gohtmxelm.Stream, state lattice.State) error { return patch(s, state) },
		)
	})

	// ── Origami butterfly IMUI example ───────────────────────────────────
	// The server owns route, palette, and command history. The canvas owns only
	// frame-by-frame drawing from the latest authoritative snapshot.
	r.Get("/api/butterfly/fragment", func(w http.ResponseWriter, r *http.Request) {
		if err := components.ButterflyFragment(bfly.Snapshot()).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Post("/api/butterfly/command", func(w http.ResponseWriter, r *http.Request) {
		cmd, err := parseButterflyCommand(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		bfly.Apply(cmd)
		w.WriteHeader(http.StatusNoContent)
	})
	r.Get("/api/butterfly/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		patch := func(s *gohtmxelm.Stream, state butterfly.State) error {
			return s.PatchSignals(butterflySignals(state))
		}
		_ = gohtmxelm.Serve(stream, bfly.Events(),
			func(s *gohtmxelm.Stream) error { return patch(s, bfly.Snapshot()) },
			func(s *gohtmxelm.Stream, state butterfly.State) error { return patch(s, state) },
		)
	})

	// ── Space invaders IMUI example ──────────────────────────────────────
	// Go owns score, lives, waves, collision state, and the persisted league
	// table. IMUI renders at browser frame rate from snapshots.
	r.Get("/api/invaders/fragment", func(w http.ResponseWriter, r *http.Request) {
		if err := components.InvadersFragment(inv.Snapshot()).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Get("/api/invaders/leaderboard", func(w http.ResponseWriter, r *http.Request) {
		if err := components.InvadersLeaderboard(inv.Snapshot().Leaderboard).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Post("/api/invaders/command", func(w http.ResponseWriter, r *http.Request) {
		cmd, err := parseInvadersCommand(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		inv.Apply(cmd)
		w.WriteHeader(http.StatusNoContent)
	})
	r.Get("/api/invaders/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		patch := func(s *gohtmxelm.Stream, state invaders.State) error {
			return s.PatchSignals(invadersSignals(state))
		}
		_ = gohtmxelm.Serve(stream, inv.Events(),
			func(s *gohtmxelm.Stream) error { return patch(s, inv.Snapshot()) },
			func(s *gohtmxelm.Stream, state invaders.State) error { return patch(s, state) },
		)
	})

	// ── Grid wars IMUI example ───────────────────────────────────────────
	r.Get("/api/gridwars/fragment", func(w http.ResponseWriter, r *http.Request) {
		if err := components.GridWarsFragment(grid.Snapshot()).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Post("/api/gridwars/command", func(w http.ResponseWriter, r *http.Request) {
		cmd, err := parseGridWarsCommand(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		grid.Apply(cmd)
		w.WriteHeader(http.StatusNoContent)
	})
	r.Get("/api/gridwars/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		patch := func(s *gohtmxelm.Stream, state gridwars.State) error {
			return s.PatchSignals(gridWarsSignals(state))
		}
		_ = gohtmxelm.Serve(stream, grid.Events(),
			func(s *gohtmxelm.Stream) error { return patch(s, grid.Snapshot()) },
			func(s *gohtmxelm.Stream, state gridwars.State) error { return patch(s, state) },
		)
	})

	// ── Canyon defense IMUI example ──────────────────────────────────────
	r.Get("/api/canyon/fragment", func(w http.ResponseWriter, r *http.Request) {
		if err := components.CanyonDefenseFragment(cany.Snapshot()).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.Post("/api/canyon/command", func(w http.ResponseWriter, r *http.Request) {
		cmd, err := parseCanyonCommand(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		cany.Apply(cmd)
		w.WriteHeader(http.StatusNoContent)
	})
	r.Get("/api/canyon/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		patch := func(s *gohtmxelm.Stream, state canyon.State) error {
			return s.PatchSignals(canyonSignals(state))
		}
		_ = gohtmxelm.Serve(stream, cany.Events(),
			func(s *gohtmxelm.Stream) error { return patch(s, cany.Snapshot()) },
			func(s *gohtmxelm.Stream, state canyon.State) error { return patch(s, state) },
		)
	})

	// Single multiplexed broker stream. The browser broker holds one EventSource
	// open per source; carrying every domain's events on one connection keeps
	// the page well under the ~6-connection HTTP/1.1 limit even when several
	// examples (each with its own Datastar stream) share a page.
	//
	// On connect it hydrates every domain (store keys, stopwatch state, the
	// active statement range); thereafter it forwards each domain's changes.
	// Stopwatch ticks are skipped — only discrete state changes are relevant to
	// the broker and the Elm lap analyzer.
	r.Get("/api/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		storeCh := kv.Events().Subscribe()
		defer kv.Events().Unsubscribe(storeCh)
		swCh := sw.Events().Subscribe()
		defer sw.Events().Unsubscribe(swCh)
		stCh := stmt.Events().Subscribe()
		defer stmt.Events().Unsubscribe(stCh)
		simCh := sim.Events().Subscribe()
		defer sim.Events().Unsubscribe(simCh)
		presenceCh := authPresence.Events().Subscribe()
		defer authPresence.Events().Unsubscribe(presenceCh)
		latticeCh := lat.Events().Subscribe()
		defer lat.Events().Unsubscribe(latticeCh)
		butterflyCh := bfly.Events().Subscribe()
		defer bfly.Events().Unsubscribe(butterflyCh)
		invadersCh := inv.Events().Subscribe()
		defer inv.Events().Unsubscribe(invadersCh)
		gridWarsCh := grid.Events().Subscribe()
		defer grid.Events().Unsubscribe(gridWarsCh)
		canyonCh := cany.Events().Subscribe()
		defer cany.Events().Unsubscribe(canyonCh)

		// Hydrate every domain on connect.
		for _, state := range kv.AllStates() {
			if stream.Send("store-hydrate", state) != nil {
				return
			}
		}
		_ = stream.Send("stopwatch-state", sw.Snapshot())
		rng := stmt.Range()
		_ = stream.Send("statement-range-change", rangePayload(rng, stmt.Summary(rng)))
		_ = stream.Send("sim-frame", sim.Current())
		_ = stream.Send("auth-presence", authPresence.Snapshot())
		_ = stream.Send("lattice-state", lat.Snapshot())
		_ = stream.Send("butterfly-state", bfly.Snapshot())
		_ = stream.Send("invaders-state", inv.Snapshot())
		_ = stream.Send("gridwars-state", grid.Snapshot())
		_ = stream.Send("canyon-state", cany.Snapshot())

		for {
			select {
			case e, ok := <-storeCh:
				if !ok {
					return
				}
				if stream.Send("store-change", e) != nil {
					return
				}
			case ev, ok := <-swCh:
				if !ok {
					return
				}
				if ev.StateChange && stream.Send("stopwatch-state", ev.Snapshot) != nil {
					return
				}
			case ev, ok := <-stCh:
				if !ok {
					return
				}
				if stream.Send("statement-range-change", rangePayload(ev.Range, ev.Summary)) != nil {
					return
				}
			case f, ok := <-simCh:
				if !ok {
					return
				}
				if stream.Send("sim-frame", f) != nil {
					return
				}
			case snapshot, ok := <-presenceCh:
				if !ok {
					return
				}
				if stream.Send("auth-presence", snapshot) != nil {
					return
				}
			case state, ok := <-latticeCh:
				if !ok {
					return
				}
				if stream.Send("lattice-state", state) != nil {
					return
				}
			case state, ok := <-butterflyCh:
				if !ok {
					return
				}
				if stream.Send("butterfly-state", state) != nil {
					return
				}
			case state, ok := <-invadersCh:
				if !ok {
					return
				}
				if stream.Send("invaders-state", state) != nil {
					return
				}
			case state, ok := <-gridWarsCh:
				if !ok {
					return
				}
				if stream.Send("gridwars-state", state) != nil {
					return
				}
			case state, ok := <-canyonCh:
				if !ok {
					return
				}
				if stream.Send("canyon-state", state) != nil {
					return
				}
			case <-stream.Done():
				return
			}
		}
	})

	// ── Bank statement example ────────────────────────────────────────────
	// HTMX renders the statement table for the current server-selected range.
	r.Get("/api/statement/transfers", func(w http.ResponseWriter, r *http.Request) {
		if err := components.StatementTransfers(stmt.Transfers(stmt.Range())).Render(r.Context(), w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	// The Elm picker's selection arrives here (mirrored by demo-ui.js). Go
	// resolves a preset against the server clock or parses a custom window,
	// sets the active range, and fans the change out over SSE.
	r.Post("/api/statement/range", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			RelValue int    `json:"relValue"`
			RelUnit  string `json:"relUnit"`
			From     string `json:"from"`
			To       string `json:"to"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		var err error
		if body.RelUnit != "" {
			_, err = stmt.ApplyRelative(body.RelValue, body.RelUnit)
		} else {
			_, err = stmt.ApplyCustom(body.From, body.To)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// Seed card: fake N transfers across a period into the statement's
	// in-memory table, streaming each one to the card's live feed over a
	// Datastar SSE response. When the stream ends, Go broadcasts the change so
	// the statement table (HTMX), summary (Datastar), and picker (Elm) update.
	r.Post("/api/statement/seed", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		count := coerceInt(body["count"])
		if count < 1 {
			count = 1
		}
		if count > 10000 {
			count = 10000
		}
		periodKey, _ := body["period"].(string)
		label, dur := seedPeriod(periodKey)

		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		transfers := stmt.Generate(count, dur, time.Now())
		// Adaptive delay: keep the whole animation under ~2.5s regardless of N.
		delay := (2500 * time.Millisecond) / time.Duration(len(transfers))
		if delay < 8*time.Millisecond {
			delay = 8 * time.Millisecond
		}
		if delay > 60*time.Millisecond {
			delay = 60 * time.Millisecond
		}

		const feedMax = 12
		for i, t := range transfers {
			stmt.Add(t)
			if stream.PatchElementsMode("prepend", "#seed-feed-rows", render(components.SeedFeedRow(t))) != nil {
				return
			}
			if i >= feedMax {
				_ = stream.RemoveElements("#seed-feed-rows tr:last-child")
			}
			_ = stream.PatchSignals(map[string]any{"seeded": i + 1, "seedTotal": len(transfers)})
			select {
			case <-time.After(delay):
			case <-stream.Done():
				return
			}
		}
		stmt.Touch() // one broadcast so the statement re-renders with the new data
		_ = stream.PatchSignals(map[string]any{
			"seedMsg": fmt.Sprintf("Seeded %d transfers across %s — table now holds %d. Widen the statement range to see them.",
				len(transfers), label, stmt.Count()),
		})
	})

	// Datastar owns the summary panel: signal patches drive the headline
	// counters and an element patch re-renders the detailed grid on every
	// range change.
	r.Get("/api/statement/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		patch := func(s *gohtmxelm.Stream, rng statement.Range, sum statement.Summary) error {
			if err := s.PatchElements(render(components.StatementSummary(sum))); err != nil {
				return err
			}
			return s.PatchSignals(statementSignals(rng, sum))
		}
		_ = gohtmxelm.Serve(stream, stmt.Events(),
			func(s *gohtmxelm.Stream) error {
				rng := stmt.Range()
				return patch(s, rng, stmt.Summary(rng))
			},
			func(s *gohtmxelm.Stream, ev statement.RangeEvent) error {
				return patch(s, ev.Range, ev.Summary)
			},
		)
	})

	// ── Contract simulator ────────────────────────────────────────────────
	// Datastar owns the verdict panel: each frame patches the seed/step/lamp
	// signals and the invariant summary element. The radial network animation
	// is the Elm island, fed the same frames as "sim-frame" over /api/stream.
	r.Get("/api/sim/stream", func(w http.ResponseWriter, r *http.Request) {
		stream, err := gohtmxelm.NewStream(w, r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		patchFrame := func(s *gohtmxelm.Stream, f simnet.Frame) error {
			if err := s.PatchElements(render(components.SimulatorVerdict(f, sim.Status()))); err != nil {
				return err
			}
			return s.PatchSignals(simSignals(f, sim.Status()))
		}
		patchResults := func(s *gohtmxelm.Stream) error {
			return s.PatchElements(render(components.SimulatorResults(sim.Results())))
		}
		// Re-render the ledger only when it actually changes, not every frame.
		lastVer := -1
		_ = gohtmxelm.Serve(stream, sim.Events(),
			func(s *gohtmxelm.Stream) error {
				if err := patchFrame(s, sim.Current()); err != nil {
					return err
				}
				lastVer = sim.ResultsVersion()
				return patchResults(s)
			},
			func(s *gohtmxelm.Stream, f simnet.Frame) error {
				if err := patchFrame(s, f); err != nil {
					return err
				}
				if v := sim.ResultsVersion(); v != lastVer {
					lastVer = v
					return patchResults(s)
				}
				return nil
			},
		)
	})

	// Simulator controls. Plain HTMX posts (hx-swap="none"); the running stream
	// reflects the new state on its next frame, so no response body is needed.
	r.Post("/api/sim/control", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("action") {
		case "play":
			sim.Play()
		case "pause":
			sim.Pause()
		case "step":
			sim.Step()
		case "reseed":
			sim.Reseed()
		case "semantics-snapshot":
			sim.SetSemantics(simnet.Snapshot)
		case "semantics-delta":
			sim.SetSemantics(simnet.Delta)
		case "resync-on":
			sim.SetResync(true)
		case "resync-off":
			sim.SetResync(false)
		case "calm":
			sim.SetIntensity(simviz.Calm)
		case "normal":
			sim.SetIntensity(simviz.Normal)
		case "storm":
			sim.SetIntensity(simviz.Storm)
		case "pausefail-on":
			sim.SetPauseOnFail(true)
		case "pausefail-off":
			sim.SetPauseOnFail(false)
		case "clear":
			sim.Clear()
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// Replay an exact past run from the ledger (seed + knobs), loaded paused at
	// frame 0 so it can be stepped through deterministically.
	r.Post("/api/sim/replay", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		seed, _ := strconv.ParseInt(q.Get("seed"), 10, 64)
		sem := simnet.Delta
		if q.Get("semantics") == "snapshot" {
			sem = simnet.Snapshot
		}
		sim.Replay(seed, sem, simviz.Intensity(q.Get("intensity")), q.Get("resync") == "true")
		w.WriteHeader(http.StatusNoContent)
	})

	server := &http.Server{
		Addr:         addr,
		Handler:      r,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 0, // disabled — SSE connections are long-lived
		IdleTimeout:  120 * time.Second,
		// Derive every request context from the signal context so that on
		// SIGINT/SIGTERM all in-flight SSE handlers unblock via r.Context()
		// and return normally, letting net/http finish each chunked stream
		// cleanly instead of being hard-killed mid-stream.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}

	// TLS opt-in (GOHTMXELM_TLS=1) serves the dev server over HTTP/2. Browsers
	// only negotiate HTTP/2 over TLS, and HTTP/2 multiplexes every SSE stream
	// and request over one connection — so the gallery page's many per-card SSE
	// streams no longer exhaust the HTTP/1.1 ~6-connections-per-host limit and
	// starve htmx requests like the SSO logout POST.
	tlsEnabled := os.Getenv("GOHTMXELM_TLS") == "1"
	scheme := "http"
	if tlsEnabled {
		tlsConfig, err := devTLSConfig()
		if err != nil {
			logger.Error("could not create dev TLS config", "error", err)
			os.Exit(1)
		}
		server.TLSConfig = tlsConfig
		scheme = "https"
	}

	go func() {
		logger.Info("server started", "addr", addr, "url", scheme+"://localhost"+addr)
		var err error
		if tlsEnabled {
			// Cert/key are supplied in-memory via server.TLSConfig; plain-HTTP
			// requests on this port are redirected to https rather than failing.
			err = serveTLSWithRedirect(server)
		} else {
			err = server.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	stop()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped")
}

// renderControls renders the stopwatch control buttons for the given snapshot.
func renderControls(w http.ResponseWriter, r *http.Request, snap stopwatch.Snapshot) {
	if err := components.StopwatchControls(snap.Running, snap.CanLap()).Render(r.Context(), w); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// statementSignals are the Datastar signals patched on every range change —
// the headline counters (and the selected period) that update with no
// client-side wiring.
func statementSignals(rng statement.Range, sum statement.Summary) map[string]any {
	return map[string]any{
		"period":         rng.Label,
		"count":          sum.Count,
		"creditsPosted":  statement.FormatGBP(sum.CreditsPosted),
		"debitsPosted":   statement.FormatGBP(sum.DebitsPosted),
		"creditsPending": statement.FormatGBP(sum.CreditsPending),
		"debitsPending":  statement.FormatGBP(sum.DebitsPending),
		"available":      statement.FormatGBP(sum.AvailableMinor()),
	}
}

// simSignals are the Datastar signals the simulator verdict panel binds to:
// the run identity, progress, and the live invariant lamp.
func simSignals(f simnet.Frame, st simviz.Status) map[string]any {
	lamp := "synced"
	switch {
	case f.Violated:
		lamp = "violated"
	case !f.Converged:
		lamp = "settling"
	}
	return map[string]any{
		"simSeed":        st.Seed,
		"simStep":        f.Step,
		"simTotal":       f.Total,
		"simAuth":        f.AuthVersion,
		"simLamp":        lamp,
		"simSemantics":   st.Semantics,
		"simResync":      st.Resync,
		"simIntensity":   st.Intensity,
		"simPlaying":     st.Playing,
		"simPauseOnFail": st.PauseOnFail,
	}
}

// rangePayload is the JSON the broker forwards to the Elm picker and demo-ui.js.
// todayIso lets the calendar open on the current month without the island
// needing its own clock or a timezone library.
func rangePayload(rng statement.Range, sum statement.Summary) map[string]any {
	return map[string]any{
		"label":    rng.Label,
		"count":    sum.Count,
		"fromMs":   rng.From.UnixMilli(),
		"toMs":     rng.To.UnixMilli(),
		"todayIso": time.Now().Format("2006-01-02"),
	}
}

// seedPeriods are the windows the Seed card can scatter faked transfers over.
var seedPeriods = []struct {
	Key   string
	Label string
	Dur   time.Duration
}{
	{"24h", "the last 24 hours", 24 * time.Hour},
	{"7d", "the last 7 days", 7 * 24 * time.Hour},
	{"30d", "the last 30 days", 30 * 24 * time.Hour},
	{"90d", "the last 90 days", 90 * 24 * time.Hour},
	{"365d", "the last 12 months", 365 * 24 * time.Hour},
}

// seedPeriod maps a period key to its label and duration, defaulting to 30 days.
func seedPeriod(key string) (string, time.Duration) {
	for _, p := range seedPeriods {
		if p.Key == key {
			return p.Label, p.Dur
		}
	}
	return seedPeriods[2].Label, seedPeriods[2].Dur
}

// coerceInt reads an int from a JSON-decoded value that may be a float64 (JSON
// number) or a string (Datastar can bind either), defaulting to 0.
func coerceInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case string:
		i, _ := strconv.Atoi(n)
		return i
	default:
		return 0
	}
}

// render renders a templ component to a string for SSE patch bodies, keeping a
// single rendering path (templ) for both full pages and streamed fragments.
func render(c templ.Component) string {
	var b strings.Builder
	_ = c.Render(context.Background(), &b)
	return b.String()
}

func presenceSignals(snapshot presence.Snapshot) map[string]any {
	state := snapshot.State
	if state == "" {
		state = presence.Offline
	}
	return map[string]any{
		"authPresence": string(state),
		"authEmail":    snapshot.Email,
	}
}

func latticeSignals(state lattice.State) map[string]any {
	return map[string]any{
		"latticeSeq":      state.Seq,
		"latticeNodes":    len(state.Nodes),
		"latticeEdges":    len(state.Edges),
		"latticeSelected": state.Selected,
		"latticeSource":   state.LastSource,
		"latticeAction":   state.LastAction,
	}
}

func butterflySignals(state butterfly.State) map[string]any {
	return map[string]any{
		"butterflySeq":      state.Seq,
		"butterflyCount":    state.Count,
		"butterflyPalette":  state.Palette.Name,
		"butterflyAction":   state.LastAction,
		"butterflySource":   state.LastSource,
		"butterflyFlying":   state.Flying,
		"butterflyDuration": state.DurationMs,
	}
}

func invadersSignals(state invaders.State) map[string]any {
	return map[string]any{
		"invadersSeq":     state.Seq,
		"invadersScore":   state.Score,
		"invadersLives":   state.Lives,
		"invadersWave":    state.Wave,
		"invadersStatus":  state.Status,
		"invadersPlayer":  state.Player,
		"invadersWeapon":  state.WeaponName,
		"invadersCharges": state.Charges,
		"invadersNukes":   state.Nukes,
		"invadersAction":  state.LastAction,
		"invadersSource":  state.LastSource,
	}
}

func gridWarsSignals(state gridwars.State) map[string]any {
	return map[string]any{
		"gridwarsSeq":    state.Seq,
		"gridwarsScore":  state.Score,
		"gridwarsLives":  state.Lives,
		"gridwarsWave":   state.Wave,
		"gridwarsStatus": state.Status,
		"gridwarsAction": state.LastAction,
	}
}

func canyonSignals(state canyon.State) map[string]any {
	return map[string]any{
		"canyonSeq":    state.Seq,
		"canyonCoins":  state.Coins,
		"canyonLives":  state.Lives,
		"canyonWave":   state.Wave,
		"canyonStatus": state.Status,
		"canyonNext":   state.NextWave,
		"canyonAction": state.LastAction,
	}
}

func parseLatticeCommand(r *http.Request) (lattice.Command, error) {
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			Command lattice.Command `json:"command"`
			Action  string          `json:"action"`
			Node    string          `json:"node"`
			Source  string          `json:"source"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return lattice.Command{}, err
		}
		if body.Command.Action != "" {
			return body.Command, nil
		}
		return lattice.Command{Action: body.Action, Node: body.Node, Source: body.Source}, nil
	}
	cmd := lattice.Command{
		Action: r.URL.Query().Get("action"),
		Node:   r.URL.Query().Get("node"),
		Source: r.URL.Query().Get("source"),
	}
	if cmd.Action == "" {
		cmd.Action = r.FormValue("action")
		cmd.Node = r.FormValue("node")
		cmd.Source = r.FormValue("source")
	}
	if cmd.Action == "" {
		return lattice.Command{}, fmt.Errorf("action required")
	}
	return cmd, nil
}

func parseInvadersCommand(r *http.Request) (invaders.Command, error) {
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			Command invaders.Command `json:"command"`
			Action  string           `json:"action"`
			Source  string           `json:"source"`
			Name    string           `json:"name"`
			Dir     string           `json:"dir"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return invaders.Command{}, err
		}
		if body.Command.Action != "" {
			return body.Command, nil
		}
		return invaders.Command{Action: body.Action, Source: body.Source, Name: body.Name, Dir: body.Dir}, nil
	}
	cmd := invaders.Command{
		Action: r.URL.Query().Get("action"),
		Source: r.URL.Query().Get("source"),
		Name:   r.URL.Query().Get("name"),
		Dir:    r.URL.Query().Get("dir"),
	}
	if cmd.Action == "" {
		cmd.Action = r.FormValue("action")
		cmd.Source = r.FormValue("source")
		cmd.Name = r.FormValue("name")
		cmd.Dir = r.FormValue("dir")
	}
	if cmd.Name == "" {
		cmd.Name = r.FormValue("name")
	}
	if cmd.Action == "" {
		return invaders.Command{}, fmt.Errorf("action required")
	}
	return cmd, nil
}

func parseGridWarsCommand(r *http.Request) (gridwars.Command, error) {
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			Command gridwars.Command `json:"command"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return gridwars.Command{}, err
		}
		if body.Command.Action == "" {
			return gridwars.Command{}, fmt.Errorf("action required")
		}
		return body.Command, nil
	}
	cmd := gridwars.Command{
		Action: r.URL.Query().Get("action"),
		Source: r.URL.Query().Get("source"),
		Dir:    r.URL.Query().Get("dir"),
	}
	if cmd.Action == "" {
		cmd.Action = r.FormValue("action")
	}
	if cmd.Source == "" {
		cmd.Source = r.FormValue("source")
	}
	if cmd.Action == "" {
		return gridwars.Command{}, fmt.Errorf("action required")
	}
	return cmd, nil
}

func parseCanyonCommand(r *http.Request) (canyon.Command, error) {
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			Command canyon.Command `json:"command"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return canyon.Command{}, err
		}
		if body.Command.Action == "" {
			return canyon.Command{}, fmt.Errorf("action required")
		}
		return body.Command, nil
	}
	cmd := canyon.Command{
		Action:     r.URL.Query().Get("action"),
		Source:     r.URL.Query().Get("source"),
		Tower:      r.URL.Query().Get("tower"),
		Map:        r.URL.Query().Get("map"),
		Difficulty: r.URL.Query().Get("difficulty"),
	}
	if cmd.Action == "" {
		cmd.Action = r.FormValue("action")
	}
	if cmd.Source == "" {
		cmd.Source = r.FormValue("source")
	}
	if cmd.Tower == "" {
		cmd.Tower = r.FormValue("tower")
	}
	if cmd.Map == "" {
		cmd.Map = r.FormValue("map")
	}
	if cmd.Difficulty == "" {
		cmd.Difficulty = r.FormValue("difficulty")
	}
	if cmd.Action == "" {
		return canyon.Command{}, fmt.Errorf("action required")
	}
	return cmd, nil
}

func parseButterflyCommand(r *http.Request) (butterfly.Command, error) {
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			Command butterfly.Command `json:"command"`
			Action  string            `json:"action"`
			Source  string            `json:"source"`
			Palette string            `json:"palette"`
			Count   int               `json:"count"`
			X       float64           `json:"x"`
			Y       float64           `json:"y"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			return butterfly.Command{}, err
		}
		if body.Command.Action != "" {
			return body.Command, nil
		}
		return butterfly.Command{
			Action:  body.Action,
			Source:  body.Source,
			Palette: body.Palette,
			Count:   body.Count,
			X:       body.X,
			Y:       body.Y,
		}, nil
	}
	cmd := butterfly.Command{
		Action:  r.URL.Query().Get("action"),
		Source:  r.URL.Query().Get("source"),
		Palette: r.URL.Query().Get("palette"),
	}
	if count := r.URL.Query().Get("count"); count != "" {
		cmd.Count, _ = strconv.Atoi(count)
	}
	if formCount := r.FormValue("count"); formCount != "" {
		cmd.Count, _ = strconv.Atoi(formCount)
	}
	if cmd.Action == "" {
		cmd.Action = r.FormValue("action")
		cmd.Source = r.FormValue("source")
		cmd.Palette = r.FormValue("palette")
	}
	if cmd.Action == "" {
		return butterfly.Command{}, fmt.Errorf("action required")
	}
	return cmd, nil
}

func invadersScorePath() string {
	if value := os.Getenv("GOHTMXELM_INVADERS_SCORES"); value != "" {
		return value
	}
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return dir + "/gohtmxelm/invaders-league.json"
	}
	return "invaders-league.json"
}

// parseStoreBody reads key, value, source, and optional version from either a
// JSON body (broker) or form data (HTMX). Form submissions always use
// version=0 (no optimistic locking) and default to source "htmx".
func parseStoreBody(r *http.Request) (key, value, source string, version uint64, err error) {
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			Key     string `json:"key"`
			Value   string `json:"value"`
			Source  string `json:"source"`
			Version uint64 `json:"version"`
		}
		err = json.NewDecoder(r.Body).Decode(&body)
		return body.Key, body.Value, body.Source, body.Version, err
	}
	source = r.FormValue("source")
	if source == "" {
		source = "htmx"
	}
	return r.FormValue("key"), r.FormValue("value"), source, 0, nil
}

// sanitizeSource constrains client-supplied attribution to a short lowercase
// slug so it is safe to echo into every rendering surface.
func sanitizeSource(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() >= 24 {
			break
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

func navItems(routes []exampleRoute) []ui.ExampleNav {
	items := make([]ui.ExampleNav, 0, len(routes))
	for _, route := range routes {
		items = append(items, ui.ExampleNav{
			Slug:        route.Slug,
			Title:       route.Title,
			Description: route.Description,
		})
	}
	return items
}

func findExample(routes []exampleRoute, slug string) (exampleRoute, bool) {
	for _, route := range routes {
		if route.Slug == slug {
			return route, true
		}
	}
	return exampleRoute{}, false
}

func isInteractionSlug(slug string) bool {
	for _, spec := range components.InteractionExampleSpecs() {
		if spec.Slug == slug {
			return true
		}
	}
	return false
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-eval'; style-src 'self' 'unsafe-inline'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
