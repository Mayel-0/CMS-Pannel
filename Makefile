# L'interface React doit être construite avant le binaire Go (elle y est embarquée).
.PHONY: web build test local release

web:
	cd web && npm ci && npm run build

build: web
	go build -o bin/panel ./cmd/panel

test:
	cd web && npm test
	go test ./...

# Version locale : tout reste dans donnees-cms/ (ignoré par Git), rien n'est relié au panel en ligne.
local: build
	./bin/panel local

# Un seul fichier à donner par système : dist/panel-…, à lancer avec « panel local ».
release: web
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/panel-mac-apple ./cmd/panel
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/panel-mac-intel ./cmd/panel
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/panel-linux ./cmd/panel
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/panel-windows.exe ./cmd/panel
	cd dist && shasum -a 256 panel-* > SHA256SUMS
