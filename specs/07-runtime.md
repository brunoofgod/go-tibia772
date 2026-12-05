# 07 — Runtime: do código verificado ao servidor que roda

> Fase 5b do [roadmap](06-roadmap.md). Decisão base: [ADR-008](decisions/ADR-008-composicao-do-runtime.md).

## 1. Problema
As 1.611 funções do `bin/game` estão portadas e verificadas (`tracking.csv` 100%). Mesmo assim, o binário Go ainda não sobe. Cada função portada recebe o resto do jogo por **portas** (interfaces `Env`, `OS`, `Socket`, `Sink`…), e hoje só os testes as implementam, com fakes e com o emulador.

Medido em 2026-12-05 com [`tools/gen_ports.py`](tools/gen_ports.py) (o inventário fica em [`inventory/ports.csv`](inventory/ports.csv)):

| Área | Interfaces | Métodos | O que falta |
|---|---:|---:|---|
| `game/domain/*` (criatura, jogador, monstro, NPC, moveuse, magia, skill, mundo) | 60 | 603 | o estado global do jogo e as chamadas entre módulos |
| `game/application/*` (loop, ciclo de vida, sinais, itemaction, chat, party, port) | 26 | 190 | idem, mais o SO (sinais, timer, daemon) |
| `game/interfaces/*` (protocolo e persistência) | 20 | 257 | o `Sink` de saída e os handlers dos comandos |
| `game/infrastructure/*` (writer, reader) | 8 | 37 | as threads e o QueryManager |
| `network/domain/*` (comunicação e conexões) | 14 | 89 | **o servidor TCP**: sockets, accept, poll, alarm, sinais |
| `session/interfaces/querymanager` | 3 | 12 | **o cliente do QueryManager por socket** |
| `platform/*`, `kernel/*` | 15 | 37 | relógio, arquivos e logs; threads e SHM já têm adaptador |
| **Total** | **152**¹ | **1.225** | |

¹ Inclui 6 interfaces que só embutem outras.

O `cmd/gameserver` ainda é o esqueleto da Fase 0. Os pacotes de ponte (`sessionbridge`, `gamebridge`, `dispatch`, `tcpserver`, `loop`) estão vazios.

## 2. Objetivo
Um binário `gameserver` que:
1. lê o `.tibia` e os dados (`dat/`, `map/`, `mon/`, `npc/`, `usr/`) de diretórios configuráveis;
2. conecta num QueryManager por TCP;
3. aceita o cliente 7.72 na porta do jogo;
4. roda o loop do jogo com o código já verificado, sem reescrever regra nenhuma;
5. roda em Docker, junto de um QueryManager de desenvolvimento, sobre um **mundo sintético**.

## 3. Escopo
**Dentro:**
- adaptadores de produção para todas as portas de `ports.csv`;
- o estado global do jogo, que no original são as globais;
- as pontes entre módulos;
- o composition root;
- o QueryManager de desenvolvimento;
- o gerador do mundo sintético;
- o Docker.

**Fora:**
- o QueryManager real, que não está no tarball ([01](01-product-spec.md#fora-de-escopo-por-enquanto));
- mudanças de regra;
- paralelizar o jogo ([ADR-006](decisions/ADR-006-concorrencia.md));
- os cenários L3 de equivalência, que ficam na Fase 6 mas passam a ser possíveis com o runtime pronto.

**Proibido (P7):**
- os dados reais (`dat/moveuse.dat`, mapa, `usr/`, `.tibia` com senha e primos RSA) nunca entram no repositório nem na imagem;
- o Docker os recebe só por volume montado pelo operador;
- os testes e o mundo de exemplo são sintéticos.

## 4. Critérios de aceite
| # | Critério | Medida |
|---|---|---|
| R1 | Portas ligadas | `ports.csv` sem `todo`. Cada adaptador tem `var _ Porta = (*Adaptador)(nil)` e o build quebra se faltar método. |
| R2 | Boot | `gameserver` carrega o mundo sintético e o original carrega o mesmo mundo; os logs de boot (`game.log`, `error.log`) são iguais, a menos de datas e PIDs. |
| R3 | Rede | Um cliente sintético em Go faz o handshake RSA e o XTEA, entra na fila, loga pelo QueryManager de desenvolvimento, anda, fala e sai. |
| R4 | Persistência | Ao sair, o `.usr` do personagem é escrito e um novo login o lê igual. O `SaveMap` e o reboot por sinal funcionam. |
| R5 | Docker | `docker compose up` sobe o QueryManager de desenvolvimento e o `gameserver` com o mundo sintético. O cliente 7.72 conecta em `localhost:7172`. |
| R6 | Arquitetura | `go-cleanarch` e `archlint` verdes. As pontes ficam só em `infrastructure` e importam só `interfaces` do outro módulo. |
| R7 | Desligamento | `SIGTERM`/`SIGINT` salvam e encerram limpo, e `SIGHUP` recarrega, como no original. Os testes não vazam goroutine. |

## 5. Arquitetura

### 5.1 O estado do jogo
O original é um programa C++ com globais: o mapa, as listas de criaturas, as conexões e os módulos `Init*`/`Exit*`. A porta disso é um único `game/infrastructure/realm.Realm`:
- ele guarda as instâncias que hoje os testes criam soltas (`world.Map`, o registro de criaturas, `player.Pool`, `house` e leilões, `moveuse.Rules`, `spell.Book`, `npc`/`monster`, `gameclock`, o writer, o reader e os canais);
- ele é dono delas: só a goroutine do jogo as toca, como a thread principal do original.

Como cada `Env` foi desenhada para a função que a pede, há 115 nomes de método com assinaturas diferentes entre portas. Por isso o `Realm` **não** implementa as portas sozinho. Há um tipo fino por porta, ou por grupo de portas compatíveis, embutindo `*Realm`:

```go
// origin: as chamadas de TCreature para o resto do jogo (crmain.c)
type creatureEnv struct{ *Realm }

var _ creature.Env = creatureEnv{}

func (e creatureEnv) SendCreatureHealth(c *creature.Creature) { e.Sender.CreatureHealth(c) } // origin: SendCreatureHealth (sending.c)
```

Regra: um método de adaptador **só delega** para uma função já portada (com o `// origin:` dela) ou lê ou escreve uma global. Lógica nova num adaptador é bug: se faltar uma função, ela volta para o `tracking.csv`.

### 5.2 O SO: descritores como no original
As portas de rede e SO têm a forma POSIX do original (`fd int32`, `errno`, `poll`, `alarm`, `sigwait`). Elas são implementadas uma vez, em `internal/platform/posix`, sobre a stdlib:

| Peça | Implementação |
|---|---|
| tabela de descritores | `int32` → `net.Listener` ou `net.Conn`, com o mesmo reaproveitamento de números do kernel (o menor livre) |
| `Read`/`Write`/`Poll`/`Close` | `SetReadDeadline` e um byte de espia por conexão; os `errno` (`EAGAIN`, `EINTR`, `ECONNRESET`) mapeados para os que o código portado testa |
| `Alarm`/`SigWait`/`SigPause` | `os/signal` e `time.Timer`. O `SIGALRM` da batida do relógio vira um ticker do `Beat` que entrega o mesmo evento à thread que esperava. |
| `Fork`/`Setsid`/`Umask` | **divergência documentada**: o Go não faz `fork`. O modo daemon é o do supervisor (Docker ou systemd). `Fork` devolve 0, como no filho, e o `BeADaemon` só deixa de imprimir no terminal. |
| `Execv` do reinício | `syscall.Exec` no Linux; no Windows o processo sai com o código de reinício e o supervisor reinicia |
| threads e semáforos | os `threads.GoPosix` e `Semaphore` que já existem |
| SHM | o `shm.LocalSysV` que já existe (memória do processo). O monitor externo vem depois, por `game/interfaces/monitor`. |

### 5.3 As pontes
O código portado fixou quem chama quem. As pontes passam a ser as abaixo, todas de `infrastructure` para `interfaces` do outro módulo, como o ADR-004 exige:

| Ponte | Implementa (porta) | Importa |
|---|---|---|
| `network/infrastructure/tcpserver` | `communication.OS`, `Socket`, `ThreadEnv` | `platform/posix`, `platform/threads` |
| `network/infrastructure/dispatch` | `connection.GameEnv` e o `encode.Sink` por conexão | `game/interfaces/protocol/{decode,encode}` |
| `network/infrastructure/sessionlink` *(novo)* | `communication.QueryManager`, `LoginEnv` | `session/interfaces/querymanager` |
| `game/infrastructure/sessionbridge` | `filestore.QueryManager`, `gameloop.WorldConfigConn`, `port.PlayerDirectory`, `port.HouseAuctions` | `session/interfaces/querymanager` |
| `session/infrastructure/qmclient` | `querymanager.OS` (o socket TCP) | `platform/posix` |

- `session/infrastructure/gamebridge` e `session/interfaces/gameapi` continuam vazios. No original o QueryManager não chama o jogo, e o login entra pelo `communication.c`.
- O ADR-008 registra essa mudança no desenho do ADR-004.
- As camadas `session/application` e `session/domain` ficam vazias: o código de sessão do original foi verificado onde está (rede e `querymanager`).

### 5.4 Concorrência
As threads seguem o original, que já está portado e verificado:
- **a principal:** o loop e o `AdvanceGame`;
- **o accept**, mais **uma por conexão** (`HandleConnection`);
- **o writer** e **o reader**;
- **o pool do QueryManager**.

Elas falam pelas filas com semáforo que já existem. Isso cumpre o que o ADR-006 pede (o mundo com um dono só), sem o canal por comando do diagrama original, que não existia no binário. O ADR-006 é atualizado pelo ADR-008.

### 5.5 O composition root
`cmd/gameserver/main.go`:
1. lê as flags (`-config`, `-datadir`, `-savedir`, `-daemon`);
2. monta `posix` → `threads` → `shm` → `logging` → o pool do QueryManager → o `Realm` → os adaptadores → `gameloop.Lifecycle`;
3. chama `Lifecycle.Main(os.Args)`.

Toda a ordem de `InitAll`/`ExitAll` já está no `gameloop` verificado; o `main` só injeta.

### 5.6 QueryManager de desenvolvimento e mundo sintético
- **`tools/qmstub`**: um servidor TCP que fala o protocolo do QueryManager.
  - Ele reaproveita o codec de `session/interfaces/querymanager` ao contrário.
  - Contas e personagens vêm de um JSON sintético.
  - Responde a `CheckAccountPassword`, `LoginGame`, `LogoutGame`, `LoadWorldConfig`, `LoadPlayers` e às consultas de casas.
  - Para o resto devolve "sem dados".
  - Serve para Docker e testes, não para produção.
- **`tools/synthworld`**: gera o mundo sintético em `test/fixtures/world`. São poucos setores, objetos, uma raça, um NPC, um `moveuse.dat` mínimo, o `.tibia` com chave RSA de teste gerada e o `map.dat`.
  - Tudo é produzido pelos escritores já portados, para ser lido pelos leitores verificados.

### 5.7 Docker
- `Dockerfile` multi-stage: `golang` → `gcr.io/distroless/static`, com `CGO_ENABLED=0`.
- `docker-compose.yml` com os serviços `qmstub` e `gameserver`. A porta 7172 é a do jogo; o QueryManager só fica na rede interna.
- `/data` e `/save` são volumes. Sem volume, a imagem usa o mundo sintético. O operador monta o mundo real dele; o `.dockerignore` barra `dat/`, `usr/`, `save/` e `*.tibia`.

## 6. Estados de uma porta (`ports.csv`)
| Status | Significa |
|---|---|
| `todo` | sem adaptador de produção |
| `wired` | o adaptador existe, só delega, tem o `origin:` e compila contra a porta (`var _`) |
| `verified` | coberto por um teste de integração que passa pelo método (o boot, a rede, a sessão sintética) ou por L3 |
| `n/a` | interface embutida, contada na que embute |

Um adaptador que faz mais do que delegar precisa de um teste unitário próprio (L1), como nos casos de `posix`, `qmstub` e `synthworld`.

## 7. Plano em fatias
Cada fatia segue o [workflow](05-workflow.md), trocando o L2 pela verificação desta seção 6. Cada uma fecha com:
- a suíte completa, `gofmt`, `vet` e `archlint`;
- `ports.csv` regenerado;
- o roadmap atualizado;
- o grep de segurança e o commit.

| Fatia | Entrega | Portas | Saída |
|---|---|---|---|
| **R0** | `gen_ports.py` e `ports.csv` (**feito**); teste `ports_test.go` que falha se um adaptador não cobrir a porta; marcar como `wired` o que já existe (`GoPosix`, `LocalSysV`) | ~15 | o backlog medido |
| **R1** | `platform/posix`: descritores, TCP, poll, alarm, sinais, exec. L1 com sockets de loopback. | — | a base do SO |
| **R2** | `tools/synthworld` e `test/fixtures/world` | — | um mundo que os leitores verificados aceitam |
| **R3** | `session/infrastructure/qmclient` (o `querymanager.OS` real) e `tools/qmstub`. Teste: o pool conecta no stub e faz `LoadWorldConfig` e `LoginGame`. | 12 | o QueryManager por socket |
| **R4** | `game/infrastructure/realm`, parte 1: o estado, os `platform`/`kernel`, a persistência, o writer e o reader, `gameloop.LifecycleEnv`/`SignalEnv`, e o `sessionbridge` | ~200 | **R2: o boot** até entrar no loop, sem jogadores |
| **R5** | `realm`, parte 2: o mundo, os objetos e o `itemaction` | ~250 | o cron, o refresh e o `SaveMap` rodam |
| **R6** | `realm`, parte 3: criaturas, combate, skills, monstros, NPCs e raids | ~350 | os monstros nascem e andam no loop |
| **R7** | `realm`, parte 4: jogador, magia, moveuse, chat, party e casas | ~280 | — |
| **R8** | rede: `tcpserver`, `dispatch` (decode, encode e `Sink`) e `sessionlink`; o cliente sintético em `test/integration` | ~330 | **R3 e R4** |
| **R9** | `cmd/gameserver` final, `Dockerfile`, compose e `.dockerignore`. Smoke test do compose no CI. | — | **R5 e R7** |

R5 a R7 podem ser feitas em qualquer ordem depois da R4. A R8 depende de todas.

## 8. Riscos
| Risco | Mitigação |
|---|---|
| Delegar para a função errada (os nomes parecidos entre portas) | o `origin:` em cada método, conferido contra o comentário da porta; testes de integração por fluxo; L3 na Fase 6 |
| Semântica de `errno`/`poll` diferente do Linux | tabela de mapeamento explícita em `posix` e L1 com loopback; o `poll` sem espera é testado com e sem dados |
| `SIGALRM` interrompendo `read` (o `SA_INTERRUPT` do `handler()`) | o ticker do `posix` acorda a espera com `EINTR`; teste do laço de conexão com batidas |
| `fork`/daemon | divergência documentada; o modo daemon é o supervisor |
| O mundo sintético não exercitar o carregador como o real | o operador roda localmente o boot com o mundo dele (nunca commitado) e compara o log com o do original (R2) |
| Vazar dado real pelo Docker | `.dockerignore`, imagem sem dados e o grep de segurança cobrindo `Dockerfile` e compose |
