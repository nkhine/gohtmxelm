package canyon

import "testing"

func TestAAGunTargetsAirEnemies(t *testing.T) {
	m := New()
	m.Apply(Command{Action: "select", Tower: "aa", Source: "test"})
	m.Apply(Command{Action: "place", X: 0.50, Y: 0.72, Source: "test"})

	m.mu.Lock()
	m.status = "running"
	m.enemies = []Enemy{{ID: "air", X: 0.50, Y: 0.62, Kind: "air-tiny", Level: 1, Air: true, Health: 4, MaxHealth: 4, Progress: 0.6}}
	m.mu.Unlock()

	m.tick(0.05)

	state := m.Snapshot()
	if len(state.Shots) == 0 && state.LastAction != "enemy destroyed" {
		t.Fatalf("expected AA gun to fire at air enemies, got last action %q", state.LastAction)
	}
}

func TestWaveSpawnsMultipleEnemyClasses(t *testing.T) {
	m := New()
	m.Apply(Command{Action: "start-wave", Source: "test"})

	for i := 0; i < 90; i++ {
		m.tick(0.05)
	}

	seen := map[string]bool{}
	for _, enemy := range m.Snapshot().Enemies {
		seen[enemy.Kind] = true
	}
	if len(seen) < 2 {
		t.Fatalf("expected mixed vehicle classes, got %v", seen)
	}
}

func TestReadyWeaponsFireInParallel(t *testing.T) {
	m := New()
	m.mu.Lock()
	m.status = "running"
	m.towers = []Tower{
		{ID: "t1", X: 0.46, Y: 0.72, Kind: "missile", Level: 1, Range: 0.20},
		{ID: "t2", X: 0.54, Y: 0.72, Kind: "missile", Level: 1, Range: 0.20},
	}
	m.enemies = []Enemy{{ID: "ground", X: 0.50, Y: 0.62, Kind: "ground-tiny", Level: 1, Health: 2, MaxHealth: 2, Progress: 0.6}}
	m.mu.Unlock()

	m.tick(0.05)

	state := m.Snapshot()
	if got, want := len(state.Shots), 2; got != want {
		t.Fatalf("shots = %d, want %d", got, want)
	}
}

func TestShotsStartAtWeaponMuzzle(t *testing.T) {
	tower := Tower{ID: "t2", X: 0.50, Y: 0.50, Kind: "aa"}
	x, y := shotOrigin(tower, 0.90, 0.50)

	if x <= tower.X {
		t.Fatalf("shot origin x = %v, want in front of turret x %v", x, tower.X)
	}
	if x == tower.X && y == tower.Y {
		t.Fatal("shot origin should not be weapon centre")
	}
}

func TestDualPurposeWeaponsPrioritizeDrones(t *testing.T) {
	tower := Tower{ID: "n1", X: 0.50, Y: 0.72, Kind: "nulificator", Level: 1, Range: 0.25}
	enemies := []Enemy{
		{ID: "tank", X: 0.50, Y: 0.62, Kind: "ground-big", Level: 1, Health: 30, MaxHealth: 30, Progress: 0.92},
		{ID: "drone", X: 0.50, Y: 0.66, Kind: "air-small", Level: 1, Air: true, Health: 10, MaxHealth: 10, Progress: 0.20},
	}

	if got, want := targetInEnemies(tower, enemies), 1; got != want {
		t.Fatalf("target = %d, want drone index %d", got, want)
	}
}

func TestAirEnemiesFlyAcrossBoard(t *testing.T) {
	x, y, vx, vy := airSpawn(4, 0)
	if x != 0 && x != 1 && y != 0 && y != 1 {
		t.Fatalf("air spawn (%v,%v) should start on board edge", x, y)
	}
	if vx == 0 && vy == 0 {
		t.Fatal("air spawn velocity is zero")
	}

	m := New()
	m.mu.Lock()
	m.status = "running"
	m.enemies = []Enemy{{ID: "air", X: x, Y: y, VX: vx, VY: vy, Kind: "air-small", Level: 1, Air: true, Health: 10, MaxHealth: 10}}
	m.mu.Unlock()

	m.tick(0.5)
	state := m.Snapshot()
	if len(state.Enemies) != 1 {
		t.Fatalf("enemy count = %d, want 1", len(state.Enemies))
	}
	if state.Enemies[0].X == x && state.Enemies[0].Y == y {
		t.Fatalf("air enemy did not move from (%v,%v)", x, y)
	}
}

func TestMoveTowerDuringPlanning(t *testing.T) {
	m := New()
	m.Apply(Command{Action: "place", X: 0.18, Y: 0.72, Source: "test"})
	state := m.Apply(Command{Action: "move", FromX: 0.18, FromY: 0.72, X: 0.24, Y: 0.78, Source: "test"})

	if got, want := state.LastAction, "moved missile"; got != want {
		t.Fatalf("last action = %q, want %q", got, want)
	}
	if len(state.Towers) != 1 {
		t.Fatalf("tower count = %d, want 1", len(state.Towers))
	}
	if state.Towers[0].X != 0.24 || state.Towers[0].Y != 0.78 {
		t.Fatalf("tower position = (%v,%v), want (0.24,0.78)", state.Towers[0].X, state.Towers[0].Y)
	}
}
