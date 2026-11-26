# The current development shell may have GOROOT=/opt/go, which does not
# exist; Go is at /usr/local/go. `env -u GOROOT` lets Go find its default.

.PHONY: dev build test race vet

dev:
	env -u GOROOT go tool mygo dev

build:
	env -u GOROOT go tool mygo build

test:
	env -u GOROOT go test ./...

race:
	env -u GOROOT go test -race ./...

vet:
	env -u GOROOT go vet ./...
	env -u GOROOT go tool mygo vet .
