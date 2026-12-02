PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
DESTDIR ?=
INSTALL ?= install
BINARY := bin/netris-rematch

.PHONY: build run install uninstall test check clean

build:
	mkdir -p bin
	go build -trimpath -o "$(BINARY)" ./cmd/netris-rematch

run: build
	./$(BINARY)

install: build
	$(INSTALL) -d "$(DESTDIR)$(BINDIR)"
	$(INSTALL) -m 755 "$(BINARY)" "$(DESTDIR)$(BINDIR)/netris-rematch"

uninstall:
	rm -f "$(DESTDIR)$(BINDIR)/netris-rematch"

test:
	go test -race ./...

check: test
	go vet ./...

clean:
	rm -f "$(BINARY)"
