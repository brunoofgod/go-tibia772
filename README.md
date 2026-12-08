# go-tibia772

Reimplementação em Go, comportamentalmente equivalente, do servidor de jogo Tibia 7.72 (binário `bin/game` de 2006). Organizada em Clean Architecture e validada pelo [go-cleanarch](https://github.com/roblaszczak/go-cleanarch).

> **Estado:** esqueleto da Fase 0. Há pacotes e regras de arquitetura, mas nenhuma lógica de jogo ainda.
> As specs (SDD) ficam em [`specs/`](specs/README.md): constituição, arquitetura, ADRs, workflow e o backlog [`tracking.csv`](specs/inventory/tracking.csv).

## Estrutura

```
cmd/gameserver/          composition root (sem camada)
internal/
  kernel/                shared kernel puro (sem camada)
  platform/              config .tibia, logging, RNG glibc (sem camada; só infra e cmd)
  game/                  módulo game:    domain · application · interfaces · infrastructure
  session/               módulo session: domain · application · interfaces · infrastructure
  network/               módulo network: domain · application · interfaces · infrastructure
test/                    differential (L2), replay (L3), fixtures
tools/                   archlint, emu, recorder
scripts/                 cleanarch-sanity.sh
```

### Regras (ADR-004)
- Dentro de um módulo, um pacote só importa a própria camada ou uma inferior: `domain` < `application` < `interfaces` < `infrastructure`.
- Entre módulos, a única importação permitida é `infrastructure` → `interfaces` de outro módulo.
- `domain` e `kernel` não fazem I/O, não usam concorrência nem dependências externas.
- `platform` só pode ser importado por `infrastructure`, `cmd/` e `tools/`.
- Nenhum subpacote pode ter nome de alias de camada (`app`, `adapter`, `infra`…).
- Todo símbolo derivado do original tem o comentário `// origin: <nome> @<endereço> (<arquivo>:<linha>)`.

## Comandos

Linux / WSL / CI:
```bash
make tools   # instala go-cleanarch
make ci      # build + gofmt + vet + archlint + go-cleanarch + teste de sanidade + testes
```

Windows (PowerShell), sem go-cleanarch:
```powershell
go build ./...
```
```powershell
go test ./...
```
```powershell
go run ./tools/archlint
```

O `archlint` também repete a Dependency Rule do go-cleanarch, por isso funciona como checagem local no Windows. O go-cleanarch continua sendo a referência e roda no CI Linux.

> **Não confie no go-cleanarch no Windows.** Testado com v1.2.1: com uma violação proposital, ele sai com código 0. No WSL/Linux ele detecta corretamente.

## Rodar o servidor (Docker)

Um container só, com o mundo sintético e uma conta de exemplo (111111, com os personagens Amy Synth e Bob Synth). A senha da conta vem do ambiente:

```powershell
$env:GAMESERVER_EXAMPLE_PASSWORD = "escolha-uma-senha"; docker compose up -d --build
```

O login server fica em `localhost:7171` e o jogo em `localhost:7172`. Na primeira subida, o servidor gera a chave RSA em `/data/save/rsa.pem` (no volume) e imprime o módulo público, que o cliente 7.72 precisa usar. Para conferir o servidor com o cliente sintético:

```powershell
docker compose cp gameserver:/data/save/rsa.pem ./rsa.pem
```

```powershell
$env:SMOKE_PASSWORD = $env:GAMESERVER_EXAMPLE_PASSWORD; go run ./tools/smoke -key rsa.pem -account 111111 -char "Amy Synth"
```

O `docker compose stop` manda o SIGQUIT, que no original termina na hora e grava o mapa. O mundo real do operador entra montado em `/data`, no lugar do sintético. A imagem não traz nenhum dado do servidor original.
