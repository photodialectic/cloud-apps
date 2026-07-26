.PHONY: build test vet install clean tidy

BIN := bin/cloud-apps
PKG := github.com/photodialectic/cloud-apps/cli

build:
	CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BIN) ./cmd/cloud-apps

test:
	go test ./...

vet:
	go vet ./...

install: build
	cp $(BIN) $(shell go env GOPATH)/bin/cloud-apps

tidy:
	go mod tidy

clean:
	rm -rf bin
