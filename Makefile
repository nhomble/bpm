PROG := bpm

# Build for this machine unless told otherwise.
export GOOS   ?= $(shell go env GOOS)
export GOARCH ?= $(shell go env GOARCH)

ifeq ($(GOOS),windows)
EXE := .exe
endif
OUTPUT ?= $(PROG)$(EXE)

# Capture on a Mac uses Core Audio through cgo, and process taps need macOS 14.2.
ifeq ($(GOOS),darwin)
export CGO_ENABLED := 1
export CGO_CFLAGS  := -O2 -g -mmacosx-version-min=14.2
export CGO_LDFLAGS := -O2 -g -mmacosx-version-min=14.2
endif

.PHONY: all build test fmt clean install

all: build

build:
	go build -ldflags="-w -s" -o "$(OUTPUT)" ./cmd/bpm

test:
	go vet ./...
	go test ./...

fmt:
	go fmt ./...

clean:
	rm -f $(PROG) $(PROG).exe $(PROG)-*

install:
	go install -ldflags="-w -s" ./cmd/bpm
