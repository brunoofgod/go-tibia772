# 01 — Spec do produto

## Problema
O servidor de jogo Tibia 7.72 existe apenas como binário Linux i386 de 2006 (`bin/game`). Ele só roda em ambiente antigo (glibc 2.3 / libstdc++.so.5) e não pode ser modificado, auditado nem portado.

## Objetivo
Produzir um **servidor em Go, em Clean Architecture, com nomes de domínio**, comportamentalmente equivalente ao `bin/game`, que:
1. compile com o toolchain Go atual, sem cgo, em Linux/Windows/macOS e 64-bit;
2. rode lendo os mesmos dados (`dat/`, `map/`, `mon/`, `npc/`, `.tibia`);
3. aceite o cliente Tibia 7.72 original e se comporte de forma indistinguível do binário;
4. seja legível para quem conhece o jogo: `game/application/movement`, `game/application/fight.PlayerKill`, não `crmain.c`.

## Usuários
- **Mantenedor/pesquisador**: lê, estuda e modifica o servidor.
- **Operador**: compila e roda um mundo 7.72 local.

## Escopo (dentro)
Todos os 33 módulos originais, reagrupados por domínio (ver [02-architecture](02-architecture.md#de-onde-vem-cada-pacote)):

| Área original | Módulos |
|---|---|
| Infra e utilitários | `main.c`, `utils.c`, `strings.c`, `time.c`, `config.c`, `threads.c`, `shm.c`, `script.c`, `mudinc.c`, `profiling.c` |
| Criptografia | `vlong.c`, `TRSAPrivateKey.c`, `TXTEASymmetricKey.c` |
| Mundo e objetos | `objects.c`, `map.c`, `houses.c`, `info.c`, `moveuse.c` |
| Criaturas e regras | `crmain.c`, `crplayer.c`, `crnonpl.c`, `cract.c`, `crcombat.c`, `crskill.c`, `magic.c`, `operate.c` |
| Rede e protocolo | `connections.c`, `communication.c`, `sending.c`, `receiving.c` |
| Persistência | `reader.c`, `writer.c`, `dbfuncs.c`, `query.c` |

## Fora de escopo (por enquanto)
- Utilitários auxiliares de `bin/` (`gamelog`, `highscores`, `deloldusr`, `npccheck`…).
- Equivalência do **QueryManager** e do login server: não estão no tarball, então não há oráculo. Eles entram **reimplementados dentro do binário** ([ADR-009](decisions/ADR-009-querymanager-e-login-embutidos.md)), com contrato especificado e sem L2.
- O cliente.
- Paralelizar a lógica do jogo ([ADR-006](decisions/ADR-006-concorrencia.md)).
- Correções de bugs e novas funcionalidades (P2).

## Critérios de sucesso
| # | Critério | Medida |
|---|---|---|
| S1 | Cobertura | 100% das 1.541 funções únicas com `mapping` definido e `status = verified` em `inventory/tracking.csv` |
| S2 | Compila | `go build ./...` e `go vet ./...` sem erros; `go-cleanarch` (em Linux) e `tools/archlint` verdes no CI |
| S3 | Boot | o servidor Go carrega `dat/`, `map/`, `mon/`, `npc/` e entra em loop de jogo, com o mesmo log de inicialização do original |
| S4 | Jogável | o cliente 7.72 conecta, loga, anda, luta, usa magia, fala com NPC e salva |
| S5 | Equivalência | os cenários de replay ([04-verification](04-verification.md#l3-replay-de-sistema)) produzem saídas idênticas no original e no Go |
| S6 | Rastreabilidade | o script de `origin:` não acusa nenhum endereço órfão |

## Restrições
- O ambiente de referência roda o binário original (tutorial do OTLand: Ubuntu + libs i386 antigas) e é o oráculo de todos os testes.
- O domínio usa só a stdlib. Dependências externas só em camadas `infrastructure`, `internal/platform` e `tools/` (ex.: Unicorn no harness).
