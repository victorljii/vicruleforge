# VicRuleForge 本地构建与试用。
# Windows 上需要 GNU make，例如 `choco install make` 或 `scoop install make`。

# 产物目录，可用 make build BINDIR=dist 改到别处。
BINDIR ?= bin
BINARY := $(BINDIR)/vicruleforge
ifeq ($(OS),Windows_NT)
	BINARY := $(BINDIR)/vicruleforge.exe
endif

.PHONY: build install test vet fmt run clean

# 编译到 $(BINDIR)，Windows 上是 bin/vicruleforge.exe。
build:
	go build -o $(BINARY) ./cmd/vicruleforge

# 先编译到 $(BINDIR)，再安装到 GOBIN（默认 GOPATH/bin）。
install:
	go install ./cmd/vicruleforge

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l .

# 试用：make run ID=no-defer-in-loop 或 make run ID=no-println TARGET_LANG=kotlin；
# 也可以一次给齐：make run ID=no-defer-in-loop SPEC="for 循环体里禁止直接 defer" BAD=bad.go GOOD=good.go
run: build
	./$(BINARY) new $(ID) $(if $(TARGET_LANG),--lang $(TARGET_LANG)) $(if $(SPEC),--spec "$(SPEC)") $(if $(BAD),--bad $(BAD)) $(if $(GOOD),--good $(GOOD))

clean:
	rm -f $(BINARY) vicruleforge vicruleforge.exe
