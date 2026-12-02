SHELL := /bin/sh
GO ?= go
# nativeView lives two levels up (ai_tools/nativeView); its shared lib is
# prebuilt at build-go-shared and linked via -lnativeview + rpath.
NV_DIR := $(abspath ../../nativeView)
NV_BUILD := $(NV_DIR)/build-go-shared
BIN := bin/ytgui
PKG := ./cmd/ytgui
MAX_LINES := 800

export CGO_LDFLAGS := -L$(NV_BUILD) -Wl,-rpath,$(NV_BUILD)

.PHONY: build run vet fmt test check-lines nv-lib clean

build:
	@mkdir -p bin
	CGO_LDFLAGS="$(CGO_LDFLAGS)" $(GO) build -o $(BIN) $(PKG)

run: build
	./$(BIN)

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...
	node --test "static/js/test/*.test.mjs"

fmt:
	gofmt -w .

check-lines:
	@fail=0; \
	for f in $$(find . -type f \( -name '*.go' -o -name '*.js' -o -name '*.css' -o -name '*.html' \) -not -path './bin/*' -not -path './.git/*' -not -path './data/*'); do \
	  n=$$(wc -l < "$$f"); \
	  if [ "$$n" -ge $(MAX_LINES) ]; then echo "  $$n  $$f"; fail=1; fi; \
	done; \
	if [ "$$fail" -eq 1 ]; then echo "check-lines: FAILED (>= $(MAX_LINES) lines)"; exit 1; fi; \
	echo "check-lines: OK (all files < $(MAX_LINES) lines)"

nv-lib:
	cmake -S $(NV_DIR) -B $(NV_BUILD) -DNV_BUILD_SHARED=ON -DNV_BUILD_TESTS=OFF \
	  -DNV_ENFORCE_FILE_LIMITS=OFF -DCMAKE_BUILD_TYPE=Release
	cmake --build $(NV_BUILD) --target nativeview_shared -j8

clean:
	rm -rf bin
