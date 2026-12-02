package jsrt_test

import (
	"strings"
	"testing"
	"time"

	"mdl/internal/jsrt"
)

func TestRunString(t *testing.T) {
	t.Parallel()
	value, err := jsrt.New().RunString(`(function(x){ return x * 2; })(21)`)
	if err != nil {
		t.Fatalf("RunString = %v", err)
	}
	if value.ToInteger() != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
}

func TestTimeout(t *testing.T) {
	t.Parallel()
	_, err := jsrt.NewWithTimeout(50 * time.Millisecond).RunString(`while (true) {}`)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("RunString(loop) = %v, want timeout error", err)
	}
}
