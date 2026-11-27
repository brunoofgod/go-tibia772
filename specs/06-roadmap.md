# 06 — Roadmap

| Fase | Nome | Entregáveis | Saída |
|---|---|---|---|
| **0** | Fundação e oráculos | inventário e `tracking.csv` (**feitos**); `gen_layouts.py`; `gen_callgraph.py`; Docker `ref-runtime` rodando o original com mundo sintético; **`tools/emu`** (Unicorn; **feito**: chama funções originais a partir de testes Go); **`tools/recorder`**; esqueleto do repo `go-tibia772` (3 módulos × 4 camadas) com `go-cleanarch` no CI Linux e um teste de violação proposital (**feito**: commit `e178a37`, 62 pacotes, CI do GitHub verde, `archlint`, sanidade verde no WSL) | uma função original roda emulada e uma sessão é gravada contra o original |
| **1** | Piloto | `time.c` → `game/domain/gameclock` (**feito**: 6/6 `verified`, L2 com 60.000 casos); `TXTEASymmetricKey.c` → `network/infrastructure/crypto` (**feito**: 11/11 `verified`, L2 com 70.000 casos); `strings.c` (**feito**: 23/23 + 6 de `mudinc.c` `verified`, L2 com ~120.000 casos) / `utils.c` (**feito**: 52/52 `verified`; Fase 1 concluída) | primeiros `verified` via L2; processo calibrado (horas por KB) |
| **2** | Infra | config `.tibia` (**feito**: `config.c` 2/2), lexer de scripts e arquivos binários (**feito**: `script.c` 60/60 `verified`: léxico, escritor de scripts, `TReadBinaryFile`/`TWriteBinaryFile`, `SaveFile`), RSA (`math/big`/`crypto/rsa`), logging, RNG glibc | o Go lê `.tibia`, `objects.srv` e os scripts de monstro/NPC iguais ao original |
| **3** | Mundo (entidades) | mapa (**feito**: `map.c` em 6 fatias: armazenamento de objetos, troca de setores, cron, manipulação de objetos, consultas do mapa, `map.dat`, setores em disco e `PatchSector` → `game/domain/world`, `.../persistence/sectorfile`); tipos de objeto (**feito**: `objects.c` 22/22 `verified` → `game/domain/item`, `.../persistence/objecttypes`); casas (**feito**: `houses.c` em 4 fatias: modelo, `houseareas.dat`, `houses.dat`, consultas de acesso, `owners.dat`, listas de subdonos e convidados, portas com nome, expulsão, limpeza, leilões e aluguéis → `game/domain/house`, `.../persistence/housefile`, `game/application/housing`); arquivos de personagem (**feito**: `dbfuncs.c` 9/9 `verified` → `game/domain/player`, `.../persistence/characterfile`); jogadores (`crplayer.c`, em 5 fatias: **fatias 1, 2 e 3a feitas**: pool de dados, índice de nomes, depots, vocações, a lista de jogadores no jogo e o estado do `TPlayer` → `game/domain/player`, `game/application/players`); informações (**feito**: `info.c` em 5 fatias: nomes, pesos, contagens, dinheiro, troco, inventário, acesso, campos livres, arremesso, spawn, fuga, luz e direitos → `game/domain/objectinfo`); skills (**feito**: `crskill.c` em 2 fatias: base, temporizadores, nível, skills de luta, as contas do x87, vida, mana, alma, velocidade, capacidade, veneno, fogo, energia, fome, luz, ilusão e os skills da raça → `game/domain/skill`); `game/domain/{world,item,creature,gameclock}`; `game/interfaces/persistence/{sectorfile,characterfile,objecttypes}`; `game/infrastructure/filestore` | carrega o mapa sintético; save/load idêntico byte a byte |
| **4** | Regras (entidades + use cases) | `game/domain/{combat,spell,moveuse,house,player,monster,npc}`; `game/application/{movement,itemaction,fight,spellcast,trade,chat,creatureai}` | cenários L3 de regra passam usando um cliente sintético |
| **5** | Protocolo e loop | módulo `network` inteiro; `game/interfaces/protocol`; `game/application/gameloop`; módulo `session` com `qmclient`; as 4 pontes entre módulos | o cliente 7.72 joga no servidor Go (S4) |
| **6** | Equivalência total | todos os cenários L3; `tracking.csv` 100% `verified` | S1–S6 verdes |
| **7** | Pós-fidelidade (opcional) | benchmarks, paralelização por região, correções de bugs (marcadas como divergência) | — |

## Métricas
Calculadas a partir de `inventory/tracking.csv`:
- funções e **bytes** por status (`todo`/`analyzed`/`named`/`ported`/`verified`);
- distribuição por `mapping` (quanto vira `drop`/`stdlib`, ou seja, trabalho que some);
- funções > 1 KB ainda em `todo`.

## Estimativa inicial
Sem dados, qualquer número é chute. A Fase 1 mede horas por KB de código original analisado e portado, e a projeção é feita sobre os ≈656 KB totais.
