# Módulo original: `shm.c` (a memória compartilhada)

- **Status da spec:** completa (2026-12-05). O servidor guarda numa memória compartilhada SysV o que o programa de controle (o monitor) lê e escreve de fora: o estado do jogo (começando, rodando, fechando, no fim), os contadores (objetos, jogadores, novatos, a rodada, os erros), o comando do monitor e as últimas 200 linhas do print. Também instala as saídas do `print` e do `error` do servidor.
- **Faixa de endereços:** `0x08056610`–`0x080570fd`
- **Destino Go:** [`internal/platform/shm`](../../internal/platform/shm/shm.go). O bloco é um `[]byte` com o layout do original, para o monitor de fora ler igual; o sistema é a interface `SysV`, e a [`LocalSysV`](../../internal/platform/shm/local.go) é a memória dentro do processo (a ligação à memória SysV do sistema é um adaptador da implantação).
- **Prova:** [`test/differential/shm_test.go`](../../test/differential/shm_test.go) (L2) e [`local_test.go`](../../internal/platform/shm/local_test.go) (L1: o servidor e o monitor sobre a `LocalSysV`).

## 1. O bloco (0x6524 bytes)
| Deslocamento | Conteúdo |
|---|---|
| 0x0 | o comando do monitor (int) |
| 0x4 | o texto do comando (`char[256]`) |
| 0x104 | a rodada |
| 0x108 | o contador de objetos |
| 0x10c | o contador de erros |
| 0x110, 0x114 | os jogadores e os novatos online |
| 0x118 | a próxima linha do printlog |
| 0x11c | o printlog: 200 linhas de 128 bytes |
| 0x651c | o estado do jogo (0 começando, 1 rodando, 2 fechando, 3 no fim) |
| 0x6520 | o pid da thread do jogo |

## 2. Estado global
| Variável original | Destino Go |
|---|---|
| `SHM` (o ponteiro do bloco) | `SHM.Mem` |
| `IsGameServer`, `VerboseOutput` | `SHM.IsGameServer`, `Verbose` |
| `SHMKey`, `DebugLevel` (da configuração) | `SHM.Key`, `DebugLevel` |
| `LogfileMutex` (o semáforo do printlog, valor 1) | `SHM.Mutex` |

## 3. Funções
| Original | Go | O que faz |
|---|---|---|
| `StartGame`, `CloseGame`, `EndGame` | `SHM.*` | começando → rodando; rodando → fechando; → no fim (sem a memória, o erro) |
| `LoginAllowed`, `GameRunning`, `GameStarting`, `GameEnding` | `SHM.*` | rodando; não no fim; começando; fechando ou no fim (sem a memória, o erro e falso) |
| `GetGameThreadPID` | `SHM.GetGameThreadPID` | o pid (0 sem a memória) |
| `ErrorHandler(texto)` | `SHM.ErrorHandler` | a saída padrão (verbose) e o log "error" até 32.768 erros; o último avisa "Zu viele Fehler" |
| `PrintHandler(nível, texto)` | `SHM.PrintHandler` | até o nível de debug: a saída padrão (verbose) e a linha do printlog (até 126 bytes, com '\n' no fim), dando a volta em 200 |
| `GetPrintlogPosition`, `GetPrintlogLine(i)` | `SHM.*` | a próxima linha; a linha i (nil acima de 199) |
| `Increment/Decrement/GetObjectCounter`, `…PlayersOnline`, `…NewbiesOnline`, `SetRoundNr`, `GetRoundNr` | `SHM.*` | os contadores (nada sem a memória) |
| `SetCommand(cmd, texto)`, `GetCommand`, `GetCommandBuffer` | `SHM.*` | o comando e o texto (até 255 bytes; nulo: vazio); o texto só com comando |
| `DeleteSHM` | `SHM.DeleteSHM` | `shmget` + `shmctl(IPC_RMID)`: sem o segmento, verdadeiro; a falha, falso (os avisos com `puts`, verbose) |
| `CreateSHM` | `SHM.CreateSHM` | `shmget(chave, 0x6524, IPC_CREAT\|IPC_EXCL\|0777)`; já existindo, apaga e tenta uma vez mais; as exceções "Cannot delete SharedMemory" e "Cannot create SharedMemory" |
| `AttachSHM`, `DetachSHM` | `SHM.*` | `shmget` + `shmat` (as exceções "Cannot get SharedMemory" e "Cannot attach SharedMemory"); `shmdt` |
| `InitSHM(verbose)` | `SHM.InitSHM` | servidor: cria, liga, instala o `ErrorHandler` e o `PrintHandler`, zera o bloco, a primeira linha "SHM initialized. System printing is working!", a próxima linha 1 e o pid |
| `ExitSHM` | `SHM.ExitSHM` | tira as saídas, solta e apaga |
| `InitSHMExtern(verbose)`, `ExitSHMExtern` | `SHM.*` | o monitor: liga e solta |
| `__static_initialization_and_destruction_0`, `__tcf_0`, o construtor global | — | o semáforo do printlog |

### Quirks preservados
| Quirk | Onde |
|---|---|
| O contador de erros continua contando depois do limite (só o log para) | `ErrorHandler` |
| A linha do printlog guarda até 126 bytes: o `strncpy` de 127 e o NUL no 127º | `PrintHandler` |
| `GameRunning` e `GameEnding` comparam sem sinal: um estado negativo não é "rodando" e nem "no fim" | `GameRunning`, `GameEnding` |
| `ExitSHM` apaga o segmento mesmo sem tê-lo ligado | `ExitSHM` |
| A falha do `shmat` zera o ponteiro antes da exceção | `AttachSHM` |

### Divergências documentadas
- O `ErrorHandler` passa o texto ao `Log` como formato: um '%' no texto do erro seria interpretado (comportamento indefinido no original). O Go grava o texto como está; o teste usa textos sem '%'.

## 4. Emulador
- **O mundo:** o estado às vezes negativo (as comparações sem sinal), as linhas do printlog nas bordas (-1, 199, 200); o `shmget` (o id, a falha com EEXIST ou ENOENT), o `shmat` (o segmento é um só por emulador, ou a falha), o `shmdt` e o `shmctl` (às vezes falham) modelados na libc e registrados; a chave sorteada; o verbose e o nível de debug mudando; o monitor mexendo no estado e no printlog perto da volta; o contador de erros perto do limite; os textos vazios, sem '\n', de 125 a 200 bytes e Latin-1; os comandos com texto longo ou nulo.
- **O que o teste compara:** a exceção, as chamadas ao sistema e ao semáforo (em ordem), o Log, a saída padrão, os erros, os retornos, o ponteiro do bloco, as marcas, as saídas instaladas (`PrintFunction` e `ErrorFunction`) e o bloco inteiro byte a byte.

## 5. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| SM-1 | **A memória compartilhada:** 4 mundos com 1.500 operações (6.000). Cobertura de `shm.go`: 100% menos o corte no NUL de `cstr` (os textos de C não têm NUL no meio) | L2 | pass |
| SM-2 | **O servidor e o monitor na `LocalSysV`:** o servidor cria e zera, o monitor lê o estado, os contadores, o printlog e manda o comando; o fim apaga; o segmento que sobra é apagado e criado de novo | L1 | pass |
| Mutação | 20 de 20 detectadas (1 não compilou; 3 depois de o gerador sortear estados negativos e as linhas 199 e 200) | L2 | pass |
