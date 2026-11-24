# Módulo original: `time.c`

- **Status da spec:** approved · **módulo `verified`** (L1 + L2, 2026-11-24)
- **Tamanho:** 6 funções · 831 bytes
- **Faixa de endereços:** `0x08053c00`–`0x08053f6e`
- **Destino Go:** [`internal/game/domain/gameclock`](../../internal/game/domain/gameclock/clock.go)
- **Prova:** [`test/differential/gameclock_test.go`](../../test/differential/gameclock_test.go): 10.000 casos por função, idênticos ao original

## 1. Responsabilidade
Relógio do jogo. Converte o relógio real do servidor em hora do jogo, calendário do jogo e luz ambiente, e traduz horários reais em **número de rodada** (`RoundNr`) para agendar eventos, como o reboot diário.

**Um dia do jogo dura uma hora real.** Cada hora do jogo dura 150 s reais e cada minuto do jogo, 2,5 s. O dia do jogo recomeça a cada hora real cheia.

## 2. Estado global
| Variável original | Tipo | Linha | Descrição | Destino Go |
|---|---|---:|---|---|
| `RoundNr` | `unsigned long` @`0x08126908` | 12 | **segundos** de servidor. Confirmado pelo asm: `GetRoundAtTime` soma a ele uma diferença em segundos | `gameclock.Clock.round` (`Round`/`SetRound`), avançado só pelo game loop |
| `ServerMilliseconds` | `unsigned long` | 13 | declarado aqui, mas **não usado** pelas funções de `time.c` | a mapear junto com `main.c` |

## 3. Tipos
`time_t` (32 bits com sinal) e `struct tm` da libc viram `kernel.Clock` (fonte de tempo injetada) mais um `*time.Location` (o fuso que o `localtime()` do original usaria).

## 4. Análise e destino por função
Os parâmetros por referência (`int&`) são saídas e viram valores de retorno. O `const` que o extrator mostrava não existe: o asm escreve neles.

| Original | Endereço | Bytes | Linha | Destino Go | Status |
|---|---|---:|---:|---|---|
| `GetAmbiente(int& Brightness, int& Color)` | `0x08053c00` | 260 | 19 | `Clock.AmbientLight() (brightness, color int32)`, com a lógica pura em `AmbientLightAt` | verified |
| `GetDate(int& Year, int& Cycle, int& Day)` | `0x08053d10` | 117 | 43 | `Clock.Date() (year, cycle, day int32)` | verified |
| `GetTime(int& Hour, int& Minute)` | `0x08053d90` | 144 | 56 | `Clock.GameTime() (hour, minute int32)` | verified |
| `GetRealTime(int& Hour, int& Minute)` | `0x08053e20` | 52 | 67 | `Clock.RealTime() (hour, minute int32)` | verified |
| `GetRoundAtTime(int Hour, int Minute)` | `0x08053e60` | 100 | 78 | `Clock.RoundAt(hour, minute int32) uint32` | verified |
| `GetRoundForNextMinute()` | `0x08053ed0` | 158 | 90 | `Clock.NextMinuteRound() uint32` | verified |

### `GetTime`: hora do jogo
`s = tm_min*60 + tm_sec` (segundos dentro da hora real). Hora do jogo `= s / 150`; minuto do jogo `= (s % 150) * 2 / 5`. Divisões com sinal; `s` nunca é negativo.

### `GetAmbiente`: luz ambiente
Recalcula a hora do jogo como `GetTime` e usa `M = hora*60 + minuto` (0–1439):

| Minuto do dia do jogo | Hora do jogo | Brilho | Cor |
|---|---|---:|---:|
| ≤ 59 | 00:00–00:59 | 51 | 215 |
| 60–119 | 01:00–01:59 | 102 | 215 |
| 120–179 | 02:00–02:59 | 153 | 173 |
| 180–239 | 03:00–03:59 | 204 | 173 |
| 240–1200 | 04:00–20:00 | 255 | 215 |
| 1201–1260 | 20:01–21:00 | 204 | 208 |
| 1261–1320 | 21:01–22:00 | 153 | 208 |
| 1321–1380 | 22:01–23:00 | 102 | 215 |
| > 1380 | 23:01–23:59 | 51 | 215 |

Os degraus do amanhecer usam `≤` e os do entardecer `>`, por isso a assimetria de um minuto (o amanhecer muda em :00, o entardecer em :01).

### `GetDate`: calendário do jogo
- `Year = (t/86400 + 4) / 7`: **semanas** desde a época Unix, calculadas sobre o `time_t` cru, ou seja, **em UTC**.
- `Cycle = tm_wday`: dia da semana no fuso local.
- `Day = tm_hour`: **a hora** local, e não o dia do mês.

### `GetRealTime`
`Hour = tm_hour`, `Minute = tm_min`, no fuso local.

### `GetRoundAtTime`: rodada de um horário
`delta = (Hour - tm_hour)*3600 + (Minute - tm_min)*60 - tm_sec`, em `int32` com overflow. Se `delta < 0`, soma 86.400 (amanhã). Retorna `RoundNr + delta` em `uint32`.

### `GetRoundForNextMinute`: rodada do próximo minuto
1. `localtime(time())` lê `hora` e `minuto`.
2. Calcula o `delta` até `hora:minuto+1` (o `GetRoundAtTime` embutido) com uma **segunda** chamada a `time()`/`localtime()`.
3. `r = RoundNr + delta + 30`.
4. Normaliza com laços **sem sinal**: `while r < RoundNr+30: r += 60` e depois `while r > RoundNr+90: r -= 60`.

No segundo `:00` o resultado é `RoundNr+90`; no `:59` é `RoundNr+31`.

## 5. Dependências
- **Chama:** só `time()` e `localtime()`.
- **É chamado por:** a confirmar pelo grafo de chamadas. Candidatos: `main.c` (agenda e reboot), `sending.c` (pacote de luz), `info.c`.

## 6. Quirks preservados
| Quirk | Onde | Teste |
|---|---|---|
| `Day` devolve a hora, não o dia | `Clock.Date` | unidade + L2 |
| `Year` usa UTC; `Cycle` e `Day` usam o fuso local | `Clock.Date` | `TestDateQuirks` + L2 com 6 fusos |
| Duas leituras de `time()` em `GetRoundForNextMinute` | `Clock.NextMinuteRound` | L2 (relógio fixo) |
| **Laço infinito** com `RoundNr` ∈ [`0xFFFFFFA6`, `0xFFFFFFE1`]: a janela `[RoundNr+30, RoundNr+90]` cruza o overflow e os passos de 60 nunca caem nela. Mapeado por simulação; inalcançável (≈136 anos de uptime) | `Clock.NextMinuteRound` | faixa excluída do L2; vizinhança testada |
| `time_t` de 32 bits: volta em 2038-01-19 | `Clock.wallTime` | `TestY2038Wrap` |
| Overflow `int32` com argumentos absurdos em `GetRoundAtTime` | `Clock.RoundAt` | L2 (20% dos casos fora da faixa) |

## 7. Tarefas
- [x] T1: analisar as 6 funções (objdump + emulador)
- [x] T2: confirmar os nomes
- [x] T3: portar para `internal/game/domain/gameclock`
- [x] T4: harness L2 com `tools/emu`
- [x] T5: rodar L2 (60.000 casos) e marcar `verified`
- [x] Teste de mutação: um erro de um minuto no degrau das 20:00 é detectado pelo L2

## 8. Cenários de verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| TIME-1 | Instantes aleatórios de 2001 a 2037, 6 fusos (incluindo +5:30 e −9:30) | L2 | pass |
| TIME-2 | Viradas de hora real (recomeço do dia do jogo) | L2 | pass |
| TIME-3 | Meia-noite local e virada da semana | L2 | pass |
| TIME-4 | Minutos 0–4 de cada hora (degraus de luz) | L2 | pass |
| TIME-5 | `RoundNr` típico, pequeno, aleatório e perto do overflow | L2 | pass |
| TIME-6 | Argumentos de `GetRoundAtTime` fora da faixa (overflow `int32`) | L2 | pass |

## 9. Notas
- Execução local, com o binário:
  ```powershell
  $env:TIBIA_GAME_BIN = "D:\Projetos\Decompilation\tibia-game.tarball\bin\game"; go test ./test/differential/ -count=1 -v
  ```
- Sem o binário (CI), o L2 é pulado e só rodam os testes de unidade de `gameclock`, que usam valores conferidos no original.
- Instantes antes de 1970 não entram no L2: o `localtime` do Python no Windows não aceita timestamps negativos. A volta de 2038 é coberta só por teste de unidade.
