BINARY     := qe
BUILD_FILE := .buildnum
GO         ?= go
PREFIX     ?= /usr/local
BINDIR     ?= $(PREFIX)/bin
INSTALL    ?= install
SUDO       ?= sudo

.PHONY: build run test vet fmt install clean

# Baut die Binary und erhöht die Build-Nummer nur bei Erfolg.
build:
	@n=$$(cat $(BUILD_FILE) 2>/dev/null || echo 0); \
	case "$$n" in ''|*[!0-9]*) n=0;; esac; \
	n=$$((n + 1)); \
	$(GO) build -buildvcs=false -ldflags "-X main.buildNumber=$$n" -o $(BINARY) . || exit 1; \
	printf '%s\n' "$$n" > $(BUILD_FILE); \
	echo "built $(BINARY) (build $$n)"

run: build
	./$(BINARY)

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w main.go main_test.go

install: build
	$(SUDO) $(INSTALL) -m 0755 $(BINARY) $(DESTDIR)$(BINDIR)/$(BINARY)

clean:
	rm -f $(BINARY)
