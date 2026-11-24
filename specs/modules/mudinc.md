# Módulo original: `mudinc.c`

- **Status da spec:** approved · 11/12 `verified`, 1 `named` (2026-11-24)
- **Tamanho:** 12 funções · 758 bytes
- **Faixa de endereços:** `0x0804cc80`–`0x0804cfbf`
- **Destino Go:** [`internal/kernel/text`](../../internal/kernel/text); `handler` vai para o composition root
- **Prova:** [`test/differential/strings_test.go`](../../test/differential/strings_test.go) (`TestCharsAgainstOriginal`, `TestMudincStringsAgainstOriginal`)

## 1. Responsabilidade
Funções de caractere e de string sensíveis a Latin-1 e à caixa (usadas por todo o servidor), mais a instalação de tratadores de sinal.

## 2. Análise e destino por função
| Original | Endereço | Destino Go | Status |
|---|---|---|---|
| `isSpace`, `isAlpha`, `isEngAlpha`, `isDigit`, `toLower`, `toUpper` | `0x0804ccf0`–`0x0804cdf0` | `text.IsSpace`… (ver [strings.md](strings.md#caracteres-mudincc)) | verified |
| `strLower(char*)` | `0x0804ce10` | `text.LowerString` | verified |
| `strUpper(char*)` | `0x0804ce60` | `text.UpperString` | verified |
| `stricmp(char*, char*, int n)` | `0x0804ceb0` | `text.CompareFold` | verified |
| `findFirst(char*, char)` | `0x0804cf60` | `text.IndexOf` (devolve índice) | verified |
| `findLast(char*, char)` | `0x0804cf80` | `text.LastIndexOf` (devolve índice) | verified |
| `handler(int sig, void (*)(int))` | `0x0804cc80` | `os/signal` em `cmd/gameserver`, junto com `main.c` | **named** |

### `stricmp`
Compara até `n` caracteres (`n < 0`: até o terminador): `toLower` de cada lado, como **char com sinal**. Devolve 1, -1 ou 0, e para ao achar o terminador em `a`.

### `findFirst`/`findLast`
`strchr` uma vez, ou repetido a partir da última ocorrência. `findFirst(s, 0)` acha o terminador, como o `strchr`.

### `handler`
`sigaction(sig, {fn, máscara vazia, flags})`, com `flags = SA_INTERRUPT` para `SIGALRM` (14) e `SA_RESTART` para os demais. Devolve o tratador anterior, ou `SIG_ERR`. Em Go, sinais chegam por canal (`os/signal`) e não há tratador assíncrono. A decisão de quais sinais o servidor trata, e como, só faz sentido junto com o loop principal de `main.c`. Por isso fica `named`, não `verified`.

## 3. Quirks preservados
| Quirk | Onde | Teste |
|---|---|---|
| `stricmp` ordena Latin-1 antes do ASCII e o fim da string depois do Latin-1: `"abc"` > `"abcä"` | `CompareFold` | unidade + L2 |
| `strLower`/`strUpper` herdam os quirks de `toLower`/`toUpper` (× ↔ ÷, ß e ÿ intocados) | `LowerString`/`UpperString` | L2 |

Não reproduzido: `findLast(s, 0)` continua procurando depois do terminador (comportamento indefinido; no emulador lê a memória até sair dela). Em Go devolve `len(s)`, como `IndexOf`.

## 4. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MUD-1 | 6 funções de caractere em −300…300 e 2.000 ints | L2 exaustivo | pass |
| MUD-2 | `strLower`/`strUpper` com todo o alfabeto de teste (Latin-1, sinais, curingas) | L2, 10.000 cada | pass |
| MUD-3 | `stricmp` com variações de caixa, prefixos, extensões com `ä` e limites −1…7 | L2, 10.000 | pass |
| MUD-4 | `findFirst`/`findLast` com caracteres presentes e ausentes, e `findFirst(s, 0)` | L2, 10.000 | pass |
| Mutação | 4 mutações: 2 detectadas (char sem sinal no `stricmp`, `findLast` que pula o índice 0) e 2 **equivalentes** | L2 | ver nota |

**Nota sobre os mutantes equivalentes:**
- Trocar `int32(i) != n` por `i < n || n < 0` (com saída em `n == 0`) não muda nada, porque `i` nunca alcança um `n` negativo.
- Trocar `ToUpper(sc(c))` por `ToUpper(int32(c))` em `UpperString` também não muda nada: `ToUpper`/`ToLower` decidem pelo byte baixo e o resultado volta a ser truncado em `byte`. Confirmado nos 256 valores.

Não são falhas do teste.
