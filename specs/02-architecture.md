# 02 — Arquitetura alvo (Go + Clean Architecture / go-cleanarch)

Decisões base: [ADR-001 Go](decisions/ADR-001-linguagem-alvo.md) · [ADR-004 Clean Arch + go-cleanarch](decisions/ADR-004-clean-architecture.md) · [ADR-005 Nomes](decisions/ADR-005-nomes-e-rastreabilidade.md) · [ADR-006 Concorrência](decisions/ADR-006-concorrencia.md)

O código fica no repositório [go-tibia772](https://github.com/brunoofgod/go-tibia772), **separado** do tarball original e sem nenhum dado real (P7). Estas specs ficam em `specs/` do próprio repositório.

## Layout

Formato exigido pelo go-cleanarch: `internal/<módulo>/<camada>/<subpacote>`.

```
go-tibia772/
├── cmd/
│   └── gameserver/main.go              # composition root (sem camada)
├── internal/
│   ├── kernel/                         # shared kernel puro (sem camada): Clock, RandomSource, coordenadas
│   │   ├── script/                     #   léxico e escritor dos arquivos de texto (.tibia, .mon, .npc…)
│   │   ├── stream/                     #   leitura/escrita binária little-endian (buffers e arquivos)
│   │   └── text/                       #   texto Latin-1: plural, curingas, caixa…
│   ├── platform/                       # técnico compartilhado (sem camada), só para infrastructure e cmd
│   │   ├── config/                     #   parser do formato .tibia
│   │   ├── logging/                    #   game.log, error.log… no formato original
│   │   └── glibcrand/                  #   random()/rand() da glibc 2.3, bit a bit
│   │
│   ├── game/                           # ══ MÓDULO game ══
│   │   ├── domain/                     # 1 · entidades e regras puras (sem I/O, sem goroutines)
│   │   │   ├── world/                  #   Tile, Sector, World, consultas espaciais
│   │   │   ├── item/                   #   ItemType, Item, Container, flags
│   │   │   ├── creature/               #   Creature, Outfit, Condition, Skill
│   │   │   ├── player/                 #   Player, Vocation, Party, VIP
│   │   │   ├── monster/                #   Monster, Race, Brain (IA)
│   │   │   ├── npc/                    #   NPC, Behaviour (diálogo)
│   │   │   ├── combat/                 #   fórmulas de dano, defesa, armadura, skull/PK
│   │   │   ├── spell/                  #   Spell, Rune, Impact
│   │   │   ├── moveuse/                #   motor de regras de move/use
│   │   │   ├── house/                  #   House, HouseArea, Guest, aluguel
│   │   │   ├── gameclock/              #   hora do jogo, luz ambiente, rodadas
│   │   │   └── event/                  #   eventos de domínio
│   │   ├── application/                # 2 · use cases: uma ação de negócio
│   │   │   ├── port/                   #   interfaces: repositórios, notifier, session gateway
│   │   │   ├── movement/               #   Walk, AutoWalk, Turn, Teleport, PushCreature
│   │   │   ├── itemaction/             #   MoveItem, UseItem, UseItemWith, LookAt
│   │   │   ├── fight/                  #   Attack, Follow, PlayerKill, Death
│   │   │   ├── spellcast/              #   CastSpell, UseRune
│   │   │   ├── chat/                   #   Say, Whisper, Yell, PrivateMessage, Channel
│   │   │   ├── trade/                  #   PlayerTrade, NPCTrade
│   │   │   ├── housing/                #   EnterHouse, InviteGuest, PayRent
│   │   │   ├── creatureai/             #   MonsterThink, NPCThink, Spawn
│   │   │   ├── worldentry/             #   PlaceCharacter, RemoveCharacter (pedidos do session)
│   │   │   └── gameloop/               #   Tick, Scheduler, fila ToDo, save e reboot diários
│   │   ├── interfaces/                 # 3 · tradução de formatos (não toca em disco nem socket)
│   │   │   ├── protocol/
│   │   │   │   ├── decode/             #   pacote → comando
│   │   │   │   └── encode/             #   evento → pacote (declara PacketSink)
│   │   │   ├── persistence/            #   formatos de arquivo sobre io.Reader/io.Writer
│   │   │   │   ├── sectorfile/         #     .sec
│   │   │   │   ├── characterfile/      #     .usr
│   │   │   │   ├── objecttypes/        #     objects.srv
│   │   │   │   ├── monsterscript/      #     .mon, monster.db
│   │   │   │   ├── npcscript/          #     .npc
│   │   │   │   ├── moveusefile/        #     moveuse.dat
│   │   │   │   └── housefile/          #     houses.dat, houseareas.dat, owners.dat
│   │   │   ├── sessionapi/             #   API exposta ao módulo session
│   │   │   └── monitor/                #   status/players online (substitui a SHM)
│   │   └── infrastructure/             # 4 · drivers
│   │       ├── filestore/              #   diretórios MAPPATH/USERPATH…, I/O assíncrono
│   │       ├── loop/                   #   goroutine do game loop e ticker real
│   │       └── sessionbridge/          #   → session/interfaces/gameapi
│   │
│   ├── session/                        # ══ MÓDULO session ══
│   │   ├── domain/                     #   Account, CharacterSlot, WaitingList, Punishment
│   │   ├── application/                #   Login, Logout, Enqueue, ReportPunishment + port/
│   │   ├── interfaces/
│   │   │   ├── protocol/               #   pacotes de login e fila
│   │   │   ├── querymanager/           #   codec do protocolo QueryManager
│   │   │   └── gameapi/                #   API exposta ao módulo game
│   │   └── infrastructure/
│   │       ├── qmclient/               #   pool TCP para 7173-7176
│   │       └── gamebridge/             #   → game/interfaces/sessionapi
│   │
│   └── network/                        # ══ MÓDULO network ══
│       ├── domain/                     #   estados da conexão (handshake → logado → fechando)
│       ├── application/                #   Accept, Handshake, Dispatch, Disconnect
│       ├── interfaces/
│       │   └── framing/                #   enquadramento de pacotes 7.72
│       └── infrastructure/
│           ├── tcpserver/              #   listener, goroutines de leitura e escrita por conexão
│           ├── crypto/                 #   RSA (handshake), XTEA
│           └── dispatch/               #   → game/interfaces/protocol, session/interfaces/protocol
│
├── test/
│   ├── differential/                   # L2: Go vs função original emulada
│   ├── replay/                         # L3: sessões gravadas
│   └── fixtures/                       # mundo sintético
├── specs/                              # estas specs (SDD), inventário e geradores Python
├── tools/
│   ├── emu/                            # harness Unicorn para chamar funções do bin/game
│   ├── recorder/                       # proxy que grava sessões cliente ↔ original
│   └── archlint/                       # regras extras para kernel/ e platform/
└── go.mod
```

### Importações entre módulos
São só as quatro pontes previstas no ADR-004; todas são de `infrastructure` para `interfaces`:

```
network/infrastructure/dispatch    ──► game/interfaces/protocol
network/infrastructure/dispatch    ──► session/interfaces/protocol
session/infrastructure/gamebridge  ──► game/interfaces/sessionapi
game/infrastructure/sessionbridge  ──► session/interfaces/gameapi
```
Não há ciclo de importação Go: as pontes ficam em `infrastructure`, e ninguém importa `infrastructure` de outro módulo.

## De onde vem cada pacote

Mapeamento **inicial e aproximado**. O real é feito função a função em [`inventory/tracking.csv`](inventory/tracking.csv).

| Módulo original | Bytes | Destino principal | Também alimenta |
|---|---:|---|---|
| `operate.c` | 65.125 | `game/application/itemaction`, `.../movement` | `game/domain/item` |
| `magic.c` | 63.004 | `game/domain/spell`, `game/application/spellcast` | `game/domain/combat` |
| `crnonpl.c` | 59.784 | `game/domain/monster`, `.../npc`, `game/application/creatureai` | `game/interfaces/persistence/npcscript` |
| `moveuse.c` | 49.577 | `game/domain/moveuse` | `game/interfaces/persistence/moveusefile` |
| `sending.c` | 42.286 | `game/interfaces/protocol/encode` | — |
| `map.c` | 38.498 | `game/domain/world` | `.../persistence/sectorfile`, `game/infrastructure/filestore` |
| `crmain.c` | 37.559 | `game/domain/creature` | `game/application/fight`, `.../movement` |
| `query.c` | 36.559 | `session/interfaces/querymanager`, `session/infrastructure/qmclient` | `session/application` |
| `crplayer.c` | 36.516 | `game/domain/player` | `game/application/worldentry`, `session/application` |
| `houses.c` | 31.272 | `game/domain/house`, `game/application/housing` | `.../persistence/housefile` |
| `cract.c` | 24.806 | `game/application/creatureai`, `.../gameloop` | `game/domain/creature` |
| `receiving.c` | 20.829 | `game/interfaces/protocol/decode` | `session/interfaces/protocol` |
| `info.c` | 16.864 | `game/domain/world`, `game/domain/item` (consultas) | — |
| `vlong.c` | 15.293 | `stdlib` (`math/big`) | — |
| `crskill.c` | 15.138 | `game/domain/creature` (skills, condições) | — |
| `communication.c` | 13.866 | `network/application`, `network/infrastructure/tcpserver` | `session/application` |
| `writer.c` | 13.475 | `game/infrastructure/filestore` (escrita assíncrona) | `platform/logging` |
| `crcombat.c` | 12.769 | `game/domain/combat` | `game/application/fight` |
| `script.c` | 11.370 | `kernel/script` (léxico e escritor; [ADR-007](decisions/ADR-007-excecoes-do-lexico.md)), `kernel/stream` (arquivos binários, `SaveFile`) | `platform/fsutil` (`ScriptEnv`, `BinaryFS`) |
| `objects.c` | 9.703 | `game/domain/item` | `.../persistence/objecttypes` |
| `dbfuncs.c` | 7.823 | `game/interfaces/persistence/*` | — |
| `main.c` | 6.446 | `cmd/gameserver`, `game/application/gameloop` | `game/infrastructure/loop` |
| `utils.c`, `strings.c` | 11.220 | `stdlib` + helpers no pacote que usa | — |
| `config.c` | 4.077 | `platform/config` | — |
| `TRSAPrivateKey.c`, `TXTEASymmetricKey.c` | 4.846 | `network/infrastructure/crypto` | — |
| `reader.c` | 4.021 | `game/infrastructure/filestore` (leitura assíncrona) | — |
| `connections.c` | 5.050 | `network/domain`, `network/application` | — |
| `shm.c` | 2.525 | `game/interfaces/monitor` (`infra`) | — |
| `threads.c` | 1.168 | goroutines (`infra`) | — |
| `time.c` | 831 | `game/domain/gameclock` | — |
| `mudinc.c`, `profiling.c` | 758 | a analisar | — |

## Fluxo de uma ação (exemplo: jogador anda para o norte)

```
network/infrastructure/tcpserver   (goroutine da conexão)
  → network/infrastructure/crypto  XTEA.Decrypt
  → network/interfaces/framing     extrai o pacote
  → network/infrastructure/dispatch
  → game/interfaces/protocol/decode  0x65 → movement.WalkCommand{Dir: North}
  → chan de comandos
game/infrastructure/loop           (goroutine única, tick de 50 ms)
  → game/application/movement.Walk.Execute(cmd)
       usa game/domain/world, creature, moveuse (eventos de step-in)
       devolve []event.Event (CreatureMoved, TileChanged…)
  → port.ClientNotifier.Publish(events)
game/interfaces/protocol/encode    (por espectador) evento → pacotes, na ordem original
  → PacketSink (implementado pelo network) → XTEA.Encrypt → socket
```

## Interfaces externas (contratos a especificar)

| Interface | Módulo Go | Spec |
|---|---|---|
| Protocolo do cliente 7.72 (RSA no login, XTEA depois) | `network`, `game/interfaces/protocol`, `session/interfaces/protocol` | `modules/protocol-client.md` (a criar) |
| Protocolo do QueryManager | `session/interfaces/querymanager` | `modules/protocol-querymanager.md` (a criar) |
| Formato `.tibia` | `platform/config` | [`modules/config.md`](modules/config.md) |
| Formatos de dados | `game/interfaces/persistence/*` | `modules/data-formats.md` (a criar) |

## Dados de entrada (de `.tibia`)

| Chave | Conteúdo no tarball |
|---|---|
| `MAPPATH` | 9.873 setores `.sec` |
| `DATAPATH` | `objects.srv`, `moveuse.dat`, `monster.db`, `houses.dat`… |
| `MONSTERPATH` / `NPCPATH` | 195 monstros / 376 NPCs |
| `USERPATH`, `SAVEPATH`, `LOGPATH` | dados reais (**sensível**, nunca em teste) |
