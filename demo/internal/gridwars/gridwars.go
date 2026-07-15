package gridwars

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/nkhine/gohtmxelm"
)

type Enemy struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Health int     `json:"health"`
	Kind   string  `json:"kind"`
}

type Bullet struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	VX float64 `json:"vx"`
	VY float64 `json:"vy"`
}

type Spark struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Age float64 `json:"age"`
}

type State struct {
	Seq        uint64   `json:"seq"`
	Status     string   `json:"status"`
	Score      int      `json:"score"`
	Lives      int      `json:"lives"`
	Wave       int      `json:"wave"`
	PlayerX    float64  `json:"playerX"`
	PlayerY    float64  `json:"playerY"`
	MoveX      float64  `json:"moveX"`
	MoveY      float64  `json:"moveY"`
	Enemies    []Enemy  `json:"enemies"`
	Bullets    []Bullet `json:"bullets"`
	Sparks     []Spark  `json:"sparks"`
	LastAction string   `json:"lastAction"`
	LastSource string   `json:"lastSource"`
}

type Command struct {
	Action string  `json:"action"`
	Source string  `json:"source,omitempty"`
	Dir    string  `json:"dir,omitempty"`
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
}

type Model struct {
	mu       sync.Mutex
	bc       *gohtmxelm.Broadcaster[State]
	now      func() time.Time
	seq      uint64
	status   string
	score    int
	lives    int
	wave     int
	playerX  float64
	playerY  float64
	moveX    float64
	moveY    float64
	enemies  []Enemy
	bullets  []Bullet
	sparks   []Spark
	last     string
	source   string
	lastShot time.Time
}

func New(now func() time.Time) *Model {
	if now == nil {
		now = time.Now
	}
	m := &Model{
		bc:      gohtmxelm.NewBroadcaster[State](32),
		now:     now,
		status:  "ready",
		lives:   3,
		wave:    1,
		playerX: 0.5,
		playerY: 0.5,
		last:    "grid ready",
		source:  "go",
	}
	m.spawnWaveLocked()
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
	case "start":
		m.startLocked()
	case "toggle":
		if m.status == "playing" {
			m.status = "paused"
			m.last = "paused"
		} else if m.status == "paused" {
			m.status = "playing"
			m.last = "resumed"
		} else {
			m.startLocked()
		}
	case "reset":
		m.status = "ready"
		m.score = 0
		m.lives = 3
		m.wave = 1
		m.playerX = 0.5
		m.playerY = 0.5
		m.moveX = 0
		m.moveY = 0
		m.bullets = nil
		m.sparks = nil
		m.spawnWaveLocked()
		m.last = "grid reset"
	case "move":
		m.moveX, m.moveY = dirVector(cmd.Dir)
		m.last = "vector changed"
	case "stop":
		m.moveX = 0
		m.moveY = 0
		m.last = "vector stopped"
	case "fire":
		m.fireLocked(cmd.X, cmd.Y)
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
	last := m.now()
	for {
		select {
		case <-done:
			return
		case now := <-ticker.C:
			dt := now.Sub(last).Seconds()
			last = now
			if m.tick(dt, now) {
				m.bc.Publish(m.Snapshot())
			}
		}
	}
}

func (m *Model) startLocked() {
	m.status = "playing"
	m.last = "wave engaged"
	if len(m.enemies) == 0 {
		m.spawnWaveLocked()
	}
}

func (m *Model) tick(dt float64, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.status != "playing" {
		return false
	}
	m.playerX = clamp(m.playerX+m.moveX*dt*0.42, 0.04, 0.96)
	m.playerY = clamp(m.playerY+m.moveY*dt*0.42, 0.06, 0.94)
	for i := range m.bullets {
		m.bullets[i].X += m.bullets[i].VX * dt
		m.bullets[i].Y += m.bullets[i].VY * dt
	}
	for i := range m.sparks {
		m.sparks[i].Age += dt
	}
	for i := range m.enemies {
		e := &m.enemies[i]
		dx := m.playerX - e.X
		dy := m.playerY - e.Y
		d := math.Hypot(dx, dy)
		if d > 0 {
			speed := 0.08 + float64(m.wave)*0.007
			if e.Kind == "runner" {
				speed *= 1.45
			}
			e.X += dx / d * speed * dt
			e.Y += dy / d * speed * dt
		}
		if math.Hypot(e.X-m.playerX, e.Y-m.playerY) < 0.035 {
			m.lives--
			e.Health = 0
			m.sparks = append(m.sparks, Spark{X: e.X, Y: e.Y})
			m.last = "core hit"
		}
	}
	m.resolveLocked()
	m.pruneLocked()
	if m.lives <= 0 {
		m.status = "game-over"
		m.last = "grid collapsed"
	} else if len(m.enemies) == 0 {
		m.wave++
		m.score += 100
		m.spawnWaveLocked()
		m.last = fmt.Sprintf("wave %d", m.wave)
	}
	if len(m.bullets) < 3 && now.Sub(m.lastShot) > 450*time.Millisecond {
		m.fireLocked(m.playerX+1, m.playerY)
	}
	m.seq++
	return true
}

func (m *Model) fireLocked(x, y float64) {
	if m.status != "playing" {
		return
	}
	tx, ty := x, y
	if tx == 0 && ty == 0 {
		tx, ty = nearestEnemyTarget(m.playerX, m.playerY, m.enemies)
	}
	dx := tx - m.playerX
	dy := ty - m.playerY
	d := math.Hypot(dx, dy)
	if d == 0 {
		dx, dy, d = 1, 0, 1
	}
	speed := 0.75
	m.bullets = append(m.bullets, Bullet{X: m.playerX, Y: m.playerY, VX: dx / d * speed, VY: dy / d * speed})
	m.lastShot = m.now()
	m.last = "bolt fired"
}

func (m *Model) resolveLocked() {
	for bi := range m.bullets {
		b := &m.bullets[bi]
		for ei := range m.enemies {
			e := &m.enemies[ei]
			if e.Health <= 0 {
				continue
			}
			if math.Hypot(e.X-b.X, e.Y-b.Y) < 0.028 {
				e.Health--
				b.X = -1
				if e.Health <= 0 {
					m.score += 10
					if e.Kind == "brute" {
						m.score += 10
					}
					m.sparks = append(m.sparks, Spark{X: e.X, Y: e.Y})
					m.last = "enemy erased"
				}
				break
			}
		}
	}
}

func (m *Model) pruneLocked() {
	enemies := m.enemies[:0]
	for _, e := range m.enemies {
		if e.Health > 0 {
			enemies = append(enemies, e)
		}
	}
	m.enemies = enemies
	bullets := m.bullets[:0]
	for _, b := range m.bullets {
		if b.X >= -0.05 && b.X <= 1.05 && b.Y >= -0.05 && b.Y <= 1.05 {
			bullets = append(bullets, b)
		}
	}
	m.bullets = bullets
	sparks := m.sparks[:0]
	for _, s := range m.sparks {
		if s.Age < 0.8 {
			sparks = append(sparks, s)
		}
	}
	m.sparks = sparks
}

func (m *Model) spawnWaveLocked() {
	count := 5 + m.wave*2
	m.enemies = make([]Enemy, 0, count)
	for i := 0; i < count; i++ {
		side := i % 4
		x, y := 0.0, 0.0
		switch side {
		case 0:
			x, y = float64(i%9)/8, 0.04
		case 1:
			x, y = 0.96, float64(i%9)/8
		case 2:
			x, y = float64(i%9)/8, 0.96
		default:
			x, y = 0.04, float64(i%9)/8
		}
		kind := "drone"
		health := 1
		if m.wave >= 3 && i%5 == 0 {
			kind, health = "brute", 3
		} else if m.wave >= 2 && i%3 == 0 {
			kind, health = "runner", 1
		}
		m.enemies = append(m.enemies, Enemy{ID: fmt.Sprintf("w%d-%d", m.wave, i), X: x, Y: y, Health: health, Kind: kind})
	}
}

func (m *Model) stateLocked() State {
	return State{
		Seq:        m.seq,
		Status:     m.status,
		Score:      m.score,
		Lives:      maxInt(0, m.lives),
		Wave:       m.wave,
		PlayerX:    m.playerX,
		PlayerY:    m.playerY,
		MoveX:      m.moveX,
		MoveY:      m.moveY,
		Enemies:    append([]Enemy(nil), m.enemies...),
		Bullets:    append([]Bullet(nil), m.bullets...),
		Sparks:     append([]Spark(nil), m.sparks...),
		LastAction: m.last,
		LastSource: m.source,
	}
}

func nearestEnemyTarget(x, y float64, enemies []Enemy) (float64, float64) {
	bestX, bestY := x+1, y
	bestD := math.MaxFloat64
	for _, e := range enemies {
		if e.Health <= 0 {
			continue
		}
		d := math.Hypot(e.X-x, e.Y-y)
		if d < bestD {
			bestD = d
			bestX, bestY = e.X, e.Y
		}
	}
	return bestX, bestY
}

func dirVector(dir string) (float64, float64) {
	switch dir {
	case "left":
		return -1, 0
	case "right":
		return 1, 0
	case "up":
		return 0, -1
	case "down":
		return 0, 1
	default:
		return 0, 0
	}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
