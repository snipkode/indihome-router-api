.PHONY: ui build run demo test generate

# Build the React/Vite production bundle straight into internal/web/dist,
# which is embedded into the Go binary.
ui:
	npm --prefix ui ci
	npm --prefix ui run build

generate:
	go generate ./internal/web

# Always rebuild the embedded React UI before compiling the Go binary.
build: ui
	go build -o router-api ./cmd/router-api

run: build
	./router-api

demo: build
	./router-api -demo

test:
	go vet ./...
	go test -count=1 ./...
	npm --prefix ui run typecheck
