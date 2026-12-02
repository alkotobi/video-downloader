package extractor

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"

	"mdl/internal/core"
)

// Registry is a thread-safe ordered set of extractors.
type Registry struct {
	mu    sync.RWMutex
	items []Extractor
}

var defaultRegistry = &Registry{}

// Register adds an extractor to the process-wide registry. Registration order
// is priority; duplicate names are programmer errors and panic at init.
func Register(e Extractor) { defaultRegistry.Register(e) }

// Register adds an extractor to this registry.
func (r *Registry) Register(e Extractor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.items {
		if existing.Name() == e.Name() {
			panic("duplicate extractor: " + e.Name())
		}
	}
	r.items = append(r.items, e)
}

// Route returns the highest-priority extractor matching u.
// The generic extractor is only considered when no site-specific one matches.
func Route(u *url.URL) (Extractor, error) { return defaultRegistry.Route(u) }

// Route returns the highest-priority extractor matching u in this registry.
func (r *Registry) Route(u *url.URL) (Extractor, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	normalized := NormalizeURL(u)
	var generic Extractor
	for _, e := range r.items {
		if e.Name() == "generic" || e.Name() == "generic_html" {
			generic = e
			continue
		}
		if e.Match(normalized) {
			return e, nil
		}
	}
	if generic != nil && generic.Match(normalized) {
		return generic, nil
	}
	return nil, core.ErrUnsupportedURL
}

// ByName returns the registered extractor with the given name, if any.
func ByName(name string) Extractor { return defaultRegistry.ByName(name) }

// ByName returns the named extractor from this registry.
func (r *Registry) ByName(name string) Extractor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, e := range r.items {
		if e.Name() == name {
			return e
		}
	}
	return nil
}

// All returns a snapshot of registered extractors in priority order.
func All() []Extractor { return defaultRegistry.All() }

// All returns a snapshot of this registry's extractors.
func (r *Registry) All() []Extractor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Extractor(nil), r.items...)
}

// NormalizeURL lowercases the host and strips www./m./mobile. prefixes for
// matching. The input URL is not modified.
func NormalizeURL(u *url.URL) *url.URL {
	if u == nil {
		return &url.URL{}
	}
	copy := *u
	host, port, err := net.SplitHostPort(strings.ToLower(copy.Host))
	if err != nil {
		host = strings.ToLower(copy.Host)
	}
	for _, prefix := range []string{"www.", "m.", "mobile."} {
		if strings.HasPrefix(host, prefix) {
			host = strings.TrimPrefix(host, prefix)
			break
		}
	}
	if port != "" {
		host = fmt.Sprintf("%s:%s", host, port)
	}
	copy.Host = host
	return &copy
}
