PROG    := bpm
GOARCH  ?= $(shell go env GOARCH)
OUTPUT  ?= $(PROG)
BINDIR  ?= $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin)

# Capture uses Core Audio through cgo, and process taps need macOS 14.2.
export GOOS        := darwin
export CGO_ENABLED := 1
export CGO_CFLAGS  := -O2 -g -mmacosx-version-min=14.2
export CGO_LDFLAGS := -O2 -g -mmacosx-version-min=14.2

.PHONY: all build test fmt clean install

all: build

build:
	GOARCH=$(GOARCH) go build -ldflags="-w -s" -o $(OUTPUT) ./cmd/bpm

test:
	go vet ./...
	go test ./...

fmt:
	go fmt ./...

clean:
	rm -f $(PROG) $(PROG)-*

install:
	mkdir -p "$(BINDIR)"
	$(MAKE) build OUTPUT="$(BINDIR)/$(PROG)"
