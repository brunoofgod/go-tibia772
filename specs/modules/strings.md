# Módulo original: `strings.c` (+ funções de caractere de `mudinc.c`)

> O restante de `mudinc.c` está em [mudinc.md](mudinc.md).

- **Status da spec:** approved · **módulo `verified`** (L1 + L2, 2026-11-24)
- **Tamanho:** 23 funções · 4.861 bytes (+ 6 funções de `mudinc.c`)
- **Faixa de endereços:** `0x08051870`–`0x08052c10`
- **Destinos Go:**
  - [`internal/kernel/text`](../../internal/kernel/text): utilitários de texto e de caractere, puros e compartilhados por todos os módulos;
  - [`internal/game/domain/stringtable`](../../internal/game/domain/stringtable/dynamic.go): tabela de strings dinâmicas.
- **Prova:** [`test/differential/strings_test.go`](../../test/differential/strings_test.go): 10.000 casos por função, idênticos ao original

## 1. Responsabilidade
Duas coisas no mesmo arquivo:
1. **Tabelas de strings:** uma estática (textos permanentes em blocos de 64 KB) e uma dinâmica (textos variáveis referenciados por número, em blocos de 256 entradas e 32 KB).
2. **Utilitários de texto do jogo:** plural em inglês dos nomes de objetos, busca de palavra e de número na fala do jogador, casamento com curingas, trim, escape para SQL e capitalização.

As funções de caractere (`isSpace`, `isAlpha`… em `mudinc.c`) foram portadas junto porque todas as funções de texto dependem delas.

## 2. Decisões de destino
| Decisão | Motivo |
|---|---|
| Texto em `internal/kernel/text`, não em `game` | São puras, e `AddSlashes`/`ChangeWildcards` montam SQL, que o módulo `session` vai usar. Entre módulos, o go-cleanarch só permite `infrastructure → interfaces`; o kernel é importável por todos |
| Tabela estática → strings Go (`stdlib`) | Strings Go são imutáveis e coletadas; o bloco de 64 KB só existia para gerência de memória |
| Tabela dinâmica reproduzida **byte a byte** | Os números atribuídos dependem da ocupação exata dos blocos e da compactação; reproduzir o layout garante a mesma sequência |
| Erros como valores com o **mesmo texto** do original | O original chama `error()` (log). Em Go a função devolve `error` com a mensagem idêntica, e o chamador registra |
| Verificações de ponteiro nulo descartadas | Strings Go não são nulas; esses caminhos não existem |
| Strings Go como bytes Latin-1 | Como no original e no protocolo 7.72 |

## 3. Análise e destino por função
| Original | Endereço | Destino Go | Mapeamento |
|---|---|---|---|
| `isSpace` (mudinc.c) | `0x0804ccf0` | `text.IsSpace` | rename |
| `isAlpha` (mudinc.c) | `0x0804cd30` | `text.IsAlpha` | rename |
| `isEngAlpha` (mudinc.c) | `0x0804cd80` | `text.IsEngAlpha` | rename |
| `isDigit` (mudinc.c) | `0x0804cdb0` | `text.IsDigit` | rename |
| `toLower` (mudinc.c) | `0x0804cdd0` | `text.ToLower` | rename |
| `toUpper` (mudinc.c) | `0x0804cdf0` | `text.ToUpper` | rename |
| `AddStaticString` | `0x08051900` | strings Go | stdlib |
| `AddDynamicString` | `0x08051a20` | `stringtable.Dynamic.Add` | rename |
| `GetDynamicString` | `0x08051be0` | `Dynamic.Get` | rename |
| `DeleteDynamicString` | `0x08051c80` | `Dynamic.Delete` | rename |
| `CleanupDynamicStrings` | `0x08051d10` | `Dynamic.Cleanup` | rename |
| `IsCountable` | `0x08051e30` | `text.IsCountable` | rename |
| `Plural` | `0x08051ea0` | `text.Plural` | rename |
| `SearchForWord` | `0x08052330` | `text.SearchForWord` (devolve índice) | rename |
| `SearchForNumber` | `0x08052450` | `text.SearchForNumber` (devolve índice) | rename |
| `MatchString` | `0x08052520` | `text.MatchString` | rename |
| `AddSlashes` | `0x08052730` | `text.AddSlashes` | rename |
| `Trim(char*)`, `Trim(char*, char*)` | `0x08052790`, `0x08052840` | `text.Trim` | merge |
| `ChangeWildcards` | `0x080528f0` | `text.ChangeWildcards` | rename |
| `Capitals` | `0x08052960` | `text.Capitals` | rename |
| `InitStrings`, `ExitStrings` | `0x080529d0`, `0x080529e0` | — (vazias) | drop |
| `list<…>::append` (×2), inicializadores e `__tcf_*` | — | `append` de slice / nada | drop |

### Caracteres (`mudinc.c`)
- `isSpace`: espaço, `\f \n \r \t \v`.
- `isAlpha`: A-Z, a-z e `ä ö ü Ä Ö Ü ß` **como char com sinal** (−28, −10…).
- `toLower`: A-Z, e qualquer valor cujo **byte baixo** esteja em `0xC0–0xDE`, ganha +32. `toUpper`: a-z e byte baixo em `0xE0–0xFE`, −32.

### `Plural(nome, quantidade)`
Buffer estático de 50 bytes.
1. Quantidade 1, ou nome sem "a "/"an ": devolve o nome.
2. Tira o artigo com `memmove` de 48/47 bytes.
3. Quantidade negativa: devolve só sem artigo.
4. Separa o sufixo `" of …"`, que é preservado e recolocado.
5. Exceções: knife → knives, throwing knife → throwing knives, orc spearman → orc spearmen. `deer`, `dead deer`, `sheep`, `black sheep` e `fish` não mudam.
6. Regras pela última e penúltima letra (via `toLower`): `s`/`x`/`sh`/`ch`/`o` → +es; consoante + `y` → ies; `lf` → lves; resto → +s.
7. Quantidade 0: plural sem número. Outras: `snprintf(50, "%d %s")`, ou seja, truncado em 49 bytes.

### `SearchForWord`, `SearchForNumber`
Varrem palavras separadas por `isSpace`. Só o primeiro caractere de cada palavra é ponto de partida. `SearchForWord` compara sem diferenciar maiúsculas, e com `$` final exige fim de palavra (próximo caractere não é letra nem dígito). `SearchForNumber` devolve a n-ésima palavra feita só de dígitos.

### `MatchString`
Distância de edição com pesos, numa matriz `(len(s)+1) × (len(p)+1)` alocada com `alloca`. `*` zera todos os custos; `?` zera a troca. Aceita quando a distância é 0.

### Tabela dinâmica
- **Número:** `(bloco << 8) + entrada + 1`; 0 = sem texto.
- **`Add`:** primeiro bloco com entrada livre e espaço **estritamente** maior que `len+1`; senão, bloco novo.
- **`Delete`:** só marca (`EntryType = 2`, `Dirty`).
- **`Cleanup`:** remove o texto, desloca os seguintes, corrige os offsets e só então libera a entrada.

## 4. Quirks preservados
| Quirk | Onde |
|---|---|
| `isAlpha` só reconhece letras alemãs com sinal | `text.IsAlpha` |
| `toLower`/`toUpper` decidem pelo byte baixo: `×`↔`÷`, `ß` e `ÿ` intocados | `text.ToLower`/`ToUpper` |
| `Plural` com nome de 50+ bytes: o `memmove` fixo não alcança o terminador e 2 caracteres se repetem | `text.stripArticle` |
| `Plural` truncado em 49 bytes | `text.Plural` |
| `AddSlashes` também escapa `#` | `text.AddSlashes` |
| Apagar só libera espaço na próxima `Cleanup` | `stringtable.Dynamic` |

Comportamento **não** reproduzido, documentado:
- `AddStaticString` rejeitava textos acima de 65.535 bytes; strings Go não têm esse limite.
- `Plural` com nomes acima de ~60 bytes estoura os buffers do original (comportamento indefinido). O L2 limita os nomes a 60 bytes.
- `Trim(char*)` copia `strlen(Text+1)+1` bytes; isso só altera bytes depois do terminador, invisíveis para o texto.
- Em `Cleanup`, se faltasse o terminador, o `strlen` do original leria além do bloco. O Go para no fim do bloco. Só acontece com memória corrompida.

## 5. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| STR-1 | 6 funções de caractere em todos os valores de −300 a 300 e 2.000 ints aleatórios | L2 exaustivo | pass |
| STR-2 | `Plural` e `IsCountable` com artigos variados, exceções, cada regra, " of ", Latin-1, nomes longos (quirk) e quantidades extremas | L2 | pass |
| STR-3 | `SearchForWord` com trechos do texto, `$`, padrão vazio (mensagem de erro) e Latin-1 | L2 | pass |
| STR-4 | `SearchForNumber` com n de −1 a 4 (mensagem de erro em n ≤ 0) | L2 | pass |
| STR-5 | `MatchString` com padrões derivados (positivos) e aleatórios, `*`, `?` e Latin-1 | L2 | pass |
| STR-6 | `AddSlashes`, `Trim` (as duas), `ChangeWildcards`, `Capitals` com todo o alfabeto de teste | L2 | pass |
| STR-7 | Tabela dinâmica: 10.000 operações misturadas (inclusive textos de 32.767/32.768/40.000 bytes, números inválidos e apagar duas vezes), comparando cada número, texto e mensagem de erro, e o estado final | L2 | pass |
| Mutação | Regra `lf`, custo de `?` e `>` por `>=` no `Add`: as três detectadas | L2 | pass |

### Lição registrada
A primeira leitura do asm concluiu que `Plural` descartava o sufixo `" of …"`. O emulador mostrou `"3 vials of water"`: o salto ia para a instrução *seguinte* à que zera o buffer. Leitura de asm é hipótese; o L2 é a prova.
