# Módulo original: `time.c`

- **Status da spec:** draft (piloto)
- **Tamanho:** 6 funções · 831 bytes
- **Faixa de endereços:** `0x08053c00`–`0x08053f6e`
- **Destinos Go principais:** `internal/game/domain/gameclock`
- **Responsável:**

## 1. Responsabilidade
Relógio do jogo. Converte tempo real em tempo do mundo de Tibia (hora e minuto do jogo, data e ciclo) e em luz ambiente. Também traduz horários em **número de rodada** do servidor, usado para agendar eventos como o reboot diário e o "próximo minuto".

## 2. Estado global
| Variável original | Tipo | Linha | Descrição | Destino Go |
|---|---|---:|---|---|
| `RoundNr` | `unsigned long` | 12 | contador de rodadas (ticks) | `gameclock.Clock.round uint32`, avançado só pelo `game/application/gameloop` |
| `ServerMilliseconds` | `unsigned long` | 13 | ms de servidor decorridos | `gameclock.Clock.serverMillis uint32` |

Hipótese inicial: os dois avançam a cada `Beat` (50 ms). **Contrariada pelo emulador** (ver seção 9): `RoundNr` parece contar **segundos**.

## 3. Tipos
`time_t` e `struct tm` (libc) viram uma `port.Clock` injetada (`Now() time.Time`), em horário local. O fuso usado pelo original precisa ser verificado.

## 4. Análise e destino por função
Nomes **propostos antes da análise** (já em `tracking.csv`). Confirmar ao ler o asm.

| Original | Assinatura (DWARF) | Endereço | Bytes | Linha | Destino proposto | Prova | Status |
|---|---|---|---:|---:|---|---|---|
| `GetAmbiente` | `void (int& Brightness, int& Color)` | `0x08053c00` | 260 | 19 | `gameclock.AmbientLight(t) (brightness, color uint8)` | L2 | todo |
| `GetDate` | `void (int& Year, int& Cycle, int& Day)` | `0x08053d10` | 117 | 43 | `Clock.Date() Date` | L2 | todo |
| `GetTime` | `void (int& Hour, int& Minute)` | `0x08053d90` | 144 | 56 | `Clock.GameTime() GameTime` | L2 | todo |
| `GetRealTime` | `void (int& Hour, int& Minute)` | `0x08053e20` | 52 | 67 | `Clock.RealTime() (hour, minute int32)` | L2 | todo |
| `GetRoundAtTime` | `unsigned long (int Hour, int Minute)` | `0x08053e60` | 100 | 78 | `Clock.RoundAt(hour, minute int32) uint32` | L2 | todo |
| `GetRoundForNextMinute` | `unsigned long ()` | `0x08053ed0` | 158 | 90 | `Clock.NextMinuteRound() uint32` | L2 | todo |

> Os parâmetros por referência são **saídas** em C++. Em Go viram valores de retorno.
> O extrator mostra um `const` em posição incomum nesses parâmetros; confirmar no Ghidra.

Exemplo do formato esperado no Go:

```go
package gameclock

// AmbientLight devolve brilho e cor da luz do mundo para a hora atual do jogo.
// Amanhecer e anoitecer interpolam o brilho; a noite tem um mínimo fixo.
//
// origin: GetAmbiente @0x08053c00 (time.c:19)
func AmbientLight(t GameTime) (brightness, color uint8) { ... }
```

(O comportamento descrito no comentário é ilustrativo até a análise.)

## 5. Dependências
- **Chama:** `time()`, `localtime()`, que viram `port.Clock`.
- **É chamado por:** a confirmar pelo grafo. Candidatos: `main.c` (agenda e reboot), `sending.c` (pacote de luz), `info.c`.

## 6. Contratos e invariantes
- Determinismo nos testes: o `Clock` é injetado e nada chama `time.Now()` no domínio.
- `RoundAt(H, M)`: verificar o tratamento da virada do dia (`Delta < 0` → +24 h?).

## 7. Plano e tarefas
Ordem: `GetRealTime` → `GetTime` → `GetDate` → `GetAmbiente` → `GetRoundAtTime` → `GetRoundForNextMinute`.
- [ ] T1: analisar as 6 funções no Ghidra e preencher a seção 4 com subseções detalhadas
- [ ] T2: confirmar ou ajustar os nomes (`named`)
- [ ] T3: portar para `internal/game/domain/gameclock`
- [ ] T4: harness L2 com `tools/emu`, chamando as originais com `time()`/`localtime()` stubados
- [ ] T5: rodar L2 e marcar `verified`

## 8. Cenários de verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| TIME-1 | 24 h reais em passos de 1 min: `GameTime` e `AmbientLight` iguais ao original | L2 | todo |
| TIME-2 | `RoundAt` antes e depois da meia-noite | L2 | todo |
| TIME-3 | `Date` em viradas de ano | L2 | todo |

## 9. Notas de engenharia reversa
Primeiras observações feitas com `tools/emu` (2026-11-24). São **observações de caixa-preta**, a confirmar na leitura do asm:

| Chamada (tempo injetado: 2006-05-18 15:25:00 UTC, fuso 0) | Resultado |
|---|---|
| `GetRealTime(&h, &m)` | 15:25: hora e minuto reais do `localtime()` |
| `GetTime(&h, &m)` | 10:00: hora do jogo diferente da real; regra de conversão a descobrir |
| `GetDate(&y, &c, &d)` | 1898, 4, 15: calendário próprio do jogo |
| `GetAmbiente(&b, &c)` | 255, 215: brilho máximo às 10:00 do jogo |
| `GetRoundAtTime(16, 0)` com `RoundNr = 1000` | 3100 = 1000 + 2100, e 2100 s são os 35 min até 16:00. **Indica que `RoundNr` conta segundos** |
| `GetRoundForNextMinute()` com `RoundNr = 1000` | 1090: +90, não +60 (o minuto real seguinte). Provavelmente se refere ao **minuto do jogo**; investigar |

Todas chamam só `time()` e `localtime()`.
