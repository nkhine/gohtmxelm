package butterfly

import (
	"testing"
	"time"
)

func TestApplyCommandsMutatesSnapshot(t *testing.T) {
	now := time.Date(2026, 7, 14, 9, 0, 0, 0, time.UTC)
	current := now
	model := New(func() time.Time { return current })

	state := model.Apply(Command{Action: "set-count", Source: "htmx", Count: 20})
	if state.Count != 15 || len(state.Butterflies) != 15 {
		t.Fatalf("count = %d / flock = %d, want 15", state.Count, len(state.Butterflies))
	}
	if len(state.Butterflies[0].Waypoints) != 4 || len(state.Butterflies[0].ReturnPath) != 4 {
		t.Fatalf("paths = %d/%d, want outbound and return paths", len(state.Butterflies[0].Waypoints), len(state.Butterflies[0].ReturnPath))
	}
	if state.Butterflies[0].ReturnPath[0] != state.Butterflies[0].To || state.Butterflies[0].ReturnPath[3] != state.Butterflies[0].From {
		t.Fatalf("return path should fly from target back to start: %#v", state.Butterflies[0].ReturnPath)
	}

	state = model.Apply(Command{Action: "set-count", Source: "htmx", Count: -3})
	if state.Count != 1 || len(state.Butterflies) != 1 {
		t.Fatalf("count = %d / flock = %d, want 1", state.Count, len(state.Butterflies))
	}

	state = model.Apply(Command{Action: "set-target", Source: "imui", X: 0.7, Y: 0.4})
	if state.To.X != 0.7 || state.To.Y != 0.4 {
		t.Fatalf("target = %#v, want 0.7/0.4", state.To)
	}
	if state.LastSource != "imui" || state.LastAction != "target moved" {
		t.Fatalf("last = %q via %q", state.LastAction, state.LastSource)
	}

	state = model.Apply(Command{Action: "cycle-palette", Source: "elm"})
	if state.Palette.Name != "lagoon" {
		t.Fatalf("palette = %q, want lagoon", state.Palette.Name)
	}
	if state.LastSource != "elm" {
		t.Fatalf("source = %q, want elm", state.LastSource)
	}

	state = model.Apply(Command{Action: "reverse", Source: "htmx"})
	if state.From.X != 0.7 || state.From.Y != 0.4 {
		t.Fatalf("reverse from = %#v, want previous target", state.From)
	}
	if !state.Flying {
		t.Fatal("reverse should start a flight")
	}

	current = current.Add(1500 * time.Millisecond)
	state = model.Apply(Command{Action: "toggle-flight", Source: "htmx"})
	if state.Flying {
		t.Fatal("toggle should pause a flying flock")
	}
	if state.PausedAtMs == 0 {
		t.Fatal("paused snapshot should include pausedAtMs")
	}
	pausedStart := state.Butterflies[0].StartedMs

	current = current.Add(2500 * time.Millisecond)
	state = model.Apply(Command{Action: "toggle-flight", Source: "htmx"})
	if !state.Flying {
		t.Fatal("toggle should resume a paused flock")
	}
	if state.PausedAtMs != 0 || state.Butterflies[0].PausedAtMs != 0 {
		t.Fatal("resumed snapshot should clear paused timestamps")
	}
	if state.Butterflies[0].StartedMs <= pausedStart {
		t.Fatalf("resume should shift butterfly start forward, got %d <= %d", state.Butterflies[0].StartedMs, pausedStart)
	}
}
