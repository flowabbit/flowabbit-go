package runtime

import "time"

// Clock is the pluggable time source. Production uses SystemClock; tests
// inject a fake (see FakeClock).
//
// Surface kept intentionally minimal (Now + Sleep), matching the Python,
// PHP and Java SDKs.
type Clock interface {
	// Now returns the current epoch time as a float (seconds).
	Now() float64
	// Sleep blocks for the given duration. Non-positive is a no-op.
	Sleep(seconds float64)
}

// SystemClock wraps time.Now and time.Sleep.
type SystemClock struct{}

// Now returns the current epoch time in seconds (with sub-second precision).
func (SystemClock) Now() float64 {
	return float64(time.Now().UnixNano()) / 1e9
}

// Sleep blocks the current goroutine for the given duration.
func (SystemClock) Sleep(seconds float64) {
	if seconds <= 0 {
		return
	}
	time.Sleep(time.Duration(seconds * float64(time.Second)))
}
