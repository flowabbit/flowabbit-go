package runtime

// FakeClock is a deterministic Clock used by tests in this package and
// across the wrapper.
type FakeClock struct {
	NowSeconds float64
	Sleeps     []float64
}

// NewFakeClock returns a FakeClock anchored at 1.7e9 (~2023-11-15).
func NewFakeClock() *FakeClock {
	return &FakeClock{NowSeconds: 1_700_000_000.0}
}

// Now returns the current epoch time as set on the fake.
func (f *FakeClock) Now() float64 { return f.NowSeconds }

// Sleep records the requested duration and advances the clock.
func (f *FakeClock) Sleep(seconds float64) {
	f.Sleeps = append(f.Sleeps, seconds)
	f.NowSeconds += seconds
}

// Advance moves the clock forward without recording a sleep.
func (f *FakeClock) Advance(seconds float64) { f.NowSeconds += seconds }
