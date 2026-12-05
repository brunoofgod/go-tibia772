# Módulo original: `threads.c` (as threads e os semáforos)

- **Status da spec:** completa (2026-12-05). Uma camada fina sobre o pthread: liga as threads (com ou sem pilha própria, anexadas ou não), espera, junta e dá o semáforo contador que as filas das threads de leitura, de escrita e do protocolo usam.
- **Faixa de endereços:** `0x08068540`–`0x08068a13`
- **Destino Go:** [`internal/platform/threads`](../../internal/platform/threads/threads.go). O sistema é a interface `Posix`; o de verdade é o [`GoPosix`](../../internal/platform/threads/goposix.go) (goroutines, o valor do `pthread_exit` guardado para o `Join`).
- **Prova:** [`test/differential/threads_test.go`](../../test/differential/threads_test.go) (L2) e [`threads_test.go`](../../internal/platform/threads/threads_test.go) (L1: o `GoPosix` e o semáforo de verdade, com goroutines).

## 1. Funções

| Original | Go | O que faz |
|---|---|---|
| `ThreadStarter(bloco)` | `Threads.ThreadStarter` | apaga o bloco (a rotina, o argumento e o detach), roda a rotina e termina a thread: anexada, com o resultado num int novo (o que `JoinThread` devolve); desanexada, sem nada |
| `StartThread(rotina, arg, detach)` | `Threads.StartThread` | `pthread_create` sem atributos; a falha é o erro ("Kann Thread nicht anlegen; Fehlercode %d") e o id 0; desanexada, `pthread_detach` |
| `StartThread(rotina, arg, tamanho, detach)` | `Threads.StartThreadStackSize` | o mesmo com `pthread_attr_setstacksize` |
| `StartThread(rotina, arg, pilha, tamanho, detach)` | `Threads.StartThreadStack` | o mesmo com `pthread_attr_setstack` |
| `DelayThread(s, us)` | `Threads.DelayThread` | com microssegundos, `usleep(s * 1.000.000 + us)`; só segundos, `sleep(s)`; nada, `sched_yield` |
| `JoinThread(id)` | `Threads.JoinThread` | `pthread_join`: o resultado da thread (apagado depois) ou 0 |
| `Semaphore::Semaphore(valor)` (C1, C2) | `NewSemaphore` | o valor, o mutex e a condição |
| `Semaphore::~Semaphore()` (D1, D2) | — | o Go solta sozinho |
| `Semaphore::down()` | `Semaphore.Down` | espera o valor positivo e o diminui |
| `Semaphore::up()` | `Semaphore.Up` | aumenta o valor e acorda um que espera |

### Quirks preservados
| Quirk | Onde |
|---|---|
| O segundo parâmetro de `DelayThread` são microssegundos (os chamadores passam 100 ao esperar um slot: 0,1 ms) | `DelayThread` |
| A thread desanexada termina sem valor: o `JoinThread` nela (indefinido no pthread) devolveria 0 | `ThreadStarter` |

### Divergências documentadas
- Os erros do construtor e do destrutor do semáforo ("Kann Mutex nicht einrichten" e companhia) são código morto: o original compara o retorno do `pthread_mutex_init` e do `pthread_cond_init` com -1, que eles nunca devolvem (devolvem o código do erro). O Go não os tem.
- Os atributos da pilha não vão às goroutines (o runtime do Go cuida da pilha); o `Attr` chega ao `Posix` e é o que o teste compara.

## 2. Emulador
- **O mundo:** o `pthread_create` (que às vezes falha com EAGAIN ou ENOMEM, e o id às vezes é estranho), o `pthread_detach`, o `pthread_join` (com ou sem valor), o `pthread_exit`, os atributos, o `usleep`, o `sleep` e o `sched_yield` modelados na libc do emulador e registrados (`ThreadsRecord`); o `pthread_cond_wait` é outra thread subindo o semáforo. O corpo das threads é `GetGameThreadPID`, um stub que devolve um número sorteado. O semáforo começa com valores de -2 a 3, e o `down` sem valor espera de verdade do lado Go (uma goroutine, acordada pelo `up` do teste).
- **O que o teste compara:** as chamadas em ordem, os erros, os retornos (o id, o resultado do join), a saída da thread e o valor do semáforo.

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| TH-1 | **As threads e o semáforo:** 4 mundos com 1.500 operações (6.000). Cobertura de `threads.go`: 100% menos o corpo entregue ao `Create` (o falso não roda a thread; o L1 roda) | L2 | pass |
| TH-2 | **O `GoPosix` e o semáforo de verdade:** a thread roda e o join devolve o resultado, a desanexada, o semáforo que bloqueia até o up, o `DelayThread` | L1 | pass |
| Mutação | 15 de 15 detectadas (2 depois de o teste conferir o bloqueio do `down` e o id indefinido na falha) | L2 | pass |
