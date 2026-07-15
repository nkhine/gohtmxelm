package invaders

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nkhine/gohtmxelm"
)

type Invader struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Kind   int     `json:"kind"`
	Health int     `json:"health"`
	Alive  bool    `json:"alive"`
}

type InvaderExplosion struct {
	ID   string  `json:"id"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Kind int     `json:"kind"`
	Age  float64 `json:"age"`
}

type ScorePopup struct {
	ID    string  `json:"id"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Value int     `json:"value"`
	Age   float64 `json:"age"`
}

type ShieldFlash struct {
	ID  string  `json:"id"`
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Age float64 `json:"age"`
}

type NukeBlast struct {
	ID  string  `json:"id"`
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Age float64 `json:"age"`
}

type Bullet struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	VY     float64 `json:"vy"`
	Kind   string  `json:"kind,omitempty"`
	Radius float64 `json:"radius,omitempty"`
	Pierce bool    `json:"pierce,omitempty"`
}

type ShieldBlock struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Health int     `json:"health"`
}

type BonusUFO struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	VX    float64 `json:"vx"`
	Alive bool    `json:"alive"`
}

type ScoreEntry struct {
	Name     string    `json:"name"`
	Score    int       `json:"score"`
	Wave     int       `json:"wave"`
	Duration int64     `json:"durationMs"`
	At       time.Time `json:"at"`
}

type PlayerStats struct {
	Name         string `json:"name"`
	Games        int    `json:"games"`
	BestScore    int    `json:"bestScore"`
	HighestWave  int    `json:"highestWave"`
	Destroyed    int    `json:"destroyed"`
	ShotsFired   int    `json:"shotsFired"`
	Hits         int    `json:"hits"`
	UFOs         int    `json:"ufos"`
	ChargesUsed  int    `json:"chargesUsed"`
	NukesUsed    int    `json:"nukesUsed"`
	LastScore    int    `json:"lastScore"`
	LastDuration int64  `json:"lastDurationMs"`
}

type State struct {
	Seq               uint64             `json:"seq"`
	Status            string             `json:"status"`
	Player            string             `json:"player"`
	Score             int                `json:"score"`
	Lives             int                `json:"lives"`
	Wave              int                `json:"wave"`
	ShipX             float64            `json:"shipX"`
	Direction         float64            `json:"direction"`
	Invaders          []Invader          `json:"invaders"`
	Explosions        []InvaderExplosion `json:"explosions"`
	ScorePopups       []ScorePopup       `json:"scorePopups"`
	ShieldFlashes     []ShieldFlash      `json:"shieldFlashes"`
	NukeBlasts        []NukeBlast        `json:"nukeBlasts"`
	PlayerShots       []Bullet           `json:"playerShots"`
	EnemyShots        []Bullet           `json:"enemyShots"`
	Shields           []ShieldBlock      `json:"shields"`
	UFO               *BonusUFO          `json:"ufo,omitempty"`
	BaseLine          float64            `json:"baseLine"`
	WeaponLevel       int                `json:"weaponLevel"`
	WeaponName        string             `json:"weaponName"`
	Charges           int                `json:"charges"`
	Nukes             int                `json:"nukes"`
	Leaderboard       []ScoreEntry       `json:"leaderboard"`
	DailyLeaderboard  []ScoreEntry       `json:"dailyLeaderboard"`
	WeeklyLeaderboard []ScoreEntry       `json:"weeklyLeaderboard"`
	PlayerStats       PlayerStats        `json:"playerStats"`
	Accuracy          int                `json:"accuracy"`
	Destroyed         int                `json:"destroyed"`
	LastAction        string             `json:"lastAction"`
	LastSource        string             `json:"lastSource"`
	StartedMs         int64              `json:"startedMs,omitempty"`
	FinishedMs        int64              `json:"finishedMs,omitempty"`
	PromptName        bool               `json:"promptName"`
	InvaderPhase      int                `json:"invaderPhase"`
}

type Command struct {
	Action string `json:"action"`
	Source string `json:"source,omitempty"`
	Name   string `json:"name,omitempty"`
	Dir    string `json:"dir,omitempty"`
}

type Model struct {
	mu            sync.Mutex
	bc            *gohtmxelm.Broadcaster[State]
	now           func() time.Time
	scorePath     string
	statsPath     string
	seq           uint64
	status        string
	player        string
	score         int
	lives         int
	wave          int
	shipX         float64
	moveDir       float64
	invDir        float64
	invaders      []Invader
	explosions    []InvaderExplosion
	scorePopups   []ScorePopup
	shieldFlashes []ShieldFlash
	nukeBlasts    []NukeBlast
	playerShots   []Bullet
	enemyShots    []Bullet
	shields       []ShieldBlock
	ufo           *BonusUFO
	usedCharges   int
	usedNukes     int
	leaderboard   []ScoreEntry
	stats         map[string]PlayerStats
	destroyed     int
	shotsFired    int
	hits          int
	ufos          int
	last          string
	source        string
	started       time.Time
	finished      time.Time
	lastEnemy     time.Time
	lastUFO       time.Time
	phase         int
}

const (
	baseLine          = 0.82
	invaderMaxHealth  = 3
	chargeDetonationY = 0.50
	chargeKillLimit   = 5
	eventLifetime     = 0.90
)

func New(now func() time.Time, scorePath string) *Model {
	if now == nil {
		now = time.Now
	}
	m := &Model{
		bc:        gohtmxelm.NewBroadcaster[State](32),
		now:       now,
		scorePath: scorePath,
		statsPath: statsPathFor(scorePath),
		status:    "ready",
		lives:     3,
		wave:      1,
		shipX:     0.5,
		invDir:    1,
		last:      "waiting for player",
		source:    "go",
	}
	m.leaderboard = loadScores(scorePath)
	m.stats = loadStats(m.statsPath)
	m.resetFieldLocked()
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
	case "start":
		name := cleanName(cmd.Name)
		if name == "" {
			m.status = "name-required"
			m.last = "enter player name"
			break
		}
		m.startNewGameLocked(name)
		m.last = fmt.Sprintf("started as %s", name)
	case "pause":
		if m.status == "playing" {
			m.status = "paused"
			m.last = "paused"
		}
	case "resume":
		if m.status == "paused" {
			m.status = "playing"
			m.last = "resumed"
		}
	case "toggle":
		if m.status == "playing" {
			m.status = "paused"
			m.last = "paused"
		} else if m.status == "paused" {
			m.status = "playing"
			m.last = "resumed"
		}
	case "move":
		switch cmd.Dir {
		case "left":
			m.moveDir = -1
		case "right":
			m.moveDir = 1
		default:
			m.moveDir = 0
		}
		m.last = "ship vector changed"
	case "stop":
		m.moveDir = 0
		m.last = "ship stopped"
	case "fire":
		m.fireLocked()
	case "charge":
		m.chargeLocked()
	case "nuke":
		m.nukeLocked()
	case "reset":
		m.status = "ready"
		m.player = ""
		m.score = 0
		m.lives = 3
		m.wave = 1
		m.usedCharges = 0
		m.usedNukes = 0
		m.destroyed = 0
		m.shotsFired = 0
		m.hits = 0
		m.ufos = 0
		m.explosions = nil
		m.scorePopups = nil
		m.shieldFlashes = nil
		m.nukeBlasts = nil
		m.finished = time.Time{}
		m.resetFieldLocked()
		m.last = "reset cabinet"
	default:
		m.last = "ignored unknown command"
	}
	m.source = source
	m.seq++
	state := m.stateLocked()
	m.bc.Publish(state)
	return state
}

func (m *Model) Run(ctxDone <-chan struct{}) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	last := m.now()
	for {
		select {
		case <-ctxDone:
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

func (m *Model) tick(dt float64, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.status != "playing" {
		return false
	}

	m.shipX = clamp(m.shipX+m.moveDir*dt*0.72, 0.07, 0.93)
	for i := range m.playerShots {
		m.playerShots[i].Y += m.playerShots[i].VY * dt
	}
	for i := range m.enemyShots {
		m.enemyShots[i].Y += m.enemyShots[i].VY * dt
	}
	for i := range m.explosions {
		m.explosions[i].Age += dt
	}
	for i := range m.scorePopups {
		m.scorePopups[i].Age += dt
	}
	for i := range m.shieldFlashes {
		m.shieldFlashes[i].Age += dt
	}
	for i := range m.nukeBlasts {
		m.nukeBlasts[i].Age += dt
	}

	alive := m.aliveCountLocked()
	speed := invaderSpeed(m.wave, alive)
	edge := false
	for _, inv := range m.invaders {
		if !inv.Alive {
			continue
		}
		next := inv.X + m.invDir*speed*dt
		if next < 0.08 || next > 0.92 {
			edge = true
			break
		}
	}
	if edge {
		m.invDir *= -1
		for i := range m.invaders {
			m.invaders[i].Y += 0.018
		}
	} else {
		for i := range m.invaders {
			m.invaders[i].X += m.invDir * speed * dt
		}
	}
	m.tickUFOLocked(dt, now)
	m.phase = (m.phase + 1) % 64

	if now.Sub(m.lastEnemy) > enemyCadence(m.wave, alive) {
		m.enemyFireLocked(now)
	}
	m.resolveCollisionsLocked()
	m.pruneBulletsLocked()
	m.pruneExplosionsLocked()
	m.pruneEventsLocked()

	if m.aliveCountLocked() == 0 {
		m.wave++
		m.addScorePopupLocked(0.5, 0.44, 250)
		m.score += 250
		m.resetFieldLocked()
		m.last = fmt.Sprintf("wave %d incoming", m.wave)
		m.seq++
		return true
	}
	if m.lives < 0 || m.invadersReachedBaseLocked() {
		if m.lives > 0 {
			m.last = "base line breached"
		}
		m.finishLocked()
		m.seq++
		return true
	}

	m.seq++
	return true
}

func (m *Model) startNewGameLocked(name string) {
	m.status = "playing"
	m.player = name
	m.score = 0
	m.lives = 3
	m.wave = 1
	m.shipX = 0.5
	m.moveDir = 0
	m.invDir = 1
	m.started = m.now()
	m.finished = time.Time{}
	m.lastEnemy = m.started
	m.lastUFO = m.started
	m.ufo = nil
	m.usedCharges = 0
	m.usedNukes = 0
	m.destroyed = 0
	m.shotsFired = 0
	m.hits = 0
	m.ufos = 0
	m.explosions = nil
	m.scorePopups = nil
	m.shieldFlashes = nil
	m.nukeBlasts = nil
	m.resetFieldLocked()
}

func (m *Model) resetFieldLocked() {
	m.invaders = make([]Invader, 0, 55)
	for row := 0; row < 5; row++ {
		for col := 0; col < 11; col++ {
			m.invaders = append(m.invaders, Invader{
				ID:     fmt.Sprintf("i%d-%d", row, col),
				X:      0.16 + float64(col)*0.068,
				Y:      0.14 + float64(row)*0.055,
				Kind:   rowKind(row),
				Health: invaderMaxHealth,
				Alive:  true,
			})
		}
	}
	m.explosions = nil
	m.playerShots = nil
	m.enemyShots = nil
	m.shields = makeShields()
}

func (m *Model) fireLocked() {
	if m.status != "playing" {
		return
	}
	level, _ := m.weaponLocked()
	maxShots := 2
	if level >= 2 {
		maxShots = 6
	}
	if len(m.playerShots) >= maxShots {
		return
	}
	radius := 0.010
	kind := "laser"
	pierce := false
	if level >= 3 {
		radius = 0.020
		kind = "ray"
		pierce = true
	}
	offsets := []float64{0}
	if level >= 2 {
		offsets = []float64{-0.018, 0.018}
	}
	for _, offset := range offsets {
		m.playerShots = append(m.playerShots, Bullet{X: clamp(m.shipX+offset, 0.04, 0.96), Y: 0.86, VY: -1.25, Kind: kind, Radius: radius, Pierce: pierce})
	}
	m.shotsFired += len(offsets)
	m.last = "laser fired"
}

func (m *Model) chargeLocked() {
	if m.status != "playing" {
		return
	}
	if m.availableChargesLocked() <= 0 {
		m.last = "charge unavailable"
		return
	}
	m.usedCharges++
	m.shotsFired++
	m.playerShots = append(m.playerShots, Bullet{X: m.shipX, Y: 0.86, VY: -0.72, Kind: "charge", Radius: 0.12, Pierce: true})
	m.last = "charge launched"
}

func (m *Model) nukeLocked() {
	if m.status != "playing" {
		return
	}
	if m.availableNukesLocked() <= 0 {
		m.last = "nuke unavailable"
		return
	}
	m.usedNukes++
	m.nukeBlasts = append(m.nukeBlasts, NukeBlast{ID: fmt.Sprintf("nuke-%d", m.seq), X: m.shipX, Y: 0.5})
	killed := 0
	for i := range m.invaders {
		if !m.invaders[i].Alive {
			continue
		}
		score := scoreFor(m.invaders[i].Kind)
		m.killInvaderLocked(i)
		m.addScoreLocked(score, m.invaders[i].X, m.invaders[i].Y)
		killed++
	}
	m.enemyShots = nil
	m.ufo = nil
	m.last = fmt.Sprintf("nuclear option cleared %d", killed)
}

func (m *Model) enemyFireLocked(now time.Time) {
	front := m.frontInvadersLocked()
	if len(front) == 0 {
		return
	}
	idx := int((m.seq + uint64(m.wave*7)) % uint64(len(front)))
	inv := front[idx]
	m.enemyShots = append(m.enemyShots, Bullet{X: inv.X, Y: inv.Y + 0.025, VY: 0.42 + float64(m.wave)*0.025})
	m.lastEnemy = now
}

func (m *Model) tickUFOLocked(dt float64, now time.Time) {
	if m.ufo == nil {
		if now.Sub(m.lastUFO) < ufoCadence(m.wave) {
			return
		}
		dir := 1.0
		x := -0.06
		if (m.seq/2)%2 == 1 {
			dir = -1
			x = 1.06
		}
		m.ufo = &BonusUFO{X: x, Y: 0.075, VX: dir * (0.16 + float64(m.wave)*0.01), Alive: true}
		m.lastUFO = now
		m.last = "bonus ufo sighted"
		return
	}
	m.ufo.X += m.ufo.VX * dt
	if m.ufo.X < -0.08 || m.ufo.X > 1.08 {
		m.ufo = nil
		m.lastUFO = now
	}
}

func (m *Model) resolveCollisionsLocked() {
	keptPlayer := m.playerShots[:0]
	for _, shot := range m.playerShots {
		prevY := shot.Y - shot.VY*0.05
		radius := bulletRadius(shot)
		if shot.Kind == "charge" {
			if shot.Y <= chargeDetonationY {
				killed := m.blastLocked(shot.X, chargeDetonationY, 0.26, chargeKillLimit)
				m.last = fmt.Sprintf("charge detonated: %d invaders", killed)
				continue
			}
			keptPlayer = append(keptPlayer, shot)
			continue
		}
		if shot.Kind != "charge" && m.hitShieldLocked(shot.X, prevY, shot.Y, radius) {
			continue
		}
		if m.ufo != nil && m.ufo.Alive && math.Abs(m.ufo.X-shot.X) < 0.045+radius && between(m.ufo.Y, prevY, shot.Y, 0.018+radius) {
			score := ufoScore(m.seq)
			m.addScoreLocked(score, m.ufo.X, m.ufo.Y)
			m.ufos++
			m.ufo = nil
			m.last = "bonus ufo hit"
			if !shot.Pierce {
				continue
			}
		}
		hit := false
		for i := range m.invaders {
			inv := &m.invaders[i]
			if !inv.Alive {
				continue
			}
			if math.Abs(inv.X-shot.X) < 0.025+radius && between(inv.Y, prevY, shot.Y, 0.024+radius) {
				inv.Health--
				m.hits++
				if inv.Health <= 0 {
					score := scoreFor(inv.Kind)
					m.killInvaderLocked(i)
					m.addScoreLocked(score, inv.X, inv.Y)
					m.last = "invader destroyed"
				} else {
					m.last = "invader damaged"
				}
				hit = true
				break
			}
		}
		if (!hit || shot.Pierce) && shot.Y > -0.05 {
			keptPlayer = append(keptPlayer, shot)
		}
	}
	m.playerShots = keptPlayer

	keptEnemy := m.enemyShots[:0]
	for _, shot := range m.enemyShots {
		prevY := shot.Y - shot.VY*0.05
		if m.hitShieldLocked(shot.X, prevY, shot.Y, bulletRadius(shot)) {
			continue
		}
		if math.Abs(shot.X-m.shipX) < 0.035 && shot.Y > 0.82 && shot.Y < 0.91 {
			m.lives--
			m.moveDir = 0
			m.last = "ship hit"
			continue
		}
		if shot.Y < 1.05 {
			keptEnemy = append(keptEnemy, shot)
		}
	}
	m.enemyShots = keptEnemy
}

func (m *Model) blastLocked(x, y, radius float64, limit int) int {
	type candidate struct {
		idx  int
		dist float64
	}
	hits := make([]candidate, 0, limit)
	for i := range m.invaders {
		inv := m.invaders[i]
		if !inv.Alive {
			continue
		}
		dist := math.Hypot(inv.X-x, inv.Y-y)
		if dist <= radius {
			hits = append(hits, candidate{idx: i, dist: dist})
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].dist < hits[j].dist })
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	for _, hit := range hits {
		inv := m.invaders[hit.idx]
		score := scoreFor(inv.Kind)
		m.killInvaderLocked(hit.idx)
		m.addScoreLocked(score, inv.X, inv.Y)
	}
	for i := range m.shields {
		b := &m.shields[i]
		if b.Health <= 0 {
			continue
		}
		if math.Hypot(b.X-x, b.Y-y) <= radius*0.65 {
			b.Health = 0
			m.addShieldFlashLocked(b.X, b.Y)
		}
	}
	return len(hits)
}

func (m *Model) killInvaderLocked(i int) {
	inv := &m.invaders[i]
	if !inv.Alive {
		return
	}
	inv.Alive = false
	inv.Health = 0
	m.destroyed++
	m.explosions = append(m.explosions, InvaderExplosion{
		ID:   fmt.Sprintf("%s-%d", inv.ID, m.seq),
		X:    inv.X,
		Y:    inv.Y,
		Kind: inv.Kind,
	})
}

func (m *Model) addScoreLocked(value int, x, y float64) {
	m.score += value
	m.addScorePopupLocked(x, y, value)
}

func (m *Model) addScorePopupLocked(x, y float64, value int) {
	m.scorePopups = append(m.scorePopups, ScorePopup{
		ID:    fmt.Sprintf("score-%d-%d", m.seq, len(m.scorePopups)),
		X:     x,
		Y:     y,
		Value: value,
	})
}

func (m *Model) addShieldFlashLocked(x, y float64) {
	m.shieldFlashes = append(m.shieldFlashes, ShieldFlash{
		ID: fmt.Sprintf("shield-%d-%d", m.seq, len(m.shieldFlashes)),
		X:  x,
		Y:  y,
	})
}

func (m *Model) hitShieldLocked(x, y0, y1, radius float64) bool {
	for i := range m.shields {
		b := &m.shields[i]
		if b.Health <= 0 {
			continue
		}
		if math.Abs(b.X-x) < 0.019+radius && between(b.Y, y0, y1, 0.020+radius) {
			b.Health--
			m.addShieldFlashLocked(b.X, b.Y)
			return true
		}
	}
	return false
}

func (m *Model) pruneBulletsLocked() {
	player := m.playerShots[:0]
	for _, shot := range m.playerShots {
		if shot.Y > -0.05 {
			player = append(player, shot)
		}
	}
	m.playerShots = player
	enemy := m.enemyShots[:0]
	for _, shot := range m.enemyShots {
		if shot.Y < 1.05 {
			enemy = append(enemy, shot)
		}
	}
	m.enemyShots = enemy
}

func (m *Model) pruneExplosionsLocked() {
	explosions := m.explosions[:0]
	for _, exp := range m.explosions {
		if exp.Age < eventLifetime {
			explosions = append(explosions, exp)
		}
	}
	m.explosions = explosions
}

func (m *Model) pruneEventsLocked() {
	scorePopups := m.scorePopups[:0]
	for _, popup := range m.scorePopups {
		if popup.Age < eventLifetime {
			scorePopups = append(scorePopups, popup)
		}
	}
	m.scorePopups = scorePopups

	shieldFlashes := m.shieldFlashes[:0]
	for _, flash := range m.shieldFlashes {
		if flash.Age < 0.36 {
			shieldFlashes = append(shieldFlashes, flash)
		}
	}
	m.shieldFlashes = shieldFlashes

	nukeBlasts := m.nukeBlasts[:0]
	for _, blast := range m.nukeBlasts {
		if blast.Age < 1.25 {
			nukeBlasts = append(nukeBlasts, blast)
		}
	}
	m.nukeBlasts = nukeBlasts
}

func (m *Model) finishLocked() {
	if m.status == "game-over" {
		return
	}
	m.status = "game-over"
	m.finished = m.now()
	if m.player != "" {
		duration := m.finished.Sub(m.started).Milliseconds()
		if m.score > 0 {
			entry := ScoreEntry{
				Name:     m.player,
				Score:    m.score,
				Wave:     m.wave,
				Duration: duration,
				At:       m.finished,
			}
			m.leaderboard = append(m.leaderboard, entry)
			sortScores(m.leaderboard)
			if len(m.leaderboard) > 10 {
				m.leaderboard = m.leaderboard[:10]
			}
			_ = saveScores(m.scorePath, m.leaderboard)
		}
		m.updateStatsLocked(duration)
	}
	if m.last != "base line breached" && m.last != "ship hit" {
		m.last = "game over"
	}
}

func (m *Model) stateLocked() State {
	inv := append([]Invader(nil), m.invaders...)
	explosions := append([]InvaderExplosion(nil), m.explosions...)
	scorePopups := append([]ScorePopup(nil), m.scorePopups...)
	shieldFlashes := append([]ShieldFlash(nil), m.shieldFlashes...)
	nukeBlasts := append([]NukeBlast(nil), m.nukeBlasts...)
	playerShots := append([]Bullet(nil), m.playerShots...)
	enemyShots := append([]Bullet(nil), m.enemyShots...)
	shields := append([]ShieldBlock(nil), m.shields...)
	var ufo *BonusUFO
	if m.ufo != nil {
		copy := *m.ufo
		ufo = &copy
	}
	board := append([]ScoreEntry(nil), m.leaderboard...)
	daily := filterScoresSince(m.leaderboard, m.now().Add(-24*time.Hour), 10)
	weekly := filterScoresSince(m.leaderboard, m.now().Add(-7*24*time.Hour), 10)
	weaponLevel, weaponName := m.weaponLocked()
	stats := m.currentStatsLocked()
	return State{
		Seq:               m.seq,
		Status:            m.status,
		Player:            m.player,
		Score:             m.score,
		Lives:             maxInt(0, m.lives),
		Wave:              m.wave,
		ShipX:             m.shipX,
		Direction:         m.moveDir,
		Invaders:          inv,
		Explosions:        explosions,
		ScorePopups:       scorePopups,
		ShieldFlashes:     shieldFlashes,
		NukeBlasts:        nukeBlasts,
		PlayerShots:       playerShots,
		EnemyShots:        enemyShots,
		Shields:           shields,
		UFO:               ufo,
		BaseLine:          baseLine,
		WeaponLevel:       weaponLevel,
		WeaponName:        weaponName,
		Charges:           m.availableChargesLocked(),
		Nukes:             m.availableNukesLocked(),
		Leaderboard:       board,
		DailyLeaderboard:  daily,
		WeeklyLeaderboard: weekly,
		PlayerStats:       stats,
		Accuracy:          accuracyPercent(m.hits, m.shotsFired),
		Destroyed:         m.destroyed,
		LastAction:        m.last,
		LastSource:        m.source,
		StartedMs:         unixMilliOrZero(m.started),
		FinishedMs:        unixMilliOrZero(m.finished),
		PromptName:        m.status == "ready" || m.status == "name-required",
		InvaderPhase:      m.phase,
	}
}

func (m *Model) aliveCountLocked() int {
	count := 0
	for _, inv := range m.invaders {
		if inv.Alive {
			count++
		}
	}
	return count
}

func (m *Model) frontInvadersLocked() []Invader {
	frontByCol := map[int]Invader{}
	for _, inv := range m.invaders {
		if !inv.Alive {
			continue
		}
		col := int(math.Round((inv.X - 0.16) / 0.068))
		cur, ok := frontByCol[col]
		if !ok || inv.Y > cur.Y {
			frontByCol[col] = inv
		}
	}
	front := make([]Invader, 0, len(frontByCol))
	for _, inv := range frontByCol {
		front = append(front, inv)
	}
	sort.Slice(front, func(i, j int) bool { return front[i].X < front[j].X })
	return front
}

func (m *Model) invadersReachedBaseLocked() bool {
	for _, inv := range m.invaders {
		if inv.Alive && inv.Y > baseLine {
			return true
		}
	}
	return false
}

func (m *Model) updateStatsLocked(duration int64) {
	if m.stats == nil {
		m.stats = map[string]PlayerStats{}
	}
	stats := m.stats[m.player]
	stats.Name = m.player
	stats.Games++
	stats.LastScore = m.score
	stats.LastDuration = duration
	stats.Destroyed += m.destroyed
	stats.ShotsFired += m.shotsFired
	stats.Hits += m.hits
	stats.UFOs += m.ufos
	stats.ChargesUsed += m.usedCharges
	stats.NukesUsed += m.usedNukes
	if m.score > stats.BestScore {
		stats.BestScore = m.score
	}
	if m.wave > stats.HighestWave {
		stats.HighestWave = m.wave
	}
	m.stats[m.player] = stats
	_ = saveStats(m.statsPath, m.stats)
}

func (m *Model) currentStatsLocked() PlayerStats {
	if m.player == "" {
		return PlayerStats{}
	}
	stats := m.stats[m.player]
	stats.Name = m.player
	stats.LastScore = m.score
	if m.score > stats.BestScore {
		stats.BestScore = m.score
	}
	if m.wave > stats.HighestWave {
		stats.HighestWave = m.wave
	}
	stats.Destroyed += m.destroyed
	stats.ShotsFired += m.shotsFired
	stats.Hits += m.hits
	stats.UFOs += m.ufos
	stats.ChargesUsed += m.usedCharges
	stats.NukesUsed += m.usedNukes
	return stats
}

func makeShields() []ShieldBlock {
	var blocks []ShieldBlock
	for _, cx := range []float64{0.2, 0.4, 0.6, 0.8} {
		for row := 0; row < 3; row++ {
			for col := -2; col <= 2; col++ {
				if row == 2 && col == 0 {
					continue
				}
				blocks = append(blocks, ShieldBlock{
					X:      cx + float64(col)*0.018,
					Y:      0.72 + float64(row)*0.018,
					Health: 3,
				})
			}
		}
	}
	return blocks
}

func rowKind(row int) int {
	if row == 0 {
		return 3
	}
	if row < 3 {
		return 2
	}
	return 1
}

func scoreFor(kind int) int {
	switch kind {
	case 3:
		return 30
	case 2:
		return 20
	default:
		return 10
	}
}

func bulletRadius(shot Bullet) float64 {
	if shot.Radius > 0 {
		return shot.Radius
	}
	return 0.010
}

func (m *Model) weaponLocked() (int, string) {
	switch {
	case m.score >= 500:
		return 3, "wide ray"
	case m.score >= 250:
		return 2, "twin laser"
	default:
		return 1, "single laser"
	}
}

func (m *Model) availableChargesLocked() int {
	unlocked := m.score / 750
	if unlocked <= m.usedCharges {
		return 0
	}
	return unlocked - m.usedCharges
}

func (m *Model) availableNukesLocked() int {
	unlocked := m.score / 1000
	if unlocked <= m.usedNukes {
		return 0
	}
	return unlocked - m.usedNukes
}

func invaderSpeed(wave, alive int) float64 {
	waveBoost := math.Min(float64(wave-1)*0.0065, 0.052)
	pressure := math.Pow(float64(55-alive)/55, 1.25) * 0.072
	return 0.028 + waveBoost + pressure
}

func enemyCadence(wave, alive int) time.Duration {
	ms := 1120 - wave*70 - (55-alive)*7
	if ms < 300 {
		ms = 300
	}
	return time.Duration(ms) * time.Millisecond
}

func ufoCadence(wave int) time.Duration {
	ms := 11500 - wave*350
	if ms < 6500 {
		ms = 6500
	}
	return time.Duration(ms) * time.Millisecond
}

func ufoScore(seq uint64) int {
	switch seq % 3 {
	case 0:
		return 300
	case 1:
		return 150
	default:
		return 100
	}
}

func between(v, a, b, margin float64) bool {
	lo := math.Min(a, b) - margin
	hi := math.Max(a, b) + margin
	return v >= lo && v <= hi
}

func cleanSource(source string) string {
	source = strings.TrimSpace(source)
	if source == "" {
		return "go"
	}
	return source
}

func cleanName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if len(name) > 18 {
		name = name[:18]
	}
	return strings.ToUpper(name)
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

func unixMilliOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func loadScores(path string) []ScoreEntry {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var scores []ScoreEntry
	if json.Unmarshal(b, &scores) != nil {
		return nil
	}
	sortScores(scores)
	if len(scores) > 10 {
		scores = scores[:10]
	}
	return scores
}

func filterScoresSince(scores []ScoreEntry, since time.Time, limit int) []ScoreEntry {
	filtered := make([]ScoreEntry, 0, minInt(len(scores), limit))
	for _, score := range scores {
		if score.At.Before(since) {
			continue
		}
		filtered = append(filtered, score)
		if limit > 0 && len(filtered) >= limit {
			break
		}
	}
	return filtered
}

func saveScores(path string, scores []ScoreEntry) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(scores, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func statsPathFor(scorePath string) string {
	if scorePath == "" {
		return ""
	}
	ext := filepath.Ext(scorePath)
	if ext == "" {
		return scorePath + ".stats.json"
	}
	return strings.TrimSuffix(scorePath, ext) + ".stats" + ext
}

func loadStats(path string) map[string]PlayerStats {
	stats := map[string]PlayerStats{}
	if path == "" {
		return stats
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return stats
	}
	_ = json.Unmarshal(b, &stats)
	return stats
}

func saveStats(path string, stats map[string]PlayerStats) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(stats, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func sortScores(scores []ScoreEntry) {
	sort.Slice(scores, func(i, j int) bool {
		if scores[i].Score == scores[j].Score {
			return scores[i].At.After(scores[j].At)
		}
		return scores[i].Score > scores[j].Score
	})
}

func accuracyPercent(hits, shots int) int {
	if shots <= 0 {
		return 0
	}
	return int(math.Round(float64(hits) / float64(shots) * 100))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
