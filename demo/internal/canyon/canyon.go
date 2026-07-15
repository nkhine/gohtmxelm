package canyon

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/nkhine/gohtmxelm"
)

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Tower struct {
	ID       string  `json:"id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Kind     string  `json:"kind"`
	Level    int     `json:"level"`
	Range    float64 `json:"range"`
	Cooldown float64 `json:"cooldown"`
}

type Enemy struct {
	ID        string  `json:"id"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Kind      string  `json:"kind"`
	Health    int     `json:"health"`
	MaxHealth int     `json:"maxHealth"`
	Progress  float64 `json:"progress"`
	Air       bool    `json:"air"`
}

type Shot struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	TX   float64 `json:"tx"`
	TY   float64 `json:"ty"`
	Kind string  `json:"kind"`
	Age  float64 `json:"age"`
}

type State struct {
	Seq        uint64  `json:"seq"`
	Status     string  `json:"status"`
	Map        string  `json:"map"`
	Difficulty string  `json:"difficulty"`
	Wave       int     `json:"wave"`
	MaxWaves   int     `json:"maxWaves"`
	Coins      int     `json:"coins"`
	Lives      int     `json:"lives"`
	Selected   string  `json:"selected"`
	Towers     []Tower `json:"towers"`
	Enemies    []Enemy `json:"enemies"`
	Shots      []Shot  `json:"shots"`
	Path       []Point `json:"path"`
	NextWave   string  `json:"nextWave"`
	LastAction string  `json:"lastAction"`
	LastSource string  `json:"lastSource"`
}

type Command struct {
	Action     string  `json:"action"`
	Source     string  `json:"source,omitempty"`
	Map        string  `json:"map,omitempty"`
	Difficulty string  `json:"difficulty,omitempty"`
	Tower      string  `json:"tower,omitempty"`
	TowerID    string  `json:"towerId,omitempty"`
	FromX      float64 `json:"fromX,omitempty"`
	FromY      float64 `json:"fromY,omitempty"`
	X          float64 `json:"x,omitempty"`
	Y          float64 `json:"y,omitempty"`
}

type Model struct {
	mu         sync.Mutex
	bc         *gohtmxelm.Broadcaster[State]
	seq        uint64
	status     string
	mapName    string
	difficulty string
	wave       int
	coins      int
	lives      int
	selected   string
	towers     []Tower
	enemies    []Enemy
	shots      []Shot
	spawnLeft  int
	spawnTimer float64
	last       string
	source     string
}

func New() *Model {
	m := &Model{
		bc:         gohtmxelm.NewBroadcaster[State](32),
		status:     "planning",
		mapName:    "mesa",
		difficulty: "easy",
		wave:       0,
		coins:      120,
		lives:      20,
		selected:   "missile",
		last:       "choose map and build",
		source:     "go",
	}
	return m
}

func (m *Model) Events() *gohtmxelm.Broadcaster[State] { return m.bc }

func (m *Model) Snapshot() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stateLocked()
}

func (m *Model) Apply(cmd Command) State {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch cmd.Action {
	case "select":
		if towerCost(cmd.Tower) > 0 {
			m.selected = cmd.Tower
			m.last = fmt.Sprintf("selected %s", cmd.Tower)
		}
	case "place":
		m.placeLocked(cmd.X, cmd.Y)
	case "upgrade":
		m.upgradeLocked(cmd.X, cmd.Y)
	case "sell":
		m.sellLocked(cmd.X, cmd.Y)
	case "move":
		m.moveLocked(cmd.TowerID, cmd.FromX, cmd.FromY, cmd.X, cmd.Y)
	case "start-wave", "play":
		m.startWaveLocked()
	case "toggle":
		if m.status == "running" {
			m.status = "paused"
			m.last = "paused"
		} else if m.status == "paused" {
			m.status = "running"
			m.last = "resumed"
		} else {
			m.startWaveLocked()
		}
	case "set-map":
		if _, ok := paths()[cmd.Map]; ok {
			m.mapName = cmd.Map
			m.resetFieldLocked()
			m.last = fmt.Sprintf("map %s", cmd.Map)
		}
	case "set-difficulty":
		if cmd.Difficulty == "easy" || cmd.Difficulty == "normal" || cmd.Difficulty == "hard" {
			m.difficulty = cmd.Difficulty
			m.resetFieldLocked()
			m.last = fmt.Sprintf("difficulty %s", cmd.Difficulty)
		}
	case "reset":
		m.resetFieldLocked()
		m.last = "defense reset"
	}
	if cmd.Source == "" {
		m.source = "go"
	} else {
		m.source = cmd.Source
	}
	m.seq++
	state := m.stateLocked()
	m.bc.Publish(state)
	return state
}

func (m *Model) Run(done <-chan struct{}) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	last := time.Now()
	for {
		select {
		case <-done:
			return
		case now := <-ticker.C:
			dt := now.Sub(last).Seconds()
			last = now
			if m.tick(dt) {
				m.bc.Publish(m.Snapshot())
			}
		}
	}
}

func (m *Model) tick(dt float64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.status != "running" {
		return false
	}
	if m.spawnLeft > 0 {
		m.spawnTimer -= dt
		if m.spawnTimer <= 0 {
			m.spawnEnemyLocked()
			m.spawnLeft--
			m.spawnTimer = spawnCadence(m.difficulty)
		}
	}
	for i := range m.enemies {
		e := &m.enemies[i]
		speed := enemySpeed(e.Kind, m.difficulty)
		e.Progress += speed * dt
		e.X, e.Y = pointOnPath(m.pathLocked(), e.Progress)
		if e.Progress >= 1 {
			e.Health = 0
			m.lives--
			m.last = "base breached"
		}
	}
	for i := range m.towers {
		t := &m.towers[i]
		t.Cooldown -= dt
		if t.Cooldown <= 0 {
			if idx := m.targetLocked(*t); idx >= 0 {
				damage := towerDamage(t.Kind) + t.Level - 1
				m.enemies[idx].Health -= damage
				m.shots = append(m.shots, Shot{X: t.X, Y: t.Y, TX: m.enemies[idx].X, TY: m.enemies[idx].Y, Kind: t.Kind})
				t.Cooldown = towerCooldown(t.Kind) / (1 + float64(t.Level-1)*0.25)
				if m.enemies[idx].Health <= 0 {
					m.coins += enemyReward(m.enemies[idx].Kind)
					m.last = "enemy destroyed"
				}
			}
		}
	}
	for i := range m.shots {
		m.shots[i].Age += dt
	}
	m.pruneLocked()
	if m.lives <= 0 {
		m.status = "game-over"
		m.last = "town overrun"
	} else if m.spawnLeft == 0 && len(m.enemies) == 0 {
		if m.wave >= maxWaves(m.difficulty) {
			m.status = "victory"
			m.last = "town defended"
		} else {
			m.status = "planning"
			m.last = "wave cleared"
		}
	}
	m.seq++
	return true
}

func (m *Model) startWaveLocked() {
	if m.status == "game-over" || m.status == "victory" {
		return
	}
	if m.status == "running" {
		return
	}
	m.wave++
	m.spawnLeft = 7 + m.wave*2
	if m.difficulty == "hard" {
		m.spawnLeft += 4
	}
	m.spawnTimer = 0
	m.status = "running"
	m.last = fmt.Sprintf("wave %d started", m.wave)
}

func (m *Model) placeLocked(x, y float64) {
	if m.status != "planning" && m.status != "paused" {
		m.last = "wait for planning phase"
		return
	}
	if !buildable(m.pathLocked(), x, y) {
		m.last = "build on rock, not road"
		return
	}
	if m.towerAtLocked(x, y) >= 0 {
		m.last = "space occupied"
		return
	}
	cost := towerCost(m.selected)
	if cost <= 0 || m.coins < cost {
		m.last = "not enough coins"
		return
	}
	m.coins -= cost
	m.towers = append(m.towers, Tower{
		ID:    fmt.Sprintf("t%d", m.seq),
		X:     x,
		Y:     y,
		Kind:  m.selected,
		Level: 1,
		Range: towerRange(m.selected),
	})
	m.last = fmt.Sprintf("built %s", m.selected)
}

func (m *Model) upgradeLocked(x, y float64) {
	idx := m.towerAtLocked(x, y)
	if idx < 0 {
		m.last = "no tower selected"
		return
	}
	cost := 30 * m.towers[idx].Level
	if m.coins < cost {
		m.last = "upgrade needs coins"
		return
	}
	m.coins -= cost
	m.towers[idx].Level++
	m.towers[idx].Range += 0.025
	m.last = "tower upgraded"
}

func (m *Model) sellLocked(x, y float64) {
	idx := m.towerAtLocked(x, y)
	if idx < 0 {
		m.last = "no tower selected"
		return
	}
	refund := towerCost(m.towers[idx].Kind) / 2 * m.towers[idx].Level
	m.coins += refund
	m.towers = append(m.towers[:idx], m.towers[idx+1:]...)
	m.last = "tower sold"
}

func (m *Model) moveLocked(id string, fromX, fromY, x, y float64) {
	if m.status != "planning" && m.status != "paused" {
		m.last = "move during planning"
		return
	}
	idx := -1
	if id != "" {
		for i, t := range m.towers {
			if t.ID == id {
				idx = i
				break
			}
		}
	} else {
		idx = m.towerAtLocked(fromX, fromY)
	}
	if idx < 0 {
		m.last = "no tower selected"
		return
	}
	if !buildable(m.pathLocked(), x, y) {
		m.last = "move to rock, not road"
		return
	}
	for i, t := range m.towers {
		if i != idx && math.Hypot(t.X-x, t.Y-y) < 0.045 {
			m.last = "space occupied"
			return
		}
	}
	m.towers[idx].X = x
	m.towers[idx].Y = y
	m.last = fmt.Sprintf("moved %s", m.towers[idx].Kind)
}

func (m *Model) spawnEnemyLocked() {
	kind := "bot"
	air := false
	health := 2 + m.wave/3
	if m.wave%4 == 0 {
		kind, air, health = "drone", true, 2+m.wave/4
	} else if m.wave%5 == 0 {
		kind, health = "tank", 6+m.wave/2
	}
	x, y := pointOnPath(m.pathLocked(), 0)
	m.enemies = append(m.enemies, Enemy{
		ID: fmt.Sprintf("e%d-%d", m.wave, m.spawnLeft),
		X:  x, Y: y, Kind: kind, Air: air, Health: health, MaxHealth: health,
	})
}

func (m *Model) targetLocked(t Tower) int {
	best := -1
	bestProgress := -1.0
	for i, e := range m.enemies {
		if e.Health <= 0 {
			continue
		}
		if e.Air && t.Kind == "missile" {
			continue
		}
		if !e.Air && t.Kind == "aa" {
			continue
		}
		if math.Hypot(e.X-t.X, e.Y-t.Y) <= t.Range && e.Progress > bestProgress {
			best = i
			bestProgress = e.Progress
		}
	}
	return best
}

func (m *Model) pruneLocked() {
	enemies := m.enemies[:0]
	for _, e := range m.enemies {
		if e.Health > 0 && e.Progress < 1 {
			enemies = append(enemies, e)
		}
	}
	m.enemies = enemies
	shots := m.shots[:0]
	for _, s := range m.shots {
		if s.Age < 0.18 {
			shots = append(shots, s)
		}
	}
	m.shots = shots
}

func (m *Model) resetFieldLocked() {
	m.status = "planning"
	m.wave = 0
	m.coins = 120
	m.lives = 20
	m.towers = nil
	m.enemies = nil
	m.shots = nil
	m.spawnLeft = 0
	m.spawnTimer = 0
}

func (m *Model) towerAtLocked(x, y float64) int {
	for i, t := range m.towers {
		if math.Hypot(t.X-x, t.Y-y) < 0.045 {
			return i
		}
	}
	return -1
}

func (m *Model) pathLocked() []Point { return paths()[m.mapName] }

func (m *Model) stateLocked() State {
	return State{
		Seq: m.seq, Status: m.status, Map: m.mapName, Difficulty: m.difficulty,
		Wave: m.wave, MaxWaves: maxWaves(m.difficulty), Coins: m.coins, Lives: maxInt(0, m.lives),
		Selected: m.selected, Towers: append([]Tower(nil), m.towers...), Enemies: append([]Enemy(nil), m.enemies...),
		Shots: append([]Shot(nil), m.shots...), Path: append([]Point(nil), m.pathLocked()...),
		NextWave: nextWaveLabel(m.wave + 1), LastAction: m.last, LastSource: m.source,
	}
}

func paths() map[string][]Point {
	return map[string][]Point{
		"mesa":       {{0.04, 0.26}, {0.35, 0.26}, {0.35, 0.62}, {0.72, 0.62}, {0.72, 0.38}, {0.96, 0.38}},
		"switchback": {{0.06, 0.16}, {0.78, 0.16}, {0.78, 0.38}, {0.22, 0.38}, {0.22, 0.62}, {0.88, 0.62}, {0.88, 0.86}},
		"delta":      {{0.10, 0.86}, {0.28, 0.58}, {0.48, 0.72}, {0.56, 0.34}, {0.76, 0.50}, {0.94, 0.18}},
	}
}

func pointOnPath(path []Point, progress float64) (float64, float64) {
	if progress <= 0 {
		return path[0].X, path[0].Y
	}
	if progress >= 1 {
		p := path[len(path)-1]
		return p.X, p.Y
	}
	total := 0.0
	for i := 1; i < len(path); i++ {
		total += math.Hypot(path[i].X-path[i-1].X, path[i].Y-path[i-1].Y)
	}
	target := progress * total
	walked := 0.0
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		seg := math.Hypot(b.X-a.X, b.Y-a.Y)
		if walked+seg >= target {
			t := (target - walked) / seg
			return a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t
		}
		walked += seg
	}
	p := path[len(path)-1]
	return p.X, p.Y
}

func buildable(path []Point, x, y float64) bool {
	if x < 0.05 || x > 0.95 || y < 0.08 || y > 0.92 {
		return false
	}
	for i := 1; i < len(path); i++ {
		if distToSegment(x, y, path[i-1], path[i]) < 0.06 {
			return false
		}
	}
	return true
}

func distToSegment(x, y float64, a, b Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return math.Hypot(x-a.X, y-a.Y)
	}
	t := math.Max(0, math.Min(1, ((x-a.X)*dx+(y-a.Y)*dy)/l2))
	return math.Hypot(x-(a.X+t*dx), y-(a.Y+t*dy))
}

func towerCost(kind string) int {
	switch kind {
	case "missile":
		return 35
	case "aa":
		return 55
	case "silo":
		return 120
	default:
		return 0
	}
}

func towerRange(kind string) float64 {
	switch kind {
	case "silo":
		return 0.22
	case "aa":
		return 0.18
	default:
		return 0.16
	}
}

func towerDamage(kind string) int {
	if kind == "silo" {
		return 5
	}
	if kind == "aa" {
		return 2
	}
	return 1
}

func towerCooldown(kind string) float64 {
	if kind == "silo" {
		return 1.35
	}
	if kind == "aa" {
		return 0.48
	}
	return 0.62
}

func enemySpeed(kind, difficulty string) float64 {
	speed := 0.040
	if kind == "drone" {
		speed = 0.058
	}
	if kind == "tank" {
		speed = 0.030
	}
	if difficulty == "hard" {
		speed *= 1.28
	} else if difficulty == "normal" {
		speed *= 1.12
	}
	return speed
}

func enemyReward(kind string) int {
	if kind == "tank" {
		return 18
	}
	if kind == "drone" {
		return 12
	}
	return 8
}

func maxWaves(difficulty string) int {
	switch difficulty {
	case "hard":
		return 50
	case "normal":
		return 40
	default:
		return 30
	}
}

func spawnCadence(difficulty string) float64 {
	if difficulty == "hard" {
		return 0.42
	}
	if difficulty == "normal" {
		return 0.52
	}
	return 0.62
}

func nextWaveLabel(wave int) string {
	if wave%4 == 0 {
		return "air drones"
	}
	if wave%5 == 0 {
		return "tank column"
	}
	return "ground bots"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
