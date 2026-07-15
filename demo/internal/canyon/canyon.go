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
	VX        float64 `json:"vx,omitempty"`
	VY        float64 `json:"vy,omitempty"`
	Kind      string  `json:"kind"`
	Level     int     `json:"level"`
	Upgrade   string  `json:"upgrade,omitempty"`
	Health    int     `json:"health"`
	MaxHealth int     `json:"maxHealth"`
	Progress  float64 `json:"progress"`
	Air       bool    `json:"air"`
}

type Shot struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	X2   float64 `json:"x2,omitempty"`
	Y2   float64 `json:"y2,omitempty"`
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
	spawnIndex int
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
		coins:      350,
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
		if e.Upgrade == "repair" && e.Health > 0 && e.Health < e.MaxHealth {
			e.Health += maxInt(1, e.MaxHealth/120)
			if e.Health > e.MaxHealth {
				e.Health = e.MaxHealth
			}
		}
		speed := enemySpeed(e.Kind, m.difficulty)
		if e.Upgrade == "fast" {
			speed *= 1.42
		}
		if e.Air {
			e.Progress += speed * dt
			e.X += e.VX * speed * dt
			e.Y += e.VY * speed * dt
		} else {
			e.Progress += speed * dt
			e.X, e.Y = pointOnPath(m.pathLocked(), e.Progress)
		}
		if (!e.Air && e.Progress >= 1) || (e.Air && e.Progress >= 1) {
			e.Health = 0
			m.lives--
			m.last = "base breached"
		}
	}
	m.fireTowersLocked(dt)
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
	m.spawnLeft = 10 + m.wave*3
	if m.difficulty == "hard" {
		m.spawnLeft += 4
	} else if m.difficulty == "normal" {
		m.spawnLeft += 2
	}
	m.spawnTimer = 0
	m.spawnIndex = 0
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
	cost := maxInt(25, towerCost(m.towers[idx].Kind)/2) * m.towers[idx].Level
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
	kind, air := waveEnemyKind(m.wave, m.spawnIndex)
	level := enemyLevel(m.wave)
	upgrade := enemyUpgrade(m.wave, m.spawnIndex)
	health := enemyHealth(kind, level)
	if upgrade == "shield" {
		health += health / 2
	}
	x, y := pointOnPath(m.pathLocked(), 0)
	vx, vy := 0.0, 0.0
	if air {
		x, y, vx, vy = airSpawn(m.wave, m.spawnIndex)
	}
	m.enemies = append(m.enemies, Enemy{
		ID: fmt.Sprintf("e%d-%d", m.wave, m.spawnLeft),
		X:  x, Y: y, VX: vx, VY: vy, Kind: kind, Level: level, Upgrade: upgrade, Air: air, Health: health, MaxHealth: health,
	})
	m.spawnIndex++
}

func (m *Model) fireTowersLocked(dt float64) {
	type attack struct {
		tower  Tower
		target int
		damage int
	}
	enemySnapshot := append([]Enemy(nil), m.enemies...)
	attacks := make([]attack, 0, len(m.towers))
	for i := range m.towers {
		t := &m.towers[i]
		t.Cooldown -= dt
		if t.Cooldown > 0 {
			continue
		}
		idx := targetInEnemies(*t, enemySnapshot)
		if idx < 0 {
			continue
		}
		damage := towerDamage(t.Kind) + t.Level - 1
		if enemySnapshot[idx].Upgrade == "shield" {
			damage = maxInt(1, damage/2)
		}
		attacks = append(attacks, attack{tower: *t, target: idx, damage: damage})
		t.Cooldown = towerCooldown(t.Kind) / (1 + float64(t.Level-1)*0.25)
	}
	if len(attacks) == 0 {
		return
	}
	killed := map[int]bool{}
	for _, shot := range attacks {
		if shot.target < 0 || shot.target >= len(m.enemies) {
			continue
		}
		target := &m.enemies[shot.target]
		x2, y2 := shotOrigin(shot.tower, target.X, target.Y)
		m.shots = append(m.shots, Shot{X: shot.tower.X, Y: shot.tower.Y, X2: x2, Y2: y2, TX: target.X, TY: target.Y, Kind: shot.tower.Kind})
		wasAlive := target.Health > 0
		target.Health -= shot.damage
		if wasAlive && target.Health <= 0 && !killed[shot.target] {
			m.coins += enemyReward(target.Kind, target.Level)
			m.last = "enemy destroyed"
			killed[shot.target] = true
		}
	}
}

func (m *Model) targetLocked(t Tower) int {
	return targetInEnemies(t, m.enemies)
}

func shotOrigin(t Tower, tx, ty float64) (float64, float64) {
	angle := math.Atan2(ty-t.Y, tx-t.X)
	length := 0.030
	side := 0.0
	switch t.Kind {
	case "aa", "gauss":
		length = 0.046
		side = 0.010
	case "chain", "gutling":
		length = 0.040
		side = 0.006
	case "silo", "nulificator":
		length = 0.032
	case "goo", "oil":
		length = 0.036
	}
	muzzle := 1.0
	if t.ID != "" && t.ID[len(t.ID)-1]%2 == 0 {
		muzzle = -1
	}
	return t.X + math.Cos(angle)*length + math.Cos(angle+math.Pi/2)*side*muzzle,
		t.Y + math.Sin(angle)*length + math.Sin(angle+math.Pi/2)*side*muzzle
}

func targetInEnemies(t Tower, enemies []Enemy) int {
	best := -1
	bestScore := -1.0
	for i, e := range enemies {
		if e.Health <= 0 {
			continue
		}
		if e.Air && !towerHitsAir(t.Kind) {
			continue
		}
		if !e.Air && !towerHitsGround(t.Kind) {
			continue
		}
		if math.Hypot(e.X-t.X, e.Y-t.Y) > t.Range {
			continue
		}
		score := e.Progress
		if e.Air && towerHitsAir(t.Kind) {
			score += 2
		}
		if score > bestScore {
			best = i
			bestScore = score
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
	m.coins = 350
	m.lives = 20
	m.towers = nil
	m.enemies = nil
	m.shots = nil
	m.spawnLeft = 0
	m.spawnTimer = 0
	m.spawnIndex = 0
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
	if spec, ok := towerCatalog()[kind]; ok {
		return spec.Cost
	}
	return 0
}

func towerRange(kind string) float64 {
	if spec, ok := towerCatalog()[kind]; ok {
		return spec.Range
	}
	return 0.16
}

func towerDamage(kind string) int {
	if spec, ok := towerCatalog()[kind]; ok {
		return spec.Damage
	}
	return 0
}

func towerCooldown(kind string) float64 {
	if spec, ok := towerCatalog()[kind]; ok {
		return spec.Cooldown
	}
	return 0.62
}

func towerHitsGround(kind string) bool {
	if spec, ok := towerCatalog()[kind]; ok {
		return spec.Ground
	}
	return false
}

func towerHitsAir(kind string) bool {
	if spec, ok := towerCatalog()[kind]; ok {
		return spec.Air
	}
	return false
}

func enemySpeed(kind, difficulty string) float64 {
	speed := 0.040
	switch kind {
	case "ground-tiny", "air-tiny":
		speed = 0.065
	case "ground-small", "air-small":
		speed = 0.052
	case "ground-medium", "air-medium":
		speed = 0.042
	case "ground-big":
		speed = 0.032
	}
	if difficulty == "hard" {
		speed *= 1.28
	} else if difficulty == "normal" {
		speed *= 1.12
	}
	return speed
}

func enemyReward(kind string, level int) int {
	base := 20
	switch kind {
	case "ground-tiny":
		base = 20
	case "ground-small":
		base = 50
	case "ground-medium":
		base = 85
	case "ground-big":
		base = 120
	case "air-tiny":
		base = 30
	case "air-small":
		base = 75
	case "air-medium":
		base = 100
	}
	return base + (level-1)*base/2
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
	kind, _ := waveEnemyKind(wave, 0)
	return fmt.Sprintf("%s lv.%d", enemyLabel(kind), enemyLevel(wave))
}

type towerSpec struct {
	Label    string
	Cost     int
	Range    float64
	Damage   int
	Cooldown float64
	Ground   bool
	Air      bool
}

func towerCatalog() map[string]towerSpec {
	return map[string]towerSpec{
		"missile":     {Label: "Missile Turret", Cost: 100, Range: 0.16, Damage: 2, Cooldown: 0.62, Ground: true},
		"howitzer":    {Label: "Howitzer", Cost: 200, Range: 0.19, Damage: 4, Cooldown: 1.05, Ground: true},
		"tesla":       {Label: "Tesla Tower", Cost: 500, Range: 0.18, Damage: 6, Cooldown: 0.55, Ground: true},
		"gutling":     {Label: "Gutling Laser", Cost: 800, Range: 0.17, Damage: 4, Cooldown: 0.18, Ground: true},
		"nulificator": {Label: "Nulificator", Cost: 1000, Range: 0.22, Damage: 10, Cooldown: 0.95, Ground: true, Air: true},
		"aa":          {Label: "AA Gun", Cost: 150, Range: 0.20, Damage: 3, Cooldown: 0.42, Air: true},
		"goo":         {Label: "Goo Cannon", Cost: 200, Range: 0.16, Damage: 2, Cooldown: 0.38, Ground: true, Air: true},
		"chain":       {Label: "Chain Gun", Cost: 500, Range: 0.15, Damage: 3, Cooldown: 0.16, Ground: true},
		"gauss":       {Label: "Gauss Cannon", Cost: 800, Range: 0.24, Damage: 8, Cooldown: 0.72, Air: true},
		"oil":         {Label: "Oil Spray", Cost: 1000, Range: 0.14, Damage: 7, Cooldown: 0.32, Ground: true},
		"silo":        {Label: "Nuclear Silo", Cost: 500, Range: 0.22, Damage: 9, Cooldown: 1.35, Ground: true, Air: true},
		"wall":        {Label: "Wall Factory", Cost: 800, Range: 0.10, Damage: 0, Cooldown: 1.50, Ground: true},
		"recycler":    {Label: "Recycler", Cost: 900, Range: 0.12, Damage: 1, Cooldown: 0.70, Ground: true},
		"radar":       {Label: "Radar Dome", Cost: 1200, Range: 0.26, Damage: 1, Cooldown: 0.70, Ground: true, Air: true},
		"lab":         {Label: "Laboratory", Cost: 1250, Range: 0.18, Damage: 2, Cooldown: 0.70, Ground: true, Air: true},
	}
}

func waveEnemyKind(wave, index int) (string, bool) {
	if wave%5 == 0 && index%3 == 0 {
		return "ground-big", false
	}
	if wave%4 == 0 || index%7 == 3 {
		if wave > 16 && index%2 == 0 {
			return "air-medium", true
		}
		if wave > 8 {
			return "air-small", true
		}
		return "air-tiny", true
	}
	if wave > 20 && index%4 == 0 {
		return "ground-medium", false
	}
	if wave > 10 && index%3 == 0 {
		return "ground-small", false
	}
	return "ground-tiny", false
}

func airSpawn(wave, index int) (float64, float64, float64, float64) {
	side := (wave + index*3) % 4
	offset := 0.12 + float64((wave*17+index*29)%76)/100
	x, y := 0.0, offset
	tx, ty := 1.0, 1-offset
	switch side {
	case 1:
		x, y = 1.0, offset
		tx, ty = 0.0, 1-offset
	case 2:
		x, y = offset, 0.0
		tx, ty = 1-offset, 1.0
	case 3:
		x, y = offset, 1.0
		tx, ty = 1-offset, 0.0
	}
	dx, dy := tx-x, ty-y
	dist := math.Hypot(dx, dy)
	if dist == 0 {
		return x, y, 1, 0
	}
	return x, y, dx / dist, dy / dist
}

func enemyLevel(wave int) int {
	return minInt(5, 1+(wave-1)/10)
}

func enemyHealth(kind string, level int) int {
	base := 4
	switch kind {
	case "ground-tiny", "air-tiny":
		base = 4
	case "ground-small", "air-small":
		base = 10
	case "ground-medium", "air-medium":
		base = 18
	case "ground-big":
		base = 30
	}
	return base + (level-1)*base/2
}

func enemyUpgrade(wave, index int) string {
	if wave < 6 {
		return ""
	}
	switch {
	case index%13 == 0:
		return "repair"
	case index%11 == 0:
		return "shield"
	case index%7 == 0:
		return "fast"
	default:
		return ""
	}
}

func enemyLabel(kind string) string {
	switch kind {
	case "ground-tiny":
		return "ground tiny"
	case "ground-small":
		return "ground small"
	case "ground-medium":
		return "ground medium"
	case "ground-big":
		return "ground big"
	case "air-tiny":
		return "air tiny"
	case "air-small":
		return "air small"
	case "air-medium":
		return "air medium"
	default:
		return kind
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
