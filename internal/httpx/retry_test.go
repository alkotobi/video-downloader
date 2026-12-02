package httpx

import (
	"testing"
	"time"
)

func TestShouldRetry(t *testing.T) {
	t.Parallel()
	for _, status := range []int{408, 425, 429, 500, 502, 503, 504} {
		if !shouldRetry(status) {
			t.Errorf("shouldRetry(%d) = false, want true", status)
		}
	}
	for _, status := range []int{200, 400, 401, 403, 404, 410, 451} {
		if shouldRetry(status) {
			t.Errorf("shouldRetry(%d) = true, want false", status)
		}
	}
}

func TestBackoffWithinBounds(t *testing.T) {
	t.Parallel()
	const base, cap = 500 * time.Millisecond, 30 * time.Second
	for attempt := 0; attempt < 8; attempt++ {
		d := backoff(attempt, base, cap, func() float64 { return 1 })
		if d < 0 || d > cap {
			t.Fatalf("backoff(%d) = %v, outside [0,%v]", attempt, d, cap)
		}
	}
	if backoff(0, base, cap, func() float64 { return 0 }) != 0 {
		t.Fatal("zero jitter should yield zero delay")
	}
}
