BIN_FILE ?= iptables-server
GOOS ?= linux
GOARCH ?= $(shell go env GOARCH)
WEB_DIR := web
# npm ci removes and recreates node_modules, so this file acts as an install stamp.
WEB_STAMP := $(WEB_DIR)/node_modules/.package-lock.json

# git commit hash
COMMIT_HASH := $(shell git rev-parse --short HEAD || echo "GitNotFound")
# build timestamp
BUILD_DATE := $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')

LDFLAGS := -s -w -X main.BuildVersion=$(COMMIT_HASH) -X main.BuildDate=$(BUILD_DATE)

.PHONY: all web-install web-build test build-binary release run docker-build deploy pull logs down images clean

all: release

$(WEB_STAMP): $(WEB_DIR)/package.json $(WEB_DIR)/package-lock.json
	cd $(WEB_DIR) && npm ci
	@touch $(WEB_STAMP)

web-install: $(WEB_STAMP)

web-build: $(WEB_STAMP)
	cd $(WEB_DIR) && npm run build

test: web-build
	go vet ./...
	go test ./...

build-binary:
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN_FILE) .

release: web-build
	$(MAKE) build-binary GOOS=$(GOOS) GOARCH=$(GOARCH) BIN_FILE=$(BIN_FILE)

run: web-build
	go run . $(ARGS)

docker-build:
	docker build -t iptables-web:latest .

deploy:
	docker compose up -d --build

pull:
	docker compose pull

logs:
	docker compose logs -f iptables-web

down:
	docker compose down

images: docker-build

clean:
	rm -rf $(BIN_FILE) $(WEB_DIR)/dist
