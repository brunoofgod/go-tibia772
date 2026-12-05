# Módulo original: `writer.c` (a thread de escrita)

- **Status da spec:** completa (2026-12-05). A thread de escrita faz o que o jogo não pode esperar: grava os logs, manda ao QueryManager a saída dos personagens, as punições, as mortes, os amigos e as listas, e devolve ao jogo as respostas (as mensagens diretas e as saídas forçadas). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. O protocolo, os logs e as filas** | `InitProtocol`, `InsertProtocolOrder`, `GetProtocolOrder`, `WriteProtocol`, `ProtocolThreadLoop`, `InitLog`, `Log`, `InitWriterBuffers`, `GetOrderBufferSpace`, `InsertOrder`, `GetOrder`, `InsertReply`, `DirectReply`, `LogoutReply`, `GetReply` | **feita** (2026-12-05) |
| **2. As ordens** | `TerminateWriterOrder` … `SavePlayerDataOrder` | **feita** (2026-12-05) |
| **3. O processamento das ordens** | `ProcessLogoutOrder` … `WriterThreadLoop` | **feita** (2026-12-05) |
| **4. As respostas, o início e o fim** | `ProcessBroadcastReply` … `ExitWriter` e as geradas pelo compilador | **feita** (2026-12-05) |

- **Destino Go:** [`internal/platform/logging`](../../internal/platform/logging/protocol.go) (o `Protocol`: o anel, os arquivos de log; os arquivos pela interface `Files`, a hora e a rodada pela `Clock`) e [`internal/game/infrastructure/filestore`](../../internal/game/infrastructure/filestore/queue.go) (as `Queues`). Os semáforos são a interface `Semaphore`.
- **Prova:** [`test/differential/writer_test.go`](../../test/differential/writer_test.go) (fatia 1) , [`writer2_test.go`](../../test/differential/writer2_test.go) (fatia 2), [`writer3_test.go`](../../test/differential/writer3_test.go) (fatia 3) e [`writer4_test.go`](../../test/differential/writer4_test.go) (fatia 4).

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

## 1b. Fatia 3: o processamento das ordens

Em [`process.go`](../../internal/game/infrastructure/filestore/process.go). Cada ordem vira a consulta ao QueryManager da thread (a interface `filestore.QueryManager`); o lado de fora (o motivo do banimento, o nome da vocação, o Log, o print, a gravação dos personagens) é a `ProcessEnv`. Os dados nulos são o erro "Keine Daten übergeben"; a consulta que falha é o erro do processamento.

| Original | Go | O que faz |
|---|---|---|
| `ProcessLogoutOrder` | `Queues.ProcessLogoutOrder` | a vocação pelo nome (sem artigo, maiúscula); os pontos de tutor acima de 0 vão ao print (nível 3); `logoutGame` |
| `ProcessPlayerlistOrder` | `Queues.ProcessPlayerlistOrder` | `createPlayerlist` (sem jogadores: os vetores nulos); o recorde novo é a resposta a todos ("New record: %d players are logged in.") |
| `ProcessKillStatisticsOrder` | `Queues.ProcessKillStatisticsOrder` | `logKilledCreatures` |
| `ProcessPunishmentOrder` | `Queues.ProcessPunishmentOrder` | em ordem: a anotação (ação 0), o nome bloqueado (1, 3, 5), o banimento da conta (2 a 5; o aviso final em 4 e 5; os dias, -1 para sempre), a denúncia da fala (o canal ou o modo de cada fala; o modo desconhecido é o erro e "Unknown") e o banimento do IP; cada uma com a mensagem direta ao gamemaster, o log "banish" e a saída forçada do punido |
| `ProcessCharacterDeathOrder`, `ProcessAddBuddyOrder`, `ProcessRemoveBuddyOrder`, `ProcessDecrementIsOnlineOrder` | `Queues.*` | a consulta correspondente |
| `WriterThreadLoop` | `Queues.WriterThreadLoop` | tira as ordens até a do fim; a gravação chama `SavePlayerPoolSlots`; o tipo desconhecido é o erro |

### Quirks preservados (fatia 3)
| Quirk | Onde |
|---|---|
| A recusa (o jogador que não existe, o gamemaster, o nome já aprovado, a fala já denunciada) para os passos seguintes; "já denunciado para renomear" e "já banido" não param | `ProcessPunishmentOrder` |
| "Já banido" manda a saída forçada assim mesmo | `ProcessPunishmentOrder` |
| A denúncia usa o número devolvido pela anotação ou pelo banimento (0 sem eles) | `ProcessPunishmentOrder` |
| As respostas da denúncia só vão ao gamemaster na ação 6; o log vai sempre | `ProcessPunishmentOrder` |
| Sem falas (o número 0 ou o vetor nulo) é o erro e o banimento do IP não acontece | `ProcessPunishmentOrder` |

### Emulador (fatia 3)
- **O mundo:** as consultas do QueryManager registram os argumentos (os vetores inteiros) e devolvem resultados sorteados (e as saídas: o recorde, o número, o aviso final, os dias); `GetBanishmentReason` é "Reason <n>"; `Log`, `print` e `SavePlayerPoolSlots` registram; o vetor das falas é um array simples. As ordens chamadas uma a uma (às vezes com os dados nulos) e em lote pelo laço da thread (com o tipo desconhecido e o fim). As vocações fora da tabela, as ações de 0 a 7, as falas em todos os modos e canais.
- **O que o teste compara:** as chamadas em ordem (as consultas, o Log, o print), os erros, os ponteiros das filas e as respostas inseridas.

## 1c. Fatia 4: as respostas, o início e o fim

Em [`writer.go`](../../internal/game/infrastructure/filestore/writer.go). O lado do jogo das respostas é a `ReplyEnv` (os jogadores são opacos); a conexão e as threads são o `WriterSystem` (o id 0 é a falha), e o `Writer` guarda os ids das threads e a conexão.

| Original | Go | O que faz |
|---|---|---|
| `ProcessBroadcastReply` | `Queues.ProcessBroadcastReply` | `BroadcastMessage(0x15, texto)`: o texto é o formato |
| `ProcessDirectReply` | `Queues.ProcessDirectReply` | o jogador online (`GetPlayer(id)`) recebe `SendMessage(conexão, 0x16, "%s", texto)` |
| `ProcessLogoutReply` | `Queues.ProcessLogoutReply` | o jogador online (`GetPlayer(nome)`): o efeito 15 e `StartLogout(true, true)` |
| `ProcessWriterThreadReplies` | `Queues.ProcessWriterThreadReplies` | processa a fila inteira (o tipo desconhecido é o erro) |
| `ClearPlayers` | `Writer.ClearPlayers` | `clearIsOnline`; a falha e os personagens que estavam marcados são o erro |
| `InitWriter` | `Writer.InitWriter` | a conexão (o buffer: 66 bytes por jogador + 2, no mínimo 0x4000), `ClearPlayers`, o anel do protocolo e a thread dele, as filas e a thread de escrita; as falhas são a exceção ("cannot connect to query manager", "cannot start protocol thread", "cannot start writer thread") |
| `AbortWriter` | `Writer.AbortWriter` | zera a thread de escrita, cancela o id 0 e sobe o semáforo das vagas das ordens |
| `ExitWriter` | `Writer.ExitWriter` | a linha vazia ao protocolo e a ordem do fim à escrita, espera as threads e fecha a conexão |
| `__static_initialization_and_destruction_0`, `__tcf_0` … `__tcf_4`, o construtor global | — | os 5 semáforos e os globais viram campos das `Queues` e do `Protocol` |
| `vector<TReportedStatement>::operator()` | `[]Statement` | o vector vira slice |

### Quirks preservados (fatia 4)
| Quirk | Onde |
|---|---|
| O texto da mensagem a todos vai como o formato (um '%' no texto seria interpretado) | `ProcessBroadcastReply` |
| O cancelamento vai ao id 0: a thread já foi zerada antes | `AbortWriter` |
| A conexão que não conecta fica guardada (a exceção não a apaga) | `InitWriter` |

### Divergência documentada
- O original não zera o ponteiro da conexão no fim (um segundo `ExitWriter` a apagaria de novo); o Go a zera. Não é observável no emulador (o destrutor é falso).

### Emulador (fatia 4)
- **O mundo:** 5 jogadores, online ou não por id e por nome; as respostas inseridas pelas funções de verdade (a direta, a de saída, a mensagem a todos, os dados nulos e os tipos desconhecidos); as threads ligadas ou não, a conexão ou não, os anéis do protocolo e das ordens às vezes cheios; a conexão que falha, `MaxPlayers` em volta do mínimo do buffer, `StartThread` que falha. Os semáforos registram (`SemRecord`), e `pthread_cancel` ganhou o modelo na libc.
- **O que o teste compara:** as chamadas em ordem (as mensagens, o efeito, a saída, as threads, os semáforos, a conexão), os erros, a exceção, os ids das threads, os 6 ponteiros e as entradas inseridas pelo fim.

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| WR-1 | **O protocolo, os logs e as filas:** 4 mundos com 1.500 operações (6.000). Cobertura de `protocol.go` e `queue.go`: 100% | L2 | pass |
| Mutação (fatia 1) | 17 de 18 detectadas (1 não compilou) | L2 | pass |
| WR-2 | **As ordens:** 4 mundos com 2.000 operações (8.000). Cobertura de `orders.go`: 100% | L2 | pass |
| Mutação (fatia 2) | 13 de 15 detectadas; as restantes são equivalentes no teste (a vocação já vem num byte; o IP de mais de 15 bytes transbordaria no original) | L2 | pass |
| WR-3 | **O processamento das ordens:** 4 mundos com 1.500 operações (6.000). Cobertura de `process.go`: 100% | L2 | pass |
| Mutação (fatia 3) | 24 de 24 detectadas (uma depois de o gerador dar falas vazias não nulas) | L2 | pass |
| WR-4 | **As respostas, o início e o fim:** 4 mundos com 1.500 operações (6.000). Cobertura de `writer.go`: 100% | L2 | pass |
| Mutação (fatia 4) | 19 de 19 detectadas (1 não compilou) | L2 | pass |
