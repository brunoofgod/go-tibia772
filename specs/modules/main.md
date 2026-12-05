# Módulo original: `main.c` (o relógio, os sinais e o ciclo de vida do servidor)

- **Status da spec:** completa (2026-12-05). O `main.c` é o ponto de entrada: lê os argumentos, vira daemon, trava o PID, inicializa todos os módulos, roda o laço (a batida pelo SIGALRM, os dados da rede pelo SIGUSR1) e desliga ou reinicia. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. O relógio** | `ProcessCommand`, `AdvanceGame` e o estático | **feita** (2026-12-05) |
| **2. O tempo e os sinais** | `HandlerSigAlarm`, `TimeReset`, `InitTime`, `ExitTime`, `SigHupHandler`, `SigAbortHandler`, `HandlerSigUsr1`, `DefaultHandler`, `ErrorHandler`, `InitSignalHandler`, `ExitSignalHandler` | **feita** (2026-12-05) |
| **3. O ciclo de vida** | `UnlockGame`, `LockGame`, `LoadWorldConfig`, `InitAll`, `ExitAll`, `LaunchGame`, `DaemonInit`, `main` | **feita** (2026-12-05) |

- **Faixa de endereços:** `0x0804b2b0`–`0x0804cc7e`
- **Destino Go:** [`internal/game/application/gameloop`](../../internal/game/application/gameloop/advance.go): o `Clock` (os contadores, a rodada, a batida, o reinício) os [`Signals`](../../internal/game/application/gameloop/signals.go) (os tratadores sobre a interface `SignalEnv`) e o [`Lifecycle`](../../internal/game/application/gameloop/lifecycle.go) (o servidor sobre a `LifecycleEnv`; a trava é o `PidLock`).
- **Prova:** [`test/differential/gameloop_test.go`](../../test/differential/gameloop_test.go) (fatia 1), [`gameloop2_test.go`](../../test/differential/gameloop2_test.go) (fatia 2), [`lifecycle_test.go`](../../test/differential/lifecycle_test.go) (fatia 3) e [`pidlock_test.go`](../../internal/game/application/gameloop/pidlock_test.go) (a trava, L1).

## 1. Estado global
| Variável original | Destino Go |
|---|---|
| `CreaturesTimeCounter`, `SkillTimeCounter`, `CronTimeCounter`, `OtherTimeCounter` (0), `NextMinute` (60), `OldAmbiente` (-1), `Lag` (os estáticos de `AdvanceGame`) | `Clock.Creatures`, `Skills`, `Cron`, `Other`, `NextMinute`, `OldAmbiente`, `Lag` (`NewClock`) |
| `RoundNr`, `Beat`, `RebootTime`, `Reboot`, `SaveMapOn` | `Clock.Round`, `Beat`, `RebootTime`, `Reboot`, `SaveMapOn` |
| `SigAlarmCounter`, `SigUsr1Counter` | `Signals.AlarmCounter`, `Usr1Counter` |

## 2. Fatia 1: o relógio
| Original | Go | O que faz |
|---|---|---|
| `ProcessCommand()` | `Clock.ProcessCommand` | o comando do monitor na memória compartilhada: o 1 é a mensagem a todos (`BroadcastMessage(0x12, "%s", texto)`); outro é o erro; e o comando é apagado |
| `AdvanceGame(atraso)` | `Clock.AdvanceGame` | soma o atraso aos 4 contadores; acima de 1.749 as criaturas, de 1.499 o cron, de 1.249 as habilidades (cada um volta 1.000); acima de 999, a rodada: `SetRoundNr`, as conexões, as casas de monstros, as invasões, a comunicação, as respostas das threads de leitura e de escrita, o comando, a luz nova a cada conexão no jogo (estados 3 a 6), a carga da rede a cada 10 rodadas, o minuto e `CleanupDynamicStrings`. O minuto: os cilindros, a lista dos jogadores (a cada 5), a gravação dos personagens (a cada 15), o resumo da rede (no 0), as estatísticas das mortes (no 55), os avisos de 5, 3 e 1 minuto antes do reinício (gravar ou desligar; o de 5 fecha o jogo) e, na hora, o fim (fechar, todos para fora, enviar, o refresh do mapa no reinício, gravar o mapa, o fim). Depois: o atraso acima da batida vai ao log "lag"; até 999 ms as criaturas andam; acima, não andam (o erro, uma vez, depois da rodada 10); e `SendAll` |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| Os contadores voltam 1.000 e não zeram: o atraso grande dispara uma vez só e o resto fica para a próxima | `AdvanceGame` |
| O aviso de lag sai só na primeira batida atrasada seguida, e não antes da rodada 11 | `AdvanceGame` |
| O "Text für Broadcast ist NULL" não acontece: `GetCommandBuffer` só devolve nulo sem comando | `ProcessCommand` |

## 3. Fatia 2: o tempo e os sinais
| Original | Go | O que faz |
|---|---|---|
| `HandlerSigAlarm`, `InitTime`, `ExitTime`, `TimeReset` | `Signals.*` | a batida: conta e arma o `setitimer` de uma vez (a batida em µs); instala o SIGALRM; desarma e ignora; zera a contagem |
| `SigHupHandler`, `ExitSignalHandler` | `Signals.*` | nada |
| `SigAbortHandler` | `Signals.SigAbortHandler` | o print e `AbortWriter` |
| `HandlerSigUsr1` | `Signals.HandlerSigUsr1` | conta |
| `DefaultHandler(sinal)` | `Signals.DefaultHandler` | o print ("SigNr. %d: %s", até 127 bytes), ignora SIGINT, SIGQUIT, SIGTERM, SIGXCPU, SIGXFSZ e SIGPWR, grava o mapa no SIGQUIT, SIGTERM e SIGPWR; o SIGTERM marca o fim para daqui a 6 minutos (os avisos do relógio) e fecha o jogo; os outros acabam já; nunca reinicia |
| `ErrorHandler(sinal)` | `Signals.ErrorHandler` | o erro, o fim, todos para fora e `exit(1)` |
| `InitSignalHandler` | `Signals.InitSignalHandler` | instala os 21 tratadores (pelo `handler()` de mudinc.c: o SIGALRM sem SA_RESTART) e diz quantos deram certo |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| O print diz "Soll=28", mas são 21 tratadores | `InitSignalHandler` |
| O SIGALRM é ignorado por `InitSignalHandler`: só `InitTime` o liga | `InitSignalHandler` |

### Emulador (fatias 1 e 2)
- **O relógio:** os processamentos, a luz, as conexões (estados de 0 a 8), o tempo, a lista, as gravações e as saídas registrados; a memória compartilhada de verdade (o comando, a rodada, o estado) num bloco alocado. O relógio pula para os limites exatos dos contadores, a rodada perto do 10 e do minuto, o reinício logo depois da meia-noite, o estado rodando ou não, os atrasos de 0 a 3.000 ms, os comandos 1, 2 e -1 com e sem texto.
- **Os sinais:** o `handler()` de verdade sobre o `sigaction` (que às vezes falha) e o `setitimer` modelados; os nomes dos sinais (`sys_siglist`, um longo); o print, o `AbortWriter`, o `LogoutAllPlayers` e o tempo registrados; o `exit`.
- **O que os testes comparam:** as chamadas em ordem, os erros, o Log, a saída do processo, os contadores, a rodada, as marcas do reinício e o bloco da memória compartilhada.

## 3a. Fatia 3: o ciclo de vida
| Original | Go | O que faz |
|---|---|---|
| `LockGame()` | `PidLock.LockGame` | `SAVEPATH/game.pid`: existindo com um número que não é 0, a exceção "Game-Server is already running, PID file exists."; sem ele, grava o PID e agenda o `UnlockGame` na saída |
| `UnlockGame()` | `PidLock.UnlockGame` | apaga o arquivo do PID, se o número é o deste processo |
| `LoadWorldConfig()` | `Lifecycle.LoadWorldConfig` | a conexão ao QueryManager (buffer 0x4000; sem ela, o erro e a exceção "cannot connect to querymanager"); `loadWorldConfig` (a falha: o erro e "cannot load world config"): o tipo do mundo, o reinício, o endereço ("%d.%d.%d.%d", até 15 bytes), a porta, os máximos de jogadores e novatos e as reservas premium |
| `InitAll()` | `Lifecycle.InitAll` | a configuração, o login do QueryManager, a configuração do mundo, a memória compartilhada (verbose sem daemon), a trava, o log "game", a semente, os sinais, os módulos (as conexões, a comunicação, as strings, a escrita, a leitura, os objetos, o mapa, a informação, o movimento, a magia, as criaturas, as casas), o relógio e os patches; a exceção char* é o erro "Initialisierungsfehler" e `exit(1)` |
| `ExitAll()` | `Lifecycle.ExitAll` | o fim do jogo, o relógio e os módulos na ordem inversa (o mapa gravado se `SaveMapOn`) |
| `LaunchGame()` | `Lifecycle.LaunchGame` | liga o SIGUSR1, começa o jogo, o print do PID, `SaveMapOn`; enquanto o jogo roda: bloqueia o SIGUSR1 e espera um sinal (`sigpause`); os dados da rede (`ReceiveData`) e as batidas (`AdvanceGame` com a batida vezes as batidas que chegaram); no fim, todos para fora |
| `DaemonInit(nofork)` | `Lifecycle.DaemonInit` | sem nofork, o fork (o pai sai; a falha devolve 1) e a sessão nova; a máscara 0177, o diretório SAVEPATH e todos os arquivos fechados (`sysconf(_SC_OPEN_MAX)`, ou 1.024) |
| `main(argc, argv)` | `Lifecycle.Main` | "daemon" e "nofork"; sem daemon, o banner; `DaemonInit` (a falha: 2); `InitAll`, o `ExitAll` na saída e o jogo; a exceção que escapa do jogo é o erro (std::exception, char*, int ou desconhecida) e nada de reinício; no reinício, a soltura da trava e o `BINPATH/reboot-daily` (o `ExitAll` e o `execv`), senão "Reboot-Skript existiert nicht."; sem reinício, "Beende Game-Server..." |
| `handler(sinal, tratador)` (mudinc.c) | [`sigaction.Handler`](../../internal/platform/sigaction/handler.go) | o `sigaction` com a máscara vazia e SA_RESTART (SA_INTERRUPT no SIGALRM); o tratador antigo ou SIG_ERR |

### Quirks preservados (fatia 3)
| Quirk | Onde |
|---|---|
| O arquivo do PID com 0 deixa o servidor entrar sem gravar o PID nem agendar a soltura | `LockGame` |
| A exceção da inicialização que não é char* não é pega pelo `main` (só o jogo está no `try`) | `main` |
| O `execv` que falha cai no "Reboot-Skript existiert nicht." | `main` |
| O `ExitAll` agendado com `atexit` roda de novo na saída depois do reinício que falhou | `main` |

### Divergências documentadas
- O `LockGame` e o `UnlockGame` usam o iostream do C++ (`ifstream`, `ofstream`), que o emulador não roda: a prova é L1 (o `PidLock` sobre o arquivo em memória), e o arquivo de verdade é um adaptador da implantação.
- A exceção std::exception (o `what()`) não é provocada no emulador (os stubs lançam char* e RESULT); o Go a trata igual.

### Emulador (fatia 3)
- **O mundo:** os módulos, a trava, o log, os sinais do laço, o `AdvanceGame`, o `ReceiveData` e o `atexit` registrados e às vezes lançando (char* ou RESULT); o QueryManager falso (a conexão que falha, a configuração que falha); a memória compartilhada de verdade; o `fork` (filho, pai, falha), o `setsid`, o `umask`, o `chdir`, o `sysconf`, o `close`, o `sigblock`, o `sigpause` (cada um traz os sinais do roteiro: os dados, as batidas e o fim do jogo) e o `execv` modelados; os argumentos "daemon", "nofork" e outros; o script do reinício existindo ou não.
- **O que o teste compara:** as chamadas em ordem (e as do QueryManager), os erros, a saída padrão, a exceção, a saída do processo, o retorno, os globais da configuração, as marcas, os contadores dos sinais e o bloco da memória compartilhada.

## 4. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MN-1 | **O relógio:** 4 mundos com 1.500 operações (6.000). Cobertura de `advance.go`: 100% menos o ramo morto do texto nulo | L2 | pass |
| Mutação (fatia 1) | 24 de 24 detectadas (4 depois de o gerador ir aos limites exatos, ao comando negativo, à meia-noite e ao jogo rodando) | L2 | pass |
| MN-2 | **O tempo e os sinais:** 4 mundos com 1.500 operações (6.000). Cobertura de `signals.go`: 100% menos o `Dispatch` (só do Go: o roteamento dos sinais que chegam) e as duas funções vazias | L2 | pass |
| Mutação (fatia 2) | 21 de 21 detectadas (1 depois do nome de sinal longo) | L2 | pass |
| MN-3 | **O ciclo de vida:** 4 mundos com 400 operações (1.600). Cobertura de `lifecycle.go`: 100% menos a trava (L1), o std::exception e o pânico que não é exceção do jogo | L2 | pass |
| MN-4 | **A trava do PID:** grava e agenda; recusa o segundo; o 0 entra sem gravar; a soltura só apaga o próprio PID | L1 | pass |
| MN-5 | **O handler():** 3.000 instalações (os sinais de 0 a 32, os tratadores, a falha, o antigo) | L2 | pass |
| Mutação (fatia 3) | 26 de 26 detectadas (1 depois de o gerador sortear partes do IP fora da faixa); o handler(): 3 de 3 (1 não compilou) | L2 | pass |
