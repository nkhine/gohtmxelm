package invaders

import (
	"testing"
	"time"
)

func TestInvaderTakesThreeHitsBeforeExplosion(t *testing.T) {
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	m := New(func() time.Time { return now }, "")
	m.Apply(Command{Action: "start", Name: "ace"})

	m.mu.Lock()
	defer m.mu.Unlock()

	target := &m.invaders[0]
	x, y, kind := target.X, target.Y, target.Kind
	for hit := 1; hit <= 3; hit++ {
		m.playerShots = []Bullet{{X: x, Y: y, VY: -1.25, Kind: "laser"}}
		m.resolveCollisionsLocked()
		target = &m.invaders[0]
		wantHealth := invaderMaxHealth - hit
		if target.Health != wantHealth {
			t.Fatalf("hit %d health = %d, want %d", hit, target.Health, wantHealth)
		}
	}
	if target.Alive {
		t.Fatal("invader still alive after third hit")
	}
	if m.score != scoreFor(kind) {
		t.Fatalf("score = %d, want %d", m.score, scoreFor(kind))
	}
	if len(m.explosions) != 1 {
		t.Fatalf("explosions = %d, want 1", len(m.explosions))
	}
}

func TestChargeDetonatesMidScreenAndKillsFiveInvaders(t *testing.T) {
	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	m := New(func() time.Time { return now }, "")
	m.Apply(Command{Action: "start", Name: "ace"})

	m.mu.Lock()
	defer m.mu.Unlock()

	m.playerShots = []Bullet{{X: 0.5, Y: chargeDetonationY - 0.01, VY: -0.72, Kind: "charge", Radius: 0.12, Pierce: true}}
	m.resolveCollisionsLocked()

	dead := 0
	for _, inv := range m.invaders {
		if !inv.Alive {
			dead++
		}
	}
	if dead != chargeKillLimit {
		t.Fatalf("charge killed %d invaders, want %d", dead, chargeKillLimit)
	}
	if len(m.explosions) != chargeKillLimit {
		t.Fatalf("charge explosions = %d, want %d", len(m.explosions), chargeKillLimit)
	}
	if len(m.playerShots) != 0 {
		t.Fatalf("charge shot was kept after detonation")
	}
}
