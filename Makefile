.PHONY: check race perf clean e2e-smoke lint vuln hooks build install strip-comments

check:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go mod tidy -diff
	go run ./tools/stripcomments -check internal cmd e2e tools
	go run ./tools/codecheck internal cmd
	go vet ./...
	go test ./internal/... ./cmd/... ./tools/...

race:
	go test -race ./internal/... ./cmd/...

perf:
	go run ./tools/perf check

clean:
	rm -rf .perf e2e/artifacts *.test *.prof *.pprof *.heap *.out

e2e-smoke:
	go test ./e2e -run 'TestVoice|TestAnimated|TestKeymapPresets|TestUIDensity|TestTab|TestQCChrome|TestMenu|TestPlugin'
	go test ./e2e/mcp

lint:
	golangci-lint run ./internal/... ./cmd/... ./tools/...

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

hooks:
	git config core.hooksPath .githooks

build:
	go build -o mdo ./cmd/mdo

install:
	go install ./cmd/mdo

strip-comments:
	go run ./tools/stripcomments internal cmd e2e tools
	gofmt -w .
