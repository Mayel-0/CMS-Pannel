# L'interface React doit être construite avant le binaire Go (elle y est embarquée).
.PHONY: web build test

web:
	cd web && npm ci && npm run build

build: web
	go build -o bin/panel ./cmd/panel

test:
	cd web && npm test
	go test ./...
