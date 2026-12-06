GO ?= go
VERSION ?= $(shell git describe --tags --always --dirty)
PLATFORMS = linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64
.PHONY: test release
test:
	$(GO) test ./...
release:
	@set -eu; mkdir -p dist; for platform in $(PLATFORMS); do \
	  os=$${platform%/*}; arch=$${platform#*/}; ext=""; [ "$$os" != windows ] || ext=.exe; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/atomix-$$os-$$arch$$ext .; \
	done
	cd dist && LC_ALL=C shasum -a 256 atomix-* > SHA256SUMS
	tar -czf dist/ais-atomix-skill.tar.gz -C skills ais-atomix
	cd dist && LC_ALL=C shasum -a 256 ais-atomix-skill.tar.gz >> SHA256SUMS
