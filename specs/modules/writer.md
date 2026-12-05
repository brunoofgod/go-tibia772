# Módulo original: `writer.c` (a thread de escrita)

- **Status da spec:** em andamento. A thread de escrita faz o que o jogo não pode esperar: grava os logs, manda ao QueryManager a saída dos personagens, as punições, as mortes, os amigos e as listas, e devolve ao jogo as respostas (as mensagens diretas e as saídas forçadas). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. O protocolo, os logs e as filas** | `InitProtocol`, `InsertProtocolOrder`, `GetProtocolOrder`, `WriteProtocol`, `ProtocolThreadLoop`, `InitLog`, `Log`, `InitWriterBuffers`, `GetOrderBufferSpace`, `InsertOrder`, `GetOrder`, `InsertReply`, `DirectReply`, `LogoutReply`, `GetReply` | **feita** (2026-12-05) |
| **2. As ordens** | `TerminateWriterOrder` … `SavePlayerDataOrder` | **feita** (2026-12-05) |
| 3. O processamento das ordens | `ProcessLogoutOrder` … `WriterThreadLoop` | a fazer |
| 4. As respostas, o início e o fim | `ProcessBroadcastReply` … `ExitWriter` e as geradas pelo compilador | a fazer |

- **Destino Go:** [`internal/platform/logging`](../../internal/platform/logging/protocol.go) (o `Protocol`: o anel, os arquivos de log; os arquivos pela interface `Files`, a hora e a rodada pela `Clock`) e [`internal/game/infrastructure/filestore`](../../internal/game/infrastructure/filestore/queue.go) (as `Queues`). Os semáforos são a interface `Semaphore`.
- **Prova:** [`test/differential/writer_test.go`](../../test/differential/writer_test.go) (fatia 1) e [`writer2_test.go`](../../test/differential/writer2_test.go) (fatia 2).

## 1. Fatia 1

| Original | Go | O que faz |
|---|---|---|
| `InitProtocol()` | `Protocol.InitProtocol` | o anel vazio |
| `InsertProtocolOrder(nome, texto)` | `Protocol.InsertProtocolOrder` | a linha no anel de 1.000 (o nome em `char[20]`, o texto em `char[256]`); os nulos são o erro; o anel cheio é o erro (menos no log "error") e a linha entra assim mesmo |
| `GetProtocolOrder(nome, texto)` | `Protocol.GetProtocolOrder` | a próxima linha |
| `WriteProtocol(nome, texto)` | `Protocol.WriteProtocol` | acrescenta ao `LOGPATH/<nome>.log` (o erro do fclose) |
| `ProtocolThreadLoop()` | `Protocol.ProtocolThreadLoop` | escreve as linhas até a de nome vazio |
| `InitLog(nome)` | `Protocol.InitLog` | o separador, "Tibia - Graphical Multi-User-Dungeon" e "<nome>.log - gestartet <ctime>"; o arquivo que não abre é o erro |
| `Log(nome, formato, ...)` | `Protocol.Log` | o texto (até 255 bytes); menos em bugreport, client-error e load: o print ("<nome>.log: <texto>") e a data, a hora e a rodada na frente; a linha (até 254 bytes) termina em '\\n'; com a thread do protocolo, vai ao anel, senão ao arquivo |
| `InitWriterBuffers()` | `Queues.InitWriterBuffers` | as filas vazias |
| `GetOrderBufferSpace()` | `Queues.GetOrderBufferSpace` | as vagas da fila das ordens (2.000); sem a thread, sem limite |
| `InsertOrder(tipo, dados)`, `GetOrder` | `Queues.InsertOrder`, `GetOrder` | a fila das ordens (sem a thread, nada; cheia, o erro, e a ordem entra) |
| `InsertReply(tipo, dados)`, `DirectReply(id, formato, ...)`, `LogoutReply(nome)`, `GetReply` | `Queues.*` | a fila das respostas (100; cheia, o erro e a resposta se perde); a direta (o personagem 0: nada; o texto nulo: o erro; até 99 bytes) e a de saída |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| O anel cheio é o erro e a linha entra assim mesmo, por cima da mais velha; o log "error" não reclama | `InsertProtocolOrder` |
| bugreport, client-error e load vão sem o print e sem a data | `Log` |
| Sem a thread de escrita, a ordem se perde em silêncio | `InsertOrder` |
| A fila das ordens cheia é o erro e a ordem entra assim mesmo | `InsertOrder` |
| O personagem 0 da resposta direta não é erro: nada acontece | `DirectReply` |

### Emulador (fatia 1)
- **O mundo:** os nomes dos logs (os especiais, o de 19 letras, o vazio, o nulo), os textos (vazios, com '\\n', longos, Latin-1), a hora e o fuso (o `ctime` e o `localtime`), a rodada, a thread do protocolo e a de escrita ligadas e desligadas, as falhas do fopen e do fclose; as filas e o anel cheios (inserções em lote e o enchimento além do limite). `Log` e `InitLog` de verdade voltam no lugar das capturas do emulador. Os textos acima de 255 bytes não entram direto no anel (transbordariam para a entrada seguinte; o único chamador, `Log`, já corta).
- **O que o teste compara:** os retornos, as chamadas (o print), os erros, os arquivos do sistema operacional falso, os ponteiros e as últimas 64 entradas de cada anel.

## 1a. Fatia 2: as ordens

Em [`orders.go`](../../internal/game/infrastructure/filestore/orders.go). Cada ordem monta os dados e os põe na fila (o `InsertOrder` inline: sem a thread de escrita, os dados se perdem). A criatura é a `filestore.Creature` (os campos que as ordens leem; o nível e a vocação vêm de `TSkill::Get` e de `GetActiveProfession`).

| Original | Go | Tipo | Os dados |
|---|---|---|---|
| `TerminateWriterOrder()` | `Queues.TerminateWriterOrder` | 0 | nenhum: o fim da thread |
| `LogoutOrder(jogador)` | `Queues.LogoutOrder` | 1 | o personagem, o nível, a vocação, a hora do login (sem PlayerData: o erro e 0), os pontos de tutor e a cidade (pela coordenada x do templo: Rookgaard, Carlin, Thais, Port Hope, Kazordoon, Ab'Dendriel, Venore, Ankrahmun, Darashia, Edron; outra: o erro e "Unknown") |
| `PlayerlistOrder(n, nomes, níveis, vocações)`, `KillStatisticsOrder(n, raças, mortos, matadores)` | `Queues.*` | 2, 3 | quantos e os três vetores (os nulos são o erro), sem copiar |
| `PunishmentOrder(gm, nome, IP, motivo, ação, comentário, número, falas, fala, banir IP)` | `Queues.PunishmentOrder` | 4 | quem pune (sem: 0 e "automatic"), o nome, o IP (nulo: vazio), o motivo, a ação, o comentário, o número, o vetor das falas, a fala denunciada e se bane o IP; o nome e o comentário nulos são o erro |
| `CharacterDeathOrder(criatura, nível, assassino, observação, injusta)` | `Queues.CharacterDeathOrder` | 5 | o personagem, o nível, o assassino, a observação, se foi injusta e a hora |
| `AddBuddyOrder`, `RemoveBuddyOrder` | `Queues.*` | 6, 7 | a conta e o amigo (a criatura nula ou que não é jogador: o erro) |
| `DecrementIsOnlineOrder(id)`, `SavePlayerDataOrder()` | `Queues.*` | 8, 9 | o personagem; nenhum |

### Emulador (fatia 2)
- **O mundo:** a criatura na memória do emulador (o id, o nome, o templo nas 10 cidades e fora delas, o tipo, a conta, o PlayerData ou não, os pontos de tutor; o nível e a vocação pelos stubs), os vetores das listas (às vezes nulos), os textos no tamanho dos campos (os maiores transbordariam no original), a thread de escrita ligada e desligada.
- **O que o teste compara:** os erros, os ponteiros da fila e os dados da ordem inserida, lidos da memória do original.

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| WR-1 | **O protocolo, os logs e as filas:** 4 mundos com 1.500 operações (6.000). Cobertura de `protocol.go` e `queue.go`: 100% | L2 | pass |
| Mutação (fatia 1) | 17 de 18 detectadas (1 não compilou) | L2 | pass |
| WR-2 | **As ordens:** 4 mundos com 2.000 operações (8.000). Cobertura de `orders.go`: 100% | L2 | pass |
| Mutação (fatia 2) | 13 de 15 detectadas; as restantes são equivalentes no teste (a vocação já vem num byte; o IP de mais de 15 bytes transbordaria no original) | L2 | pass |
