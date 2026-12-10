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

Com o mundo real. O repositório não traz nenhum dado do servidor original: baixe o `tibia-game.tarball.tar.gz` e coloque na raiz do projeto, ao lado do `docker-compose.yml`. A senha da conta inicial vem do ambiente:

```powershell
$env:GAMESERVER_PASSWORD = "escolha-uma-senha"; docker compose up -d --build
```

Na primeira subida, o serviço `init` monta o mundo num volume: extrai do tarball só o que o jogo lê (`.tibia`, `dat`, `map`, `origmap`, `mon`, `npc`), monta a chave RSA original com os dois primos que estão no `bin/game` (o binário não é executado nem copiado) e cria a conta `111111` com o personagem `Tibia Player`. O login server fica em `localhost:7171` e o jogo em `localhost:7172`.

Se o dump MySQL `realots-schema-inc-players.sql` também estiver na raiz na primeira subida, as contas e os personagens vêm dele (com as senhas do dump), no lugar da conta inicial.

| Variável | Padrão | O que é |
|---|---|---|
| `GAMESERVER_PASSWORD` | (obrigatória sem o dump) | a senha da conta inicial |
| `GAMESERVER_ACCOUNT` | `111111` | o número da conta inicial |
| `GAMESERVER_CHARACTER` | `Tibia Player` | o personagem inicial |
| `GAMESERVER_PUBLIC_IP` | `127.0.0.1` | o IP que o login server anuncia |
| `GAMESERVER_LOGIN_PORT` | `7171` | a porta do login no host |
| `GAMESERVER_GAME_PORT` | `7172` | a porta do jogo |

`docker compose stop` grava o mapa e para. O mundo e o progresso ficam no volume; `docker compose down -v` apaga tudo, e a próxima subida monta de novo.

Contas novas, com o servidor parado:

```powershell
docker compose run --rm --entrypoint /gameserver gameserver account create -db /game/save/accounts.db -number 222222 -password "outra-senha"
```

### Mundo sintético

Sem o tarball, o `docker-compose.synthetic.yml` sobe um mundo de teste com uma conta de exemplo (111111, com Amy Synth e Bob Synth). É o que o CI testa:

```powershell
$env:GAMESERVER_EXAMPLE_PASSWORD = "escolha-uma-senha"; docker compose -f docker-compose.synthetic.yml up -d --build
```

Para conferir o servidor com o cliente sintético:

```powershell
docker compose -f docker-compose.synthetic.yml cp gameserver:/data/save/rsa.pem ./rsa.pem
```

```powershell
$env:SMOKE_PASSWORD = $env:GAMESERVER_EXAMPLE_PASSWORD; go run ./tools/smoke -key rsa.pem -account 111111 -char "Amy Synth"
```
