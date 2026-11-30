package buddy

import (
	"math"
	"testing"
)

func testModel() *Model {
	s := DefaultSettings()
	s.FocusMin = 1
	s.BreakMin = 1
	s.LongMin = 2
	s.WaterMin = 0
	s.StretchMin = 0
	return NewModel(1, Cat, s)
}
func advance(m *Model, secs int) {
	for i := 0; i < secs*10; i++ {
		m.Update(0.1)
	}
}
func TestTimer(t *testing.T) {
	m := testModel()
	m.Start()
	advance(m, 30)
	if math.Abs(m.remain-30) > 0.01 {
		t.Fatal(m.remain)
	}
	m.TogglePause()
	advance(m, 20)
	if math.Abs(m.remain-30) > 0.01 {
		t.Fatal("paused timer moved")
	}
	m.TogglePause()
	advance(m, 31)
	if m.Mode() != Break || m.Stats.Sessions != 1 {
		t.Fatal(m.Mode(), m.Stats)
	}
	m.Reset()
	if m.Mode() != Idle || m.cycle != 0 {
		t.Fatal("reset")
	}
}
func TestLongBreak(t *testing.T) {
	m := testModel()
	m.Set.Cycles = 2
	m.Start()
	advance(m, 61)
	advance(m, 61)
	advance(m, 61)
	if m.Mode() != LongBreak || m.Stats.Sessions != 2 {
		t.Fatal(m.Mode(), m.Stats)
	}
}
func TestManualNext(t *testing.T) {
	m := testModel()
	m.Set.AutoNext = false
	m.Start()
	advance(m, 61)
	if m.Mode() != Break || !m.Paused() {
		t.Fatal("must pause at phase boundary")
	}
}
func TestSkipNotCounted(t *testing.T) {
	m := testModel()
	m.Start()
	m.Skip()
	if m.Mode() != Break || m.Stats.Sessions != 0 {
		t.Fatal("skip counted")
	}
}
func TestReminders(t *testing.T) {
	m := testModel()
	m.Set.WaterMin = 1
	m.Set.StretchMin = 1
	advance(m, 61)
	if !m.WaterDue() || !m.StretchDue() {
		t.Fatal("not due")
	}
	m.Stretch()
	if m.StretchDue() || !m.WaterDue() || m.Stats.Stretch != 1 || m.Stats.Cups != 0 {
		t.Fatal("wrong acknowledgement")
	}
	m.Click()
	if m.WaterDue() || m.Stats.Cups != 1 {
		t.Fatal("click did not log water")
	}
	m.Set.WaterMin = 0
	advance(m, 100)
	if m.WaterDue() {
		t.Fatal("off reminder")
	}
}
func TestRender(t *testing.T) {
	for k := Kind(0); k < NumKinds; k++ {
		m := testModel()
		m.Kind = k
		m.Start()
		r := NewRenderer(1, 0.8)
		for phase := 0; phase < 4; phase++ {
			m.Update(2)
			if phase == 1 {
				m.Skip()
			}
			if phase == 2 {
				m.Set.WaterMin = 1
				m.Update(60)
			}
			if phase == 3 {
				m.Drink()
				m.Set.StretchMin = 1
				m.Update(60)
			}
			im := r.Render(m.Scene())
			n := 0
			for i := 3; i < len(im.Pix); i += 4 {
				if im.Pix[i] > 0 {
					n++
				}
			}
			if n < 3000 {
				t.Fatalf("kind %d phase %d blank: %d", k, phase, n)
			}
		}
	}
}

func TestDisablePendingReminder(t *testing.T) {
	m := testModel()
	m.Set.WaterMin = 1
	m.Set.StretchMin = 1
	advance(m, 61)
	m.Set.WaterMin = 0
	m.Set.StretchMin = 0
	m.Update(.1)
	if m.WaterDue() || m.StretchDue() {
		t.Fatal("disabled reminder still due")
	}
}

func TestInvalidInput(t *testing.T) {
	m := NewModel(1, 999, Settings{})
	if m.Kind != Cat || m.Set.FocusMin != 25 {
		t.Fatal("invalid config not normalized")
	}
	m.Start()
	before := m.Remaining()
	for _, dt := range []float64{-1, 0, math.NaN(), math.Inf(1)} {
		if len(m.Update(dt)) != 0 || m.Remaining() != before {
			t.Fatal("bad delta changed model")
		}
	}
}
func TestReminderOnlyOnce(t *testing.T) {
	m := testModel()
	m.Set.WaterMin = 1
	events := 0
	for i := 0; i < 1800; i++ {
		for _, e := range m.Update(.1) {
			if e.Kind == WaterDue {
				events++
			}
		}
	}
	if events != 1 {
		t.Fatal(events)
	}
	m.Drink()
	advance(m, 61)
	if !m.WaterDue() {
		t.Fatal("reminder did not repeat after acknowledgment")
	}
}
