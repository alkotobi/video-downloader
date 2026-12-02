// Package jsrt provides a sandboxed JavaScript runtime for signature solvers.
package jsrt

import (
	"fmt"
	"time"

	"github.com/dop251/goja"
)

// Runtime wraps a goja VM with an execution deadline. The VM has no access to
// the filesystem, network, or Go's os/network packages.
type Runtime struct {
	vm      *goja.Runtime
	timeout time.Duration
}

// New returns a Runtime with a five-second execution limit.
func New() *Runtime {
	return NewWithTimeout(5 * time.Second)
}

// NewWithTimeout returns a Runtime with an explicit execution limit.
func NewWithTimeout(timeout time.Duration) *Runtime {
	return &Runtime{vm: goja.New(), timeout: timeout}
}

// RunString executes src and returns its final value. It returns an error when
// the source is invalid or exceeds the runtime deadline.
func (r *Runtime) RunString(src string) (goja.Value, error) {
	timer := time.AfterFunc(r.timeout, func() { r.vm.Interrupt("execution timed out") })
	defer timer.Stop()
	value, err := r.vm.RunString(src)
	if err != nil {
		return nil, fmt.Errorf("evaluate JavaScript: %w", err)
	}
	return value, nil
}

// Set binds a Go value as a global variable in the sandbox.
func (r *Runtime) Set(name string, value any) error {
	return r.vm.Set(name, value)
}
