# Alvos para Linux, WSL e CI. No Windows sem make, rode os comandos equivalentes
# (veja o README); go-cleanarch só é confiável em Linux.

GO_CLEANARCH ?= go-cleanarch
PYTHON ?= python3

.PHONY: all build vet test emu-test fmt-check archlint cleanarch sanity lint ci tools

all: ci

build:
	go build ./...

vet:
	go vet ./...

test: emu-test
	go test ./...

# Testes do emulador (tools/emu). Os que precisam do bin/game original
# rodam só com TIBIA_GAME_BIN definido; no CI são pulados.
emu-test:
	$(PYTHON) -m unittest discover -s tools/emu/tests -t tools/emu

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt pendente:"; echo "$$out"; exit 1; fi

archlint:
	go run ./tools/archlint

cleanarch:
	$(GO_CLEANARCH) -ignore-tests .

sanity:
	bash scripts/cleanarch-sanity.sh

lint: fmt-check vet archlint cleanarch sanity

ci: build lint test

tools:
	go install github.com/roblaszczak/go-cleanarch@v1.2.1
	$(PYTHON) -m pip install -r tools/emu/requirements.txt
