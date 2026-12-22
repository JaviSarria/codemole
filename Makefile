# Go application build, package, install, and language-local parser targets.
# Usage: make build | make package | make install | make test | make clean

REPO_ROOT := $(CURDIR)
OUT_DIR := $(REPO_ROOT)/target/release
GO ?= go

.DEFAULT_GOAL := help
.PHONY: help build package install test vet java-parser go-normalizer python-check clean

help:
	@echo "codemole targets: build package install test vet java-parser go-normalizer python-check clean"
	@echo "  build         Build CLI and platform-supported desktop (Go only)"
	@echo "  package       Package CLI and Windows desktop together under target/release"
	@echo "  install       Install the Go CLI into GOBIN (Windows also installs desktop + manifest)"
	@echo "  java-parser   Build the language-owned Java parser with Maven"
	@echo "  go-normalizer Build the standalone Go normalizer"

build:
ifeq ($(OS),Windows_NT)
	powershell -NoProfile -Command "New-Item -ItemType Directory -Force -Path '$(OUT_DIR)' | Out-Null; $$env:GOPROXY='off'; & '$(GO)' build -o '$(OUT_DIR)/codemole.exe' ./cmd/codemole; if ($$LASTEXITCODE -ne 0) { exit $$LASTEXITCODE }; & '$(GO)' build -o '$(OUT_DIR)/codemole-desktop.exe' ./cmd/codemole-desktop; if ($$LASTEXITCODE -ne 0) { exit $$LASTEXITCODE }; Copy-Item '$(REPO_ROOT)/codemole-desktop.exe.manifest' '$(OUT_DIR)/codemole-desktop.exe.manifest' -Force"
else
	@mkdir -p '$(OUT_DIR)'
	GOPROXY=off $(GO) build -o '$(OUT_DIR)/codemole' ./cmd/codemole
endif

# Release package pair always targets Windows: the desktop client is Windows-only.
package:
ifeq ($(OS),Windows_NT)
	powershell -NoProfile -Command "New-Item -ItemType Directory -Force -Path '$(OUT_DIR)' | Out-Null; $$env:GOPROXY='off'; $$env:GOOS='windows'; $$env:GOARCH='amd64'; $$env:CGO_ENABLED='0'; & '$(GO)' build -o '$(OUT_DIR)/codemole.exe' ./cmd/codemole; if ($$LASTEXITCODE -ne 0) { exit $$LASTEXITCODE }; & '$(GO)' build -o '$(OUT_DIR)/codemole-desktop.exe' ./cmd/codemole-desktop; if ($$LASTEXITCODE -ne 0) { exit $$LASTEXITCODE }; & '$(GO)' build -o '$(OUT_DIR)/go-normalize.exe' ./parsers/go/normalize.go; if ($$LASTEXITCODE -ne 0) { exit $$LASTEXITCODE }; New-Item -ItemType Directory -Force -Path '$(OUT_DIR)/parsers/python' | Out-Null; Copy-Item '$(REPO_ROOT)/parsers/python/normalize.py' '$(OUT_DIR)/parsers/python/normalize.py' -Force; if (Test-Path '$(REPO_ROOT)/parsers/java/target/java-parser.jar') { Copy-Item '$(REPO_ROOT)/parsers/java/target/java-parser.jar' '$(OUT_DIR)/java-parser.jar' -Force }; Copy-Item '$(REPO_ROOT)/codemole-desktop.exe.manifest' '$(OUT_DIR)/codemole-desktop.exe.manifest' -Force"
else
	@mkdir -p '$(OUT_DIR)'
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GOPROXY=off $(GO) build -o '$(OUT_DIR)/codemole.exe' ./cmd/codemole
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GOPROXY=off $(GO) build -o '$(OUT_DIR)/codemole-desktop.exe' ./cmd/codemole-desktop
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GOPROXY=off $(GO) build -o '$(OUT_DIR)/go-normalize.exe' ./parsers/go/normalize.go
	mkdir -p '$(OUT_DIR)/parsers/python'
	cp parsers/python/normalize.py '$(OUT_DIR)/parsers/python/normalize.py'
	if [ -f parsers/java/target/java-parser.jar ]; then cp parsers/java/target/java-parser.jar '$(OUT_DIR)/java-parser.jar'; fi
	cp '$(REPO_ROOT)/codemole-desktop.exe.manifest' '$(OUT_DIR)/codemole-desktop.exe.manifest'
endif

install:
ifeq ($(OS),Windows_NT)
	powershell -NoProfile -Command "$$env:GOPROXY='off'; & '$(GO)' install ./cmd/codemole; if ($$LASTEXITCODE -ne 0) { exit $$LASTEXITCODE }; & '$(GO)' install ./cmd/codemole-desktop; if ($$LASTEXITCODE -ne 0) { exit $$LASTEXITCODE }; $$bin=& '$(GO)' env GOBIN; if (-not $$bin) { $$bin=Join-Path (& '$(GO)' env GOPATH) 'bin' }; Copy-Item '$(REPO_ROOT)/codemole-desktop.exe.manifest' (Join-Path $$bin 'codemole-desktop.exe.manifest') -Force"
else
	GOPROXY=off $(GO) install ./cmd/codemole
endif

test:
ifeq ($(OS),Windows_NT)
	powershell -NoProfile -Command "$$env:GOPROXY='off'; & '$(GO)' test ./..."
else
	GOPROXY=off $(GO) test ./...
endif

vet:
ifeq ($(OS),Windows_NT)
	powershell -NoProfile -Command "$$env:GOPROXY='off'; & '$(GO)' vet ./..."
else
	GOPROXY=off $(GO) vet ./...
endif

java-parser:
	mvn -q -f parsers/java/pom.xml package -DskipTests
ifeq ($(OS),Windows_NT)
	powershell -NoProfile -Command "New-Item -ItemType Directory -Force -Path '$(OUT_DIR)' | Out-Null; Copy-Item '$(REPO_ROOT)/parsers/java/target/java-parser.jar' '$(OUT_DIR)/java-parser.jar' -Force"
else
	@mkdir -p '$(OUT_DIR)'
	cp parsers/java/target/java-parser.jar '$(OUT_DIR)/java-parser.jar'
endif

go-normalizer:
ifeq ($(OS),Windows_NT)
	powershell -NoProfile -Command "New-Item -ItemType Directory -Force -Path '$(OUT_DIR)' | Out-Null; $$env:GOPROXY='off'; & '$(GO)' build -o '$(OUT_DIR)/go-normalize.exe' ./parsers/go/normalize.go"
else
	@mkdir -p '$(OUT_DIR)'
	GOPROXY=off $(GO) build -o '$(OUT_DIR)/go-normalize' ./parsers/go/normalize.go
endif

python-check:
	python -m py_compile parsers/python/normalize.py

clean:
ifeq ($(OS),Windows_NT)
	powershell -NoProfile -Command "& '$(GO)' clean ./...; if (Test-Path '$(OUT_DIR)') { Remove-Item '$(OUT_DIR)' -Recurse -Force }"
else
	$(GO) clean ./...
	rm -rf '$(OUT_DIR)'
endif
