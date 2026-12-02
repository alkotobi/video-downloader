package extractor

import (
	"context"
	"net/url"
	"testing"

	"mdl/internal/core"
)

type fakeExtractor struct {
	name  string
	match bool
	score int
}

func (f *fakeExtractor) Name() string        { return f.name }
func (f *fakeExtractor) Match(*url.URL) bool { return f.match }
func (*fakeExtractor) Extract(context.Context, string, *Deps) (*core.Result, error) {
	return nil, nil
}

func TestRegistryRouteOrder(t *testing.T) {
	t.Parallel()
	r := new(Registry)
	first := &fakeExtractor{name: "first", match: true}
	second := &fakeExtractor{name: "second", match: true}
	r.Register(first)
	r.Register(second)
	got, err := r.Route(&url.URL{Scheme: "https", Host: "example.com"})
	if err != nil || got.Name() != "first" {
		t.Fatalf("Route = %v, %v; want first", got, err)
	}
}

func TestRegistryGenericLast(t *testing.T) {
	t.Parallel()
	r := new(Registry)
	r.Register(&fakeExtractor{name: "generic", match: true})
	r.Register(&fakeExtractor{name: "site", match: true})
	got, err := r.Route(&url.URL{Scheme: "https", Host: "example.com"})
	if err != nil || got.Name() != "site" {
		t.Fatalf("Route = %v, %v; want site", got, err)
	}
}

func TestRegistryDuplicatePanics(t *testing.T) {
	t.Parallel()
	r := new(Registry)
	r.Register(&fakeExtractor{name: "dup"})
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate registration should panic")
		}
	}()
	r.Register(&fakeExtractor{name: "dup"})
}

func TestRegistryUnsupported(t *testing.T) {
	t.Parallel()
	r := new(Registry)
	if _, err := r.Route(&url.URL{Scheme: "https", Host: "example.com"}); err != core.ErrUnsupportedURL {
		t.Fatalf("Route error = %v, want ErrUnsupportedURL", err)
	}
}

func TestNormalizeURL(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"https://WWW.Example.com/Watch":  "https://example.com/Watch",
		"https://m.example.com/v/1":      "https://example.com/v/1",
		"https://mobile.example.com/v/1": "https://example.com/v/1",
	}
	for in, want := range cases {
		u, err := url.Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		if got := NormalizeURL(u); got.String() != want {
			t.Errorf("NormalizeURL(%q) = %q, want %q", in, got, want)
		}
	}
}
