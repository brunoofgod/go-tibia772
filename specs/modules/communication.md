# Módulo original: `communication.c` (a comunicação com os clientes)

- **Status da spec:** em andamento. O módulo é o lado de rede do servidor: a thread que aceita as conexões, uma thread por cliente (com as pilhas próprias), a leitura e a escrita no socket (com a criptografia XTEA), o login (o registro no QueryManager, a fila de espera) e a carga da rede (a detecção do lag). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. A carga, as conexões ativas e a fila de espera** | as pilhas das threads (drop), `InitLoadHistory`, `LagDetected`, `NetLoad`, `NetLoadSummary`, `NetLoadCheck`, `IncrementActiveConnections`, `DecrementActiveConnections`, `GetWaitinglistEntry`, `InsertWaitinglistEntry`, `DeleteWaitinglistEntry`, `GetWaitinglistPosition`, `CheckWaitingTime` e o store da fila | **feita** (2026-12-04) |
| **2. O socket** | `WriteToSocket`, `SendLoginMessage`, os dois `SendData`, `ReadFromSocket`, `CallGameThread`, `CheckConnection`, `ReceiveCommand` | **feita** (2026-12-04) |
| **3. O login** | `PerformRegistration`, `HandleLogin` | **feita** (2026-12-04) |
| 4. As threads | `CommunicationThread`, `HandleConnection`, `OpenSocket`, `AcceptorThreadLoop`, `CheckThreadlibVersion`, `InitCommunication`, `ExitCommunication` e as geradas pelo compilador | a fazer |

- **Destino Go:** [`internal/network/domain/communication`](../../internal/network/domain/communication/load.go): o `Comm` (as globais do módulo: os limites, o histórico, os contadores, o lag, o adiamento, as conexões ativas e a fila), o `communication.Env` (a rodada, os logs, os prints e os contadores do jogo) e o `Locker` (o `CommunicationThreadMutex`).
- **Prova:** [`test/differential/communication_test.go`](../../test/differential/communication_test.go) (fatia 1), [`communication2_test.go`](../../test/differential/communication2_test.go) (fatia 2) e [`communication3_test.go`](../../test/differential/communication3_test.go) (fatia 3).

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

## 1a. Fatia 2: o socket

Em [`socket.go`](../../internal/network/domain/communication/socket.go). As chamadas do sistema operacional são o `communication.Socket` (cada uma devolve o resultado e o errno); a cifra XTEA, o `rand_r`, o `DelayThread`, o jogo (se roda, o pid da thread, o `kill`) e o `HandleLogin` são o `communication.IOEnv`. O `Conn` ganhou o cabeçalho do pacote de entrada (`InHeader`, +0x0) e o `WaitingForACK` (+0x804).

| Original | Go | O que faz |
|---|---|---|
| `WriteToSocket(c, buf, n)` | `Comm.WriteToSocket` | completa `buf[2:2+n]` até múltiplo de 8 com o `rand_r` do `Random` da conexão, cifra os blocos, põe o tamanho em `buf[0:2]` e escreve: EINTR repete; EAGAIN espera (`DelayThread(0, 100000)`) até 50 vezes; EPIPE, ECONNRESET e o EAGAIN esgotado vão ao log ("Verbindung an Socket %d zusammengebrochen."); o resto (e a escrita 0) é o erro. Soma o enviado mais 0x30 à carga |
| `SendLoginMessage(c, tipo, texto, espera)` | `Comm.SendLoginMessage` | o tipo (0x14 erro, 0x15 aviso, 0x16 espera), o texto (até 290 bytes) e a espera (1 a 255, no tipo 0x16), com os tamanhos; os inválidos são o erro e verdadeiro |
| `SendData(c)` | `Comm.SendData` | o que está pronto no anel (de `Read` a `Commit`, dando a volta) com o tamanho; avança `Read` |
| `SendData(c, dados, n)` | `Comm.SendRaw` | os dados no anel a partir do byte 2, `Read` 0 e `Commit` n+2, e o `SendData` |
| `ReadFromSocket(c, buf, n)` | `ReadFromSocket` | lê n bytes: EINTR repete; EAGAIN no meio espera (`usleep`) até 50 vezes; o fim devolve o que leu; o erro, -1 |
| `CallGameThread(c)` | `Comm.CallGameThread` | com o jogo rodando, `DataPending` e o SIGUSR1 à thread do jogo; sem ele, o erro, "The server is not online." e falso |
| `CheckConnection(c)` | `CheckConnection` | o `poll` sem espera: verdadeiro se não há o que ler |
| `ReceiveCommand(c)` | `Comm.ReceiveCommand` | o tamanho(2) (o fim: falso; o erro: verdadeiro; 1 byte: o print e verdadeiro); o grande ou vazio é descartado em leituras de 0x800 e verdadeiro; no login (estado 2) o pacote aberto vai ao `InData` e a `HandleLogin` (com `alarm(0)`); no jogo, criptografado a partir do cabeçalho (o tamanho de fora múltiplo de 8, o de dentro de 1 a 0x7fd) e `CallGameThread`. O cortado e os de tamanho ruim são descartados e o próximo é lido; com `DataPending`, `WaitingForACK` e verdadeiro |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| O tipo, o texto ou a espera inválidos são o erro e devolvem verdadeiro | `SendLoginMessage` |
| O enchimento conta o pacote sem os 2 bytes do tamanho dele: os bytes até o múltiplo de 8 são o lixo da pilha (aqui zeros) e o `WriteToSocket` completa mais 6 com o `rand_r` | `SendData` |
| Os dados vão ao anel a partir do byte 2 (os 2 primeiros ficam como estavam) | `SendRaw` |
| O erro da leitura do tamanho devolve verdadeiro (a conexão continua); o da leitura do pacote manda "Internal error" e devolve falso | `ReceiveCommand` |
| O descarte lê por cima do cabeçalho e do `InData` e conta na carga até a leitura que falhou (-1 + 0x30) | `ReceiveCommand` |

### Emulador (fatia 2)
- **O socket:** o `write`, o `read`, o `poll` e o `alarm` do emulador seguem um modelo (`SocketWrite`: [resultado, errno] de cada escrita; `SocketStream`: os bytes que chegam; `SocketRead`: [limite, errno] de cada leitura; `Poll`); o `kill` devolve o próximo de `KillRet`. O lado Go tem o mesmo modelo.
- **O mundo:** as 4 primeiras conexões de verdade, com o estado, o socket, o `Random`, a chave, o pacote de entrada, os flags, o nome e o anel (às vezes dando a volta) sorteados; os comandos do cliente (abertos no login, cifrados no jogo, com os tamanhos nas fronteiras, às vezes cortados); as falhas das escritas e leituras (EINTR, EAGAIN até esgotar, EPIPE, ECONNRESET, outras) e a conexão NULL.
- **O real e os stubs:** as funções de `communication.c`, o `rand_r` e o XTEA são os de verdade; `DelayThread`, `GameRunning`, `GetGameThreadPID`, `HandleLogin`, `print` e o semáforo são stubs.
- **O que o teste compara:** o retorno, as escritas (no `SendData`, decifradas e sem os bytes de lixo da pilha), os `kill`, as esperas, o `alarm`, o `HandleLogin`, os erros, os prints, os logs, os totais da carga e as conexões (o cabeçalho e o `InData`, o tamanho, os flags, o anel, `Read`, `Commit` e `Random`).

## 1b. Fatia 3: o login

Em [`login.go`](../../internal/network/domain/communication/login.go). O QueryManager (a conexão do pool, `loginGame`, `decrementIsOnline`) é o `communication.QueryManager`; o slot do pool (o `TPlayerData`) é o `communication.Slot`; o pool, o RSA e o estado do jogo são o `communication.LoginEnv`; `PrivateWorld` e `TERMINALVERSION` são o `LoginConfig`.

| Original | Go | O que faz |
|---|---|---|
| `PerformRegistration(c, nome, conta, senha, gm)` | `Comm.PerformRegistration` | sem o QueryManager: o erro e "Internal error". O cliente que caiu ou mandou mais dados (o `poll`) é largado em silêncio. "Spieler ... loggt ein." e o `loginGame`: cada recusa (1 a 15) com o print ou o log dela e a mensagem; -1 e os desconhecidos, "Internal error". No sucesso: o cliente caiu, `decrementIsOnline`; a conta 0, o erro e a mensagem; o nome cortado em 29; a conta premium ativada (a mensagem 0x15); o log da entrada; o slot (`AssignPlayerPoolSlot(id, true)`; sem ele, o erro, `decrementIsOnline` e "too many players"); o slot desta thread (ou o de outra sem conta) recebe o sexo, a conta, o nome, os direitos, a guilda, o posto e o título; o desta thread sem amigos, os amigos |
| `HandleLogin(c)` | `Comm.HandleLogin` | o comando 0x0a; o bloco RSA decifrado (o erro: "corrupt data") com a chave XTEA (que vai à conexão), o terminal, o gamemaster, a conta, o nome e a senha (o texto que passa do bloco: "corrupt data"). As recusas: sem nome, o terminal velho, o jogo parado, começando ou terminando. Na fila: cedo, "It's not your turn yet." com os segundos; mais de 60 atrasado, sai da fila e é tratado como fora dela; a espera (`CheckWaitingTime`) que não acabou volta à fila; senão sai da fila e se registra. Fora da fila: o registro; a conta grátis num mundo só premium (ou em Rookgaard só premium) é recusada; quem não está online e tem de esperar entra na fila (o slot é devolvido: `decrementIsOnline` e o sticky ou o `Release`). O que entra: o slot desta thread ganha um sticky e é solto; o `InData` vira o comando 0x0b (o terminal e o personagem), o anel é zerado, `Login` e `CallGameThread` |

### Quirks preservados (fatia 3)
| Quirk | Onde |
|---|---|
| O nome do chamador volta cortado em 29 bytes | `PerformRegistration` |
| O slot de outra thread só recebe a conta se ainda não tem uma; os amigos, só o desta thread sem amigos | `PerformRegistration` |
| Quem está na fila entra sem a verificação de "só premium" nem a de quem já está online | `HandleLogin` |
| A recusa 8 (a conta apagada) diz "Accountnumber or password is not correct." | `PerformRegistration` |

### Emulador (fatia 3)
- **O mundo:** as conexões e o socket da fatia 2 (o `poll` às vezes muda entre as duas verificações), os limites (às vezes um mundo só premium), `PrivateWorld`, a fila (preenchida pelo próprio login e por inserções na vez, cedo ou atrasadas), os 2 slots do pool (o desta thread e o de outra, com ou sem conta, direitos e amigos) e os pacotes de login (o comando errado, os terminais nas fronteiras de `TERMINALVERSION`, o nome vazio, os textos que passam do bloco).
- **O real e os stubs:** `HandleLogin`, `PerformRegistration`, a fila, `CheckWaitingTime`, `SendLoginMessage`, `Login` e o XTEA são os de verdade; o QueryManager (a conexão às vezes cai entre o registro e a devolução do slot), o pool, o RSA (que não mexe no bloco ou lança `char*`), `IsPlayerOnline`, o estado do jogo e os contadores são stubs.
- **O que o teste compara:** o da fatia 2, mais o estado, a chave e o anel das conexões, a fila e a memória dos 2 slots.

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CM-1 | **A carga, as conexões ativas e a fila de espera:** 6 mundos com 5.000 operações (30.000), em 2 pedaços. Cobertura: 100% de `load.go` e `waitinglist.go` menos o semáforo (nil no teste) | L2 | pass |
| Mutação (fatia 1) | 20 de 23 detectadas (depois das fronteiras no gerador); 1 equivalente (`EmergencyPing` não faz nada no estado 3); 2 fronteiras não alcançadas (a rodada 3599 exata no lag; os de Rookgaard online iguais ao limite com um premium de Rookgaard à frente) | L2 | pass |
| CM-2 | **O socket:** 4 mundos com 2.000 operações (8.000), em 2 pedaços. Cobertura de `socket.go`: 100% | L2 | pass |
| Mutação (fatia 2) | 20 de 22 detectadas; as 2 restantes são equivalentes (o laço da cifra com `i < n`, que com os blocos começando no byte 2 é o mesmo; `off+n >= outRing+1`) | L2 | pass |
| CM-3 | **O login:** 4 mundos com 2.000 operações (8.000), em 2 pedaços. Cobertura de `login.go`: 100% | L2 | pass |
| Mutação (fatia 3) | 22 de 22 detectadas | L2 | pass |
