.PHONY: dev build test race vet integration

dev:
	go tool mygo dev

build:
	go tool mygo build

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...
	go tool mygo vet ./cmd/k8s-z

integration:
	go test -tags integration ./...
