package butterfly

import (
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/nkhine/gohtmxelm"
)

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Palette struct {
	Name     string `json:"name"`
	Forewing string `json:"forewing"`
	Hindwing string `json:"hindwing"`
	Fold     string `json:"fold"`
	Body     string `json:"body"`
}

type State struct {
	Seq         uint64           `json:"seq"`
	Count       int              `json:"count"`
	From        Point            `json:"from"`
	To          Point            `json:"to"`
	StartedMs   int64            `json:"startedMs"`
	PausedAtMs  int64            `json:"pausedAtMs,omitempty"`
	DurationMs  int64            `json:"durationMs"`
	Flying      bool             `json:"flying"`
	Palette     Palette          `json:"palette"`
	LastAction  string           `json:"lastAction"`
	LastSource  string           `json:"lastSource"`
	Waypoints   []Point          `json:"waypoints"`
	Butterflies []PaperButterfly `json:"butterflies"`
}

type PaperButterfly struct {
	ID         string  `json:"id"`
	From       Point   `json:"from"`
	To         Point   `json:"to"`
	StartedMs  int64   `json:"startedMs"`
	PausedAtMs int64   `json:"pausedAtMs,omitempty"`
	DurationMs int64   `json:"durationMs"`
	Palette    Palette `json:"palette"`
	Waypoints  []Point `json:"waypoints"`
	ReturnPath []Point `json:"returnPath"`
	Size       float64 `json:"size"`
	WingScale  float64 `json:"wingScale"`
	TailScale  float64 `json:"tailScale"`
	FoldBias   float64 `json:"foldBias"`
	Phase      float64 `json:"phase"`
}

type Command struct {
	Action  string  `json:"action"`
	Source  string  `json:"source,omitempty"`
	Palette string  `json:"palette,omitempty"`
	Count   int     `json:"count,omitempty"`
	X       float64 `json:"x,omitempty"`
	Y       float64 `json:"y,omitempty"`
}

type Model struct {
	mu        sync.Mutex
	bc        *gohtmxelm.Broadcaster[State]
	now       func() time.Time
	seq       uint64
	from      Point
	to        Point
	started   time.Time
	pausedAt  time.Time
	duration  time.Duration
	flying    bool
	paletteIx int
	count     int
	flock     []PaperButterfly
	last      string
	source    string
}

var palettes = []Palette{
	{Name: "sunrise", Forewing: "#f97316", Hindwing: "#facc15", Fold: "#fb7185", Body: "#334155"},
	{Name: "lagoon", Forewing: "#06b6d4", Hindwing: "#22c55e", Fold: "#2563eb", Body: "#0f172a"},
	{Name: "violet", Forewing: "#8b5cf6", Hindwing: "#ec4899", Fold: "#38bdf8", Body: "#1e1b4b"},
}

func New(now func() time.Time) *Model {
	if now == nil {
		now = time.Now
	}
	m := &Model{bc: gohtmxelm.NewBroadcaster[State](16), now: now, duration: 4200 * time.Millisecond, count: 5}
	m.resetLocked("go")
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

	source := cleanSource(cmd.Source)
	switch cmd.Action {
	case "fly":
		m.resumeLocked()
		m.last = "started flight"
	case "pause":
		m.pauseLocked()
		m.last = "paused flight"
	case "toggle-flight":
		if m.flying {
			m.pauseLocked()
			m.last = "paused flight"
		} else {
			m.resumeLocked()
			m.last = "started flight"
		}
	case "reverse":
		m.from, m.to = m.to, m.from
		m.started = m.now()
		m.pausedAt = time.Time{}
		m.flying = true
		m.retargetFlockLocked(m.to)
		m.last = "reversed route"
	case "palette":
		m.paletteIx = m.paletteByNameLocked(cmd.Palette)
		m.last = fmt.Sprintf("palette %s", palettes[m.paletteIx].Name)
	case "cycle-palette":
		m.paletteIx = (m.paletteIx + 1) % len(palettes)
		m.repaletteLocked()
		m.last = fmt.Sprintf("palette %s", palettes[m.paletteIx].Name)
	case "set-count":
		m.count = clampCount(cmd.Count)
		m.flock = m.newFlockLocked(m.count, m.now().UnixNano())
		if !m.flying && !m.pausedAt.IsZero() {
			for i := range m.flock {
				m.flock[i].PausedAtMs = m.pausedAt.UnixMilli()
			}
		}
		m.last = fmt.Sprintf("loaded %d butterflies", m.count)
	case "set-target":
		if cmd.X > 0 && cmd.X < 1 && cmd.Y > 0 && cmd.Y < 1 {
			m.to = Point{X: cmd.X, Y: cmd.Y}
			m.started = m.now()
			m.pausedAt = time.Time{}
			m.flying = true
			m.retargetFlockLocked(m.to)
			m.last = "target moved"
		}
	case "reset":
		m.resetLocked(source)
		state := m.stateLocked()
		m.bc.Publish(state)
		return state
	default:
		m.last = "ignored unknown command"
	}

	m.source = source
	m.seq++
	state := m.stateLocked()
	m.bc.Publish(state)
	return state
}

func (m *Model) resetLocked(source string) {
	m.seq++
	m.from = Point{X: 0.16, Y: 0.72}
	m.to = Point{X: 0.84, Y: 0.28}
	m.started = m.now()
	m.pausedAt = time.Time{}
	m.duration = 4200 * time.Millisecond
	m.flying = true
	m.paletteIx = 0
	if m.count == 0 {
		m.count = 5
	}
	m.flock = m.newFlockLocked(m.count, m.started.UnixNano())
	m.last = "reset flight"
	m.source = source
}

func (m *Model) stateLocked() State {
	flock := append([]PaperButterfly(nil), m.flock...)
	for i := range flock {
		flock[i].Waypoints = append([]Point(nil), flock[i].Waypoints...)
		flock[i].ReturnPath = append([]Point(nil), flock[i].ReturnPath...)
	}
	return State{
		Seq:         m.seq,
		Count:       len(m.flock),
		From:        m.from,
		To:          m.to,
		StartedMs:   m.started.UnixMilli(),
		PausedAtMs:  unixMilliOrZero(m.pausedAt),
		DurationMs:  m.duration.Milliseconds(),
		Flying:      m.flying,
		Palette:     palettes[m.paletteIx],
		LastAction:  m.last,
		LastSource:  m.source,
		Butterflies: flock,
		Waypoints: []Point{
			m.from,
			{X: 0.36, Y: 0.24},
			{X: 0.64, Y: 0.78},
			m.to,
		},
	}
}

func (m *Model) newFlockLocked(count int, seed int64) []PaperButterfly {
	count = clampCount(count)
	rng := rand.New(rand.NewSource(seed))
	flock := make([]PaperButterfly, 0, count)
	for i := 0; i < count; i++ {
		from := jitterPoint(m.from, rng, 0.08)
		to := jitterPoint(m.to, rng, 0.09)
		duration := time.Duration(3300+rng.Intn(2800)) * time.Millisecond
		palette := palettes[(m.paletteIx+i)%len(palettes)]
		flock = append(flock, PaperButterfly{
			ID:         fmt.Sprintf("b%d", i+1),
			From:       from,
			To:         to,
			StartedMs:  m.started.Add(time.Duration(i*170) * time.Millisecond).UnixMilli(),
			PausedAtMs: unixMilliOrZero(m.pausedAt),
			DurationMs: duration.Milliseconds(),
			Palette:    palette,
			Waypoints: []Point{
				from,
				randomControlPoint(rng),
				randomControlPoint(rng),
				to,
			},
			ReturnPath: []Point{
				to,
				randomControlPoint(rng),
				randomControlPoint(rng),
				from,
			},
			Size:      0.72 + rng.Float64()*0.78,
			WingScale: 0.78 + rng.Float64()*0.52,
			TailScale: 0.70 + rng.Float64()*0.48,
			FoldBias:  rng.Float64(),
			Phase:     rng.Float64() * 6.283185307179586,
		})
	}
	return flock
}

func (m *Model) retargetFlockLocked(target Point) {
	rng := rand.New(rand.NewSource(m.now().UnixNano() + int64(m.seq)))
	for i := range m.flock {
		from := bezierPoint(m.flock[i].Waypoints, 0.72)
		to := jitterPoint(target, rng, 0.09)
		m.flock[i].From = clampPoint(from)
		m.flock[i].To = clampPoint(to)
		m.flock[i].StartedMs = m.started.Add(time.Duration(i*130) * time.Millisecond).UnixMilli()
		m.flock[i].PausedAtMs = unixMilliOrZero(m.pausedAt)
		m.flock[i].DurationMs = int64(3200 + rng.Intn(2600))
		m.flock[i].Waypoints = []Point{
			m.flock[i].From,
			randomControlPoint(rng),
			randomControlPoint(rng),
			m.flock[i].To,
		}
		m.flock[i].ReturnPath = []Point{
			m.flock[i].To,
			randomControlPoint(rng),
			randomControlPoint(rng),
			m.flock[i].From,
		}
	}
}

func (m *Model) repaletteLocked() {
	for i := range m.flock {
		m.flock[i].Palette = palettes[(m.paletteIx+i)%len(palettes)]
	}
}

func (m *Model) pauseLocked() {
	if !m.flying {
		return
	}
	m.pausedAt = m.now()
	m.flying = false
	for i := range m.flock {
		m.flock[i].PausedAtMs = m.pausedAt.UnixMilli()
	}
}

func (m *Model) resumeLocked() {
	now := m.now()
	if !m.flying && !m.pausedAt.IsZero() {
		delta := now.Sub(m.pausedAt).Milliseconds()
		m.started = m.started.Add(time.Duration(delta) * time.Millisecond)
		for i := range m.flock {
			m.flock[i].StartedMs += delta
			m.flock[i].PausedAtMs = 0
		}
	}
	m.pausedAt = time.Time{}
	m.flying = true
}

func (m *Model) paletteByNameLocked(name string) int {
	for i, p := range palettes {
		if p.Name == name {
			return i
		}
	}
	return (m.paletteIx + 1) % len(palettes)
}

func clampCount(count int) int {
	if count < 1 {
		return 1
	}
	if count > 15 {
		return 15
	}
	return count
}

func jitterPoint(p Point, rng *rand.Rand, amount float64) Point {
	return clampPoint(Point{
		X: p.X + (rng.Float64()*2-1)*amount,
		Y: p.Y + (rng.Float64()*2-1)*amount,
	})
}

func randomControlPoint(rng *rand.Rand) Point {
	return clampPoint(Point{
		X: 0.06 + rng.Float64()*0.88,
		Y: 0.08 + rng.Float64()*0.84,
	})
}

func clampPoint(p Point) Point {
	if p.X < 0.06 {
		p.X = 0.06
	}
	if p.X > 0.94 {
		p.X = 0.94
	}
	if p.Y < 0.08 {
		p.Y = 0.08
	}
	if p.Y > 0.92 {
		p.Y = 0.92
	}
	return p
}

func bezierPoint(points []Point, t float64) Point {
	if len(points) < 4 {
		return Point{}
	}
	u := 1 - t
	return Point{
		X: u*u*u*points[0].X + 3*u*u*t*points[1].X + 3*u*t*t*points[2].X + t*t*t*points[3].X,
		Y: u*u*u*points[0].Y + 3*u*u*t*points[1].Y + 3*u*t*t*points[2].Y + t*t*t*points[3].Y,
	}
}

func cleanSource(s string) string {
	switch s {
	case "htmx", "datastar", "elm", "imui", "go":
		return s
	default:
		return "unknown"
	}
}

func unixMilliOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}
