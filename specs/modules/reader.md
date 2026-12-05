# Módulo original: `reader.c` (a thread de leitura)

- **Status da spec:** completa (2026-12-05). A thread de leitura carrega o que o jogo não pode esperar ler: os setores do mapa original (para o refresh) e os dados dos personagens (o slot do pool), e devolve as respostas, que o jogo processa na sua vez. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. As filas e as ordens** | `InitReaderBuffers`, `InsertOrder`, `GetOrder`, `InsertReply`, `GetReply`, `TerminateReaderOrder`, `LoadSectorOrder`, `LoadCharacterOrder` | **feita** (2026-12-05) |
| **2. O processamento, o início e o fim** | `ProcessLoadSectorOrder` … `ExitReader` e as geradas pelo compilador | **feita** (2026-12-05) |

- **Faixa de endereços:** `0x080df190`–`0x080e01ee`
- **Destino Go:** [`internal/game/infrastructure/readerthread`](../../internal/game/infrastructure/readerthread/queue.go) (as filas) e [`process.go`](../../internal/game/infrastructure/readerthread/process.go) (o `Reader`). Os semáforos são a interface `Semaphore`; o `DelayThread` da espera é a função `Delay`.
- **Prova:** [`test/differential/reader_test.go`](../../test/differential/reader_test.go) (fatia 1) e [`reader2_test.go`](../../test/differential/reader2_test.go) (fatia 2).

## 1. Estado global
| Variável original | Descrição | Destino Go |
|---|---|---|
| `OrderBuffer[200]` (0x14 cada: tipo, x, y, z, personagem), `OrderPointerWrite`, `OrderPointerRead` | a fila das ordens | `Queues.Orders`, `OrderWrite`, `OrderRead` |
| `OrderBufferEmpty` (200), `OrderBufferFull` (0) | os semáforos das vagas e das ordens | `Queues.OrderEmpty`, `OrderFull` |
| `ReplyBuffer[200]` (0x18 cada: tipo, x, y, z, dados, tamanho), `ReplyPointerWrite`, `ReplyPointerRead` | a fila das respostas (sem semáforo) | `Queues.Replies`, `ReplyWrite`, `ReplyRead` |
| `HelpBuffer` (`TDynamicWriteBuffer` de 0x10000) | o buffer do setor carregado | `Reader.Help` (`NewHelpBuffer`) |
| `ReaderThread` | a thread | `Reader.Thread` |

## 2. Fatia 1: as filas e as ordens

| Original | Go | O que faz |
|---|---|---|
| `InitReaderBuffers()` | `Queues.InitReaderBuffers` | as filas vazias |
| `InsertOrder(tipo, x, y, z, personagem)`, `GetOrder` | `Queues.InsertOrder`, `GetOrder` | a fila das ordens (cheia: o erro, e a ordem espera a vaga no semáforo) |
| `InsertReply(tipo, x, y, z, dados, tamanho)`, `GetReply` | `Queues.InsertReply`, `GetReply` | a fila das respostas; cheia, o erro e `DelayThread(5, 0)` até abrir a vaga |
| `TerminateReaderOrder()` | `Queues.TerminateReaderOrder` | a ordem 0: o fim da thread |
| `LoadSectorOrder(x, y, z)` | `Queues.LoadSectorOrder` | a ordem 1: o setor |
| `LoadCharacterOrder(id)` | `Queues.LoadCharacterOrder` | a ordem 2: o personagem (no último campo) |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| Diferente da escrita, a ordem entra mesmo sem a thread (não há a checagem) | `InsertOrder` |
| A fila das respostas cheia não perde a resposta: o erro se repete a cada espera de 5 segundos | `InsertReply` |
| Na resposta do personagem, o campo do tamanho leva o id | `Reply.Size` |

### Emulador (fatia 1)
- **O mundo:** os ponteiros sorteados às vezes (vazias, quase cheias, cheias e além), as ordens e as respostas de todos os tipos (e os desconhecidos), os dados das respostas de vários tamanhos e às vezes nulos. Os semáforos e o `DelayThread` registram; cada espera solta de 0 a 3 respostas (a última solta todas), como o jogo faria. Os ponteiros negativos ficam de fora (seriam índices fora do anel no original).
- **O que o teste compara:** as chamadas (os semáforos e as esperas, em ordem), os erros, os 4 ponteiros, a ordem e a resposta inseridas e as tiradas.

## 2a. Fatia 2: o processamento, o início e o fim

| Original | Go | O que faz |
|---|---|---|
| `ProcessLoadSectorOrder(x, y, z)` | `Reader.ProcessLoadSectorOrder` | lê `ORIGMAPPATH/xxxx-yyyy-zz.sec` (sem o arquivo, nada): os campos com "Refresh" vão ao `HelpBuffer` (a coordenada e os objetos, por `LoadObjects`), os outros são só conferidos; com algo no buffer, a resposta 0 leva uma cópia; o erro de leitura é o erro ("Fehler beim Laden der Datei") e nada volta |
| `ProcessLoadCharacterOrder(id)` | `Reader.ProcessLoadCharacterOrder` | `AssignPlayerPoolSlot(id, true)`: o slot travado por esta thread fica seguro e solto, e a resposta 1 leva o id; travado pela thread do jogo, nada; por outra, tira a segurança, espera 1 segundo e tenta de novo; sem slot, o erro |
| `ReaderThreadLoop` | `Reader.ReaderThreadLoop` | as ordens até a do fim (o tipo desconhecido é o erro) |
| `ProcessSectorReply(fn, x, y, z, dados, tamanho)` | `Reader.ProcessSectorReply` | entrega o setor ao jogo (os dados são apagados depois) |
| `ProcessCharacterReply(fn, id)` | `Reader.ProcessCharacterReply` | `AttachPlayerPoolSlot(id, true)`: entrega os dados, tira a segurança e solta o slot; sem o slot, só tira a segurança |
| `ProcessReaderThreadReplies(setor, personagem)` | `Reader.ProcessReaderThreadReplies` | processa a fila das respostas (o tipo desconhecido é o erro) |
| `InitReader`, `ExitReader` | `Reader.InitReader`, `ExitReader` | as filas vazias e a thread (a falha é a exceção "cannot start reader thread"); a ordem do fim e a espera pela thread |
| `__static_initialization_and_destruction_0`, `__tcf_0` … `__tcf_2`, o construtor global | `NewHelpBuffer` e os campos das `Queues` | os semáforos (200 vagas, 0 ordens) e o `HelpBuffer` |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| O slot travado pela thread do jogo não recebe resposta e a segurança tomada pelo `AssignPlayerPoolSlot` fica | `ProcessLoadCharacterOrder` |
| O `HelpBuffer` é um só, reaproveitado: a posição volta a 0 depois de abrir o arquivo | `ProcessLoadSectorOrder` |
| O erro de leitura deixa o setor sem resposta (o jogo não fica sabendo) | `ProcessLoadSectorOrder` |

### Emulador (fatia 2)
- **Os setores:** o mundo dos patches (os arquivos do ORIGMAP com campos "Refresh" ou não, objetos aninhados, tipos inexistentes, coordenadas faltando, separadores inválidos, arquivos vazios ou ausentes) com o léxico e o `LoadObjects` de verdade; o `HelpBuffer` estático é construído no emulador. As ordens chamadas uma a uma e em lote pelo laço (com os tipos desconhecidos).
- **Os personagens:** o mundo do pool (os slots esparsos, cheios e bloqueados; travados por esta thread, pela do jogo e por outras, que os soltam depois de algumas esperas; os arquivos .usr), com `AssignPlayerPoolSlot`, `AttachPlayerPoolSlot` e companhia de verdade; os callbacks são `RefreshSector` e `SendMails`, registrados. `InitReader` com `StartThread` que falha; `ExitReader` com a thread ou não (a ordem do fim que sobra, sem a thread para tirá-la, é tirada pelo teste).
- **O que o teste compara:** os erros, os prints, os Logs, as chamadas (as esperas e os callbacks), os arquivos, os slots do pool que mudaram, a exceção, a thread, os 4 ponteiros e as respostas inseridas.

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| RD-1 | **As filas e as ordens:** 4 mundos com 2.000 operações (8.000). Cobertura de `queue.go`: 100% | L2 | pass |
| Mutação (fatia 1) | 18 de 18 detectadas (1 não compilou) | L2 | pass |
| RD-2 | **O processamento, o início e o fim:** 6 mundos do pool com 150 operações e 8 mundos dos setores com 60. Cobertura de `process.go`: 100% | L2 | pass |
| Mutação (fatia 2) | 23 de 23 detectadas (1 não compilou) | L2 | pass |
