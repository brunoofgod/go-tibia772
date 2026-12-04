# Módulo original: `communication.c` (a comunicação com os clientes)

- **Status da spec:** em andamento. O módulo é o lado de rede do servidor: a thread que aceita as conexões, uma thread por cliente (com as pilhas próprias), a leitura e a escrita no socket (com a criptografia XTEA), o login (o registro no QueryManager, a fila de espera) e a carga da rede (a detecção do lag). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. A carga, as conexões ativas e a fila de espera** | as pilhas das threads (drop), `InitLoadHistory`, `LagDetected`, `NetLoad`, `NetLoadSummary`, `NetLoadCheck`, `IncrementActiveConnections`, `DecrementActiveConnections`, `GetWaitinglistEntry`, `InsertWaitinglistEntry`, `DeleteWaitinglistEntry`, `GetWaitinglistPosition`, `CheckWaitingTime` e o store da fila | **feita** (2026-12-04) |
| 2. O socket | `WriteToSocket`, `SendLoginMessage`, os dois `SendData`, `ReadFromSocket`, `CallGameThread`, `CheckConnection`, `ReceiveCommand` | a fazer |
| 3. O login | `PerformRegistration`, `HandleLogin` | a fazer |
| 4. As threads | `CommunicationThread`, `HandleConnection`, `OpenSocket`, `AcceptorThreadLoop`, `CheckThreadlibVersion`, `InitCommunication`, `ExitCommunication` e as geradas pelo compilador | a fazer |

- **Destino Go:** [`internal/network/domain/communication`](../../internal/network/domain/communication/load.go): o `Comm` (as globais do módulo: os limites, o histórico, os contadores, o lag, o adiamento, as conexões ativas e a fila), o `communication.Env` (a rodada, os logs, os prints e os contadores do jogo) e o `Locker` (o `CommunicationThreadMutex`).
- **Prova:** [`test/differential/communication_test.go`](../../test/differential/communication_test.go) (fatia 1).

## 1. Fatia 1

### As pilhas das threads (drop)
O original dá a cada thread de comunicação uma pilha de 64 KiB de um vetor de 1.100 (`UseOwnStacks`), preenchida com `0xaa` para medir o uso no fim. As goroutines têm a pilha delas, então as 5 funções (`Init`, `Get`, `Attach`, `Release`, `ExitCommunicationThreadStacks`) não existem no Go.

### A carga da rede (`load.go`)
| Original | Go | O que faz |
|---|---|---|
| `InitLoadHistory()` | `Comm.InitLoadHistory` | zera o histórico (360 rodadas), o ponteiro, a carga total, os bytes enviados e recebidos, o fim do lag e o adiamento; abre o log "netload" |
| `LagDetected()` | `Comm.LagDetected` | a rodada ainda não passou do fim do lag |
| `NetLoad(n, sent)` | `Comm.NetLoad` | soma os bytes enviados ou recebidos (com o semáforo) |
| `NetLoadSummary()` | `Comm.NetLoadSummary` | os dois totais no log "netload" ("gesendet", "empfangen"), zerados depois |
| `NetLoadCheck()` | `Comm.NetLoadCheck` | os bytes recebidos desde a última vez (o `LastRecv` estático; negativo: nada) por jogador entram no histórico. Depois da rodada 3599, com 50 jogadores ou mais e a carga abaixo da metade da média: "Lag erkannt!", 30 rodadas de lag, as contas grátis adiadas (`(online − (MaxPlayers − 2·buffer))·30/buffer` rodadas, ou 60 sem o buffer premium; o adiamento só cresce) e `EmergencyPing` nas conexões dos estados 3 a 6 |
| `IncrementActiveConnections`, `DecrementActiveConnections` | idem | o contador `ActiveConnections` (com o semáforo) |

### A fila de espera (`waitinglist.go`)
A entrada (0x2c bytes): a próxima, o nome (até 31 bytes), a rodada da última pergunta, a conta grátis, Rookgaard e `Sleeping` (deixou de perguntar). O nome é comparado sem maiúsculas (`stricmp`).

| Original | Go | O que faz |
|---|---|---|
| `GetWaitinglistEntry(name, &next, &free, &newbie)` | `Comm.GetWaitinglistEntry` | a entrada do nome (as saídas ficam como estavam sem ela) |
| `InsertWaitinglistEntry(name, next, free, newbie)` | `Comm.InsertWaitinglistEntry` | a que existe é atualizada (sem o log); a nova vai ao fim, com "Füge %s in die Warteschlange ein." |
| `DeleteWaitinglistEntry(name)` | `Comm.DeleteWaitinglistEntry` | tira a primeira do nome |
| `GetWaitinglistPosition(name, free, newbie)` | `Comm.GetWaitinglistPosition` | tira do começo quem não pergunta há mais de 60 rodadas ("Lösche %s aus der Warteliste wegen Inaktivität."); conta os que estão à frente, menos os que não perguntam há mais de 5 (que deixam de contar para sempre), em 4 grupos (grátis/premium × Rookgaard/não). A posição: grátis em Rookgaard, todos; grátis fora, os de fora e os de Rookgaard grátis se há vaga grátis lá; premium em Rookgaard, os premium; premium fora, os premium de fora e os premium de Rookgaard se há vaga lá; mais 1 |
| `CheckWaitingTime(name, conn, free, newbie)` | `Comm.CheckWaitingTime` | a espera (0: entra), na ordem: o buffer das ordens quase cheio (posição/2 + 10), as contas grátis adiadas (posição/2 + o que falta), o servidor cheio para as grátis (o buffer premium; + 5) ou para todos (+ 3), Rookgaard cheia (+ 3) ou cheia para as grátis (+ 5); com o print do motivo. Até 240; a espera vai ao cliente (`SendLoginMessage` 0x16) com o motivo e "You are at place %d on the waiting list." |
| `store<TWaitinglistEntry,100>::getFreeItem`, `list<...>::append` | `Waitinglist` | as entradas são valores Go |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| O lag é a carga abaixo da metade da média do histórico (`TotalLoad/720`, não `/360`) | `NetLoadCheck` |
| `EmergencyPing` é chamado também nas conexões do login (estado 3), onde não faz nada | `NetLoadCheck` |
| A entrada atualizada mantém `Sleeping`: quem parou de perguntar não volta a contar para os de trás | `InsertWaitinglistEntry` |
| Quem não vai a Rookgaard conta os que vão (à frente) só enquanto há vaga lá | `GetWaitinglistPosition` |

### Emulador (fatia 1)
- **O mundo:** os limites sorteados (`MaxPlayers`, `PremiumPlayerBuffer`, `MaxNewbies`, `PremiumNewbieBuffer`), a rodada que avança (com saltos além dos 60), os jogadores online, os de Rookgaard e o espaço das ordens (às vezes nas fronteiras), o adiamento (às vezes no limite da espera) e o estado e o relógio das 8 primeiras conexões de verdade; 8 nomes com as variantes de maiúsculas e um Latin-1.
- **O real e os stubs:** as funções de `communication.c` e `EmergencyPing` são as de verdade; `GetPlayersOnline`, `GetNewbiesOnline`, `GetOrderBufferSpace`, `SendLoginMessage`, `SendPing`, `print` e o semáforo são stubs. O construtor estático do store não roda no emulador: o teste cria a lista vazia dos blocos.
- **O que o teste compara:** o retorno, as chamadas, os prints, os logs, o histórico, as globais (o ponteiro, a carga, os totais, o `LastRecv`, o lag, o adiamento, as conexões ativas), a fila inteira e o relógio das conexões.

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CM-1 | **A carga, as conexões ativas e a fila de espera:** 6 mundos com 5.000 operações (30.000), em 2 pedaços. Cobertura: 100% de `load.go` e `waitinglist.go` menos o semáforo (nil no teste) | L2 | pass |
| Mutação (fatia 1) | 20 de 23 detectadas (depois das fronteiras no gerador); 1 equivalente (`EmergencyPing` não faz nada no estado 3); 2 fronteiras não alcançadas (a rodada 3599 exata no lag; os de Rookgaard online iguais ao limite com um premium de Rookgaard à frente) | L2 | pass |
