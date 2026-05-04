# Makefile для сборки Muzei Desktop

.PHONY: build build-windows build-linux build-darwin clean

BINARY_NAME=muzei-desktop
VERSION=1.0.0

build:
	go build -o bin/$(BINARY_NAME) .

build-windows:
	GOOS=windows GOARCH=amd64 go build -o $(BINARY_NAME).exe .

build-linux:
	GOOS=linux GOARCH=amd64 go build -o bin/$(BINARY_NAME)-linux-amd64 .

build-darwin:
	GOOS=darwin GOARCH=amd64 go build -o bin/$(BINARY_NAME)-darwin-amd64 .

build-all: build-windows build-linux build-darwin

clean:
	rm -rf bin/ wallpapers/ $(BINARY_NAME).exe

run:
	go run .

test:
	go test ./...

deps:
	go mod download
	go mod tidy