// Package buddy holds the platform independent part of Lumio Focus Buddy:
// the pomodoro and reminder logic, the pet animation and the vector renderer.
package buddy

import (
	"fmt"
	"math"
	"math/rand"
)

// Kind picks the character.
type Kind int

const (
	Cat Kind = iota
	Bunny
	Panda
	Robot
	Ghost
	Penguin
	Frog
	Axolotl
	NumKinds
)

// Names are the menu labels.
var Names = [NumKinds]string{"Cat", "Bunny", "Panda", "Robot", "Ghost", "Penguin", "Frog", "Axolotl"}

// Mode is what the timer is doing.
type Mode int

const (
	Idle Mode = iota
	Focus
	Break
	LongBreak
)

// Note is a floating confetti piece or heart.
type Note struct {
	X, Y, VX, VY, Age float64
	Shape             int // 0 note, 1 beamed, 2 heart, 3 star
	Col               int
}

// Pose is everything the renderer needs for the pet.
type Pose struct {
	Kind     Kind
	Jump     float64
	Squash   float64
	Lean     float64
	ArmL     float64
	ArmR     float64
	Turn     float64
	Mouth    float64
	Eyes     int
	Pulse    float64
	Tail     float64
	Level    float64
	Sleeping bool
	Prop     int // 1 water drop in hand
}

// Hud is the timer bubble above the pet.
type Hud struct {
	Show     bool
	Icon     int // 0 tomato, 1 coffee, 2 water drop, 3 stretch, 4 check
	Secs     int
	Progress float64 // 0..1 of the session still left
	Paused   bool
	Dots     int // sessions done in the current cycle of Cycles
	Cycles   int
	Alert    bool // water or stretch reminder is showing (no timer digits)
}

// Scene is a full frame.
type Scene struct {
	Poses []Pose
	Notes []Note
	Cheer float64
	Col   int
	Zs    float64
	Hud   Hud
}

// Settings are the user choices.
type Settings struct {
	FocusMin   int
	BreakMin   int
	LongMin    int
	Cycles     int // focus sessions before a long break
	WaterMin   int // minutes between water reminders, 0 = off
	StretchMin int // minutes between stretch reminders, 0 = off
	AutoNext   bool
}

// DefaultSettings is the classic 25/5 pomodoro with water and stretch nudges.
func DefaultSettings() Settings {
	return Settings{FocusMin: 25, BreakMin: 5, LongMin: 15, Cycles: 4, WaterMin: 45, StretchMin: 60, AutoNext: true}
}

// Stats are the per-day counters.
type Stats struct {
	Date     string
	Sessions int
	Cups     int
	Stretch  int
}

// EventKind says what just happened.
type EventKind int

const (
	FocusDone EventKind = iota + 1
	BreakDone
	WaterDue
	StretchDue
)

// Event is something the app should tell the user about.
type Event struct {
	Kind        EventKind
	Title, Text string
}

// Model is the timer and the pet. Not safe for concurrent use.
type Model struct {
	rng        *rand.Rand
	Kind       Kind
	Set        Settings
	Stats      Stats
	mode       Mode
	remain     float64
	total      float64
	paused     bool
	cycle      int // finished focus sessions in this cycle
	waterAt    float64
	stretchAt  float64
	waterDue   bool
	stretchDue bool
	cheer      float64
	t          float64
	notes      []Note
	col        int
	blinkIn    float64
	blinkT     float64
	idleT      float64
	petT       float64
}

// NewModel returns an idle model.
func NewModel(seed int64, kind Kind, set Settings) *Model {
	if kind < 0 || kind >= NumKinds {
		kind = Cat
	}
	set = ValidSettings(set)
	return &Model{rng: rand.New(rand.NewSource(seed)), Kind: kind, Set: set, blinkIn: 2.5, blinkT: -1}
}

// Mode returns the timer mode.
func (m *Model) Mode() Mode { return m.mode }

// Paused reports whether the timer is paused.
func (m *Model) Paused() bool { return m.paused }

// WaterDue and StretchDue report pending reminders.
func (m *Model) WaterDue() bool   { return m.waterDue }
func (m *Model) StretchDue() bool { return m.stretchDue }

// Remaining returns the seconds left in the current session.
func (m *Model) Remaining() int { return int(math.Ceil(m.remain)) }

// Start begins a focus session.
func (m *Model) Start() { m.Set = ValidSettings(m.Set); m.begin(Focus) }

func (m *Model) begin(md Mode) {
	m.mode, m.paused = md, false
	var mins int
	switch md {
	case Focus:
		mins = m.Set.FocusMin
	case Break:
		mins = m.Set.BreakMin
	case LongBreak:
		mins = m.Set.LongMin
	default:
		m.remain, m.total = 0, 0
		return
	}
	m.total = float64(mins) * 60
	m.remain = m.total
}

// Reset stops the timer.
func (m *Model) Reset() { m.begin(Idle); m.cycle = 0 }

// TogglePause pauses or resumes a running session.
func (m *Model) TogglePause() {
	if m.mode != Idle {
		m.paused = !m.paused
	}
}

// Skip jumps to the next phase as if the timer ran out (no stats counted for a skipped focus).
func (m *Model) Skip() {
	switch m.mode {
	case Focus:
		m.next(false)
	case Break, LongBreak:
		m.begin(Focus)
	}
}

// Click is called when the pet is clicked. It returns a short description of what it did.
func (m *Model) Click() string {
	switch {
	case m.waterDue:
		return m.Drink()
	case m.stretchDue:
		return m.Stretch()
	case m.mode == Idle:
		m.Start()
		return "Focus session started."
	default:
		m.petT = 0.8
		m.spawn(2, 2)
		return ""
	}
}

func (m *Model) spawn(n, shape int) {
	for i := 0; i < n; i++ {
		m.notes = append(m.notes, Note{
			X: 40 + m.rng.Float64()*90, Y: 60 + m.rng.Float64()*40,
			VX: (m.rng.Float64() - 0.5) * 60, VY: -(40 + m.rng.Float64()*50),
			Shape: shape, Col: m.rng.Intn(len(Palette)),
		})
	}
}

// next moves on after a session ends. counted says if a finished focus session counts.
func (m *Model) next(counted bool) {
	switch m.mode {
	case Focus:
		if counted {
			m.Stats.Sessions++
			m.cycle++
		}
		if m.cycle >= m.Set.Cycles && m.Set.Cycles > 0 {
			m.cycle = 0
			m.begin(LongBreak)
		} else {
			m.begin(Break)
		}
		if !m.Set.AutoNext && counted {
			m.paused = true
		}
	case Break, LongBreak:
		m.begin(Focus)
		if !m.Set.AutoNext {
			m.paused = true
		}
	}
}

// Update advances dt seconds and returns events the app should announce.
func (m *Model) Update(dt float64) []Event {
	var ev []Event
	if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
		return ev
	}
	m.t += dt
	m.idleT += dt
	if m.mode == Idle {
		// nothing
	} else if !m.paused {
		m.remain -= dt
		if m.remain <= 0 {
			switch m.mode {
			case Focus:
				m.next(true)
				m.cheer = 4
				m.spawn(14, []int{0, 1, 2, 3}[m.rng.Intn(4)])
				txt := fmt.Sprintf("Focus session done. Take a %d minute break.", m.Set.BreakMin)
				if m.mode == LongBreak {
					txt = fmt.Sprintf("Cycle complete! Take a long %d minute break.", m.Set.LongMin)
				}
				ev = append(ev, Event{FocusDone, "Nice work!", txt})
			default:
				m.next(false)
				ev = append(ev, Event{BreakDone, "Break over", fmt.Sprintf("Ready for the next %d minute focus session?", m.Set.FocusMin)})
			}
		}
	}
	if m.Set.WaterMin > 0 {
		m.waterAt += dt
		if !m.waterDue && m.waterAt >= float64(m.Set.WaterMin)*60 {
			m.waterDue = true
			ev = append(ev, Event{WaterDue, "Water time", "Take a few sips. Click the buddy when you drink."})
		}
	}
	if m.Set.WaterMin == 0 {
		m.waterDue = false
		m.waterAt = 0
	}
	if m.Set.StretchMin == 0 {
		m.stretchDue = false
		m.stretchAt = 0
	}
	if m.Set.StretchMin > 0 {
		m.stretchAt += dt
		if !m.stretchDue && m.stretchAt >= float64(m.Set.StretchMin)*60 {
			m.stretchDue = true
			ev = append(ev, Event{StretchDue, "Stretch time", "Stand up, roll your shoulders. Click the buddy when done."})
		}
	}
	m.cheer = math.Max(0, m.cheer-dt)
	m.petT = math.Max(0, m.petT-dt)
	k := 0
	for _, n := range m.notes {
		n.Age += dt
		n.X += n.VX * dt
		n.Y += n.VY * dt
		n.VY += 70 * dt
		if n.Age < 1.7 {
			m.notes[k] = n
			k++
		}
	}
	m.notes = m.notes[:k]
	m.blinkIn -= dt
	if m.blinkIn <= 0 && m.blinkT < 0 {
		m.blinkT, m.blinkIn = 0, 2+m.rng.Float64()*3
	}
	if m.blinkT >= 0 {
		m.blinkT += dt
		if m.blinkT > 0.13 {
			m.blinkT = -1
		}
	}
	return ev
}

// Busy reports whether a smooth animation is running.
func (m *Model) Busy() bool {
	return m.cheer > 0 || m.petT > 0 || len(m.notes) > 0 || m.waterDue || m.stretchDue || m.mode == Break || m.mode == LongBreak || (m.mode == Focus && !m.paused)
}

// IntervalMS suggests the delay until the next frame.
func (m *Model) IntervalMS() int {
	switch {
	case m.cheer > 0 || m.petT > 0 || len(m.notes) > 0:
		return 16
	case m.Busy():
		return 33
	}
	return 250
}

// Scene builds the current frame.
func (m *Model) Scene() Scene {
	p := Pose{Kind: m.Kind, Turn: 1}
	e := m.t
	h := Hud{Show: true, Cycles: m.Set.Cycles, Dots: m.cycle, Paused: m.paused}
	switch m.mode {
	case Idle:
		p.Squash = math.Sin(e*1.6) * 0.012
		p.ArmL, p.ArmR = 0.05, 0.05
		if m.blinkT >= 0 {
			p.Eyes = 2
		}
		h.Secs, h.Progress = m.Set.FocusMin*60, 1
		h.Icon = 0
	case Focus:
		h.Icon, h.Secs = 0, m.Remaining()
		h.Progress = m.remain / m.total
		p.Lean = 0.03 + math.Sin(e*0.7)*0.015
		if !m.paused {
			// typing in bursts: three seconds on, two off
			if math.Mod(e, 5) < 3 {
				p.ArmL = 0.1 + 0.28*math.Abs(math.Sin(e*9))
				p.ArmR = 0.1 + 0.28*math.Abs(math.Cos(e*9))
			} else {
				p.ArmL, p.ArmR = 0.1, 0.1
			}
		} else {
			p.Eyes, p.Sleeping = 2, true
		}
		if p.Eyes == 0 && m.blinkT >= 0 {
			p.Eyes = 2
		}
	case Break, LongBreak:
		h.Icon, h.Secs = 1, m.Remaining()
		h.Progress = m.remain / m.total
		ph := math.Mod(e*1.8, 1)
		p.Jump = math.Abs(math.Sin(math.Pi*ph)) * 12
		p.Squash = 0.06 * math.Exp(-ph*4)
		p.Lean = math.Sin(math.Pi*e*1.8) * 0.08
		p.ArmL, p.ArmR = 0.5+0.4*math.Sin(math.Pi*e*1.8), 0.5-0.4*math.Sin(math.Pi*e*1.8)
		p.Eyes, p.Mouth = 1, 0.4
		p.Tail = math.Sin(e * 5)
	}
	switch {
	case m.waterDue:
		h.Alert, h.Icon = true, 2
		ph := math.Mod(e*2, 1)
		p.Jump = math.Abs(math.Sin(math.Pi*ph)) * 14
		p.ArmR, p.ArmL = 0.85, 0.2
		p.Mouth, p.Eyes, p.Prop = 0.45, 0, 1
		p.Lean = 0.05
	case m.stretchDue:
		h.Alert, h.Icon = true, 3
		p.ArmL, p.ArmR = 1, 1
		p.Lean = math.Sin(e*2.2) * 0.14
		p.Mouth, p.Eyes = 0.5, 1
		p.Jump = math.Abs(math.Sin(e*2.2)) * 4
	}
	if m.cheer > 0 {
		p.Jump += math.Abs(math.Sin(e*8)) * 22 * math.Min(1, m.cheer)
		p.ArmL, p.ArmR = 1, 1
		p.Eyes, p.Mouth = 1, 0.8
		p.Pulse = math.Abs(math.Sin(e * 8))
		h.Icon = 4
	}
	if m.petT > 0 {
		p.Jump += math.Abs(math.Sin((1-m.petT/0.8)*math.Pi*2)) * 12
		p.Eyes, p.Mouth = 1, 0.4
	}
	if p.Eyes == 2 && !p.Sleeping && m.blinkT < 0 && m.mode != Idle && m.mode != Focus {
		p.Eyes = 0
	}
	g := 0.0
	if m.cheer > 0 {
		g = math.Min(1, m.cheer)
	}
	return Scene{Poses: []Pose{p}, Notes: m.notes, Cheer: g, Col: int(e*3) % len(Palette), Hud: h, Zs: 0}
}

// Drink acknowledges only the water reminder.
func (m *Model) Drink() string {
	if !m.waterDue {
		return ""
	}
	m.waterDue = false
	m.waterAt = 0
	m.Stats.Cups++
	m.cheer = 1.6
	m.spawn(5, 2)
	return "Cheers! Cup of water logged."
}

// Stretch acknowledges only the stretch reminder.
func (m *Model) Stretch() string {
	if !m.stretchDue {
		return ""
	}
	m.stretchDue = false
	m.stretchAt = 0
	m.Stats.Stretch++
	m.cheer = 1.6
	m.spawn(5, 3)
	return "Nice stretch!"
}

// ValidSettings bounds hand-edited configuration values.
func ValidSettings(s Settings) Settings {
	d := DefaultSettings()
	if s.FocusMin < 1 || s.FocusMin > 99 {
		s.FocusMin = d.FocusMin
	}
	if s.BreakMin < 1 || s.BreakMin > 99 {
		s.BreakMin = d.BreakMin
	}
	if s.LongMin < 1 || s.LongMin > 99 {
		s.LongMin = d.LongMin
	}
	if s.Cycles < 1 || s.Cycles > 8 {
		s.Cycles = d.Cycles
	}
	if s.WaterMin < 0 || s.WaterMin > 1440 {
		s.WaterMin = d.WaterMin
	}
	if s.StretchMin < 0 || s.StretchMin > 1440 {
		s.StretchMin = d.StretchMin
	}
	return s
}
