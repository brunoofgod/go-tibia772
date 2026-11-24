# Módulo original: `script.c` (escrita de scripts, arquivos binários e `SaveFile`)

- **Status da spec:** approved · `script.c` **60/60 `verified`** (2026-11-24). O léxico de leitura (21 funções) está em [`config.md`](config.md); aqui ficam as outras 39.
- **Destinos Go:**
  - [`internal/kernel/script`](../../internal/kernel/script): `Writer` (`TWriteScriptFile`);
  - [`internal/kernel/stream`](../../internal/kernel/stream): `FileReader` (`TReadBinaryFile`), `FileWriter` (`TWriteBinaryFile`) e `SaveFile`;
  - [`internal/platform/fsutil`](../../internal/platform/fsutil): `ScriptEnv` e `BinaryFS`, que ligam os dois ao sistema de arquivos real.
- **Prova:** [`test/differential/files_test.go`](../../test/differential/files_test.go)

## 1. Responsabilidade
- **`TWriteScriptFile`** grava no formato de texto que o léxico lê: usado para salvar casas, outfits e o mapa (`SaveObjects`).
- **`TReadBinaryFile`/`TWriteBinaryFile`** são `TReadStream`/`TWriteStream` sobre um `FILE*`: mapas (`.sec`), objetos e jogadores.
- **`SaveFile(nome)`** copia o arquivo para `nome#` quando uma leitura ou escrita binária falha, para guardar o arquivo com problema.

## 2. Escrita de scripts (`Writer`)
| Método | Saída | Erro (lançado) |
|---|---|---|
| `WriteText(s)` | `s` como está | `Cannot write text` |
| `WriteString(s)` | `"…"` com `\"`, `\\`, `\n` | `Cannot write string` |
| `WriteNumber(n)` | decimal | `Cannot write number` |
| `WriteBytesequence(b)` | `1-200-3` | `Cannot write bytesequence` (vazio: `Ungültige Sequenzlänge`) |
| `WriteCoordinate(x,y,z)` | `[x,y,z]` | `Invalid coordinates` (negativo) |
| `WriteLn()` | `\n` | `Cannot write linefeed` |

Sem arquivo aberto, cada método registra `TWriteScriptFile::<método>: Kein Skript zum Schreiben geöffnet.` e lança o erro da tabela. Os `putc` não são verificados: só o fechamento registra erro. As exceções seguem a [ADR-007](../decisions/ADR-007-excecoes-do-lexico.md) (`panic(*script.Error)`).

`Fail(msg)` fecha o arquivo e lança `error in script-file "<caminho>", line <n>: <msg>` (até 99 bytes). Diferente do léxico, o caminho vai completo.

### Quirks preservados
| Quirk | Onde |
|---|---|
| A linha do erro é sempre **0**: nada incrementa `Line` | `Fail`, `WriteLn` |
| `Open` com outro arquivo aberto registra `Altes Skript ist noch offen` e fecha o anterior | `Open` |
| Falha ao criar não muda nome nem linha | `Open` |

## 3. Arquivos binários (`FileReader`, `FileWriter`)
Layout: `{vtable, File, Filename[4096], FileSize}` (o escritor não tem `FileSize`). Pela vtable, só `readByte`/`readBytes`/`eof`/`skip` e `writeByte`/`writeBytes` são sobrescritos. `readWord`, `readQuad`, `readString` e os equivalentes de escrita são as implementações-base de `TReadStream`/`TWriteStream`, já portadas (`BaseReadWord`…).

Os erros são `char*` montados em `ErrorString`: `error in binary-file "<nome>": <msg>.`. Em Go viram `error`, como os outros streams.

| Situação | Mensagem |
|---|---|
| `Open` com arquivo aberto (fecha o atual, não abre o novo) | `File still open` |
| `Open` que não acha o arquivo | `Cannot open file <nome>` (sem log) |
| `FileWriter.Open` que não cria | `Cannot create file <nome>.` e log `Kann Datei … nicht anlegen` + `Fehler <errno>: <strerror>.` |
| `Seek`/`Skip`/`EOF` sem arquivo | `File not open for seek` / `…for skip` / `…for eof check` |
| `Seek` negativo (fecha o arquivo) | `Negative offset for seek` |
| Leitura ou escrita incompleta | `Error while reading byte(s)` / `Error while writing byte(s)` |

Numa leitura ou escrita incompleta, o original registra duas linhas: o cabeçalho e `# Datei: <nome>, Position: <ftell>, Rückgabewert: <n>, Fehlercode: <errno> (<strerror>)`. Depois fecha o arquivo, chama `SaveFile(nome)` e só então falha.

### Quirks preservados
| Quirk | Onde |
|---|---|
| `readBytes` registra a falha de fechamento com o texto de `readByte` | `readFailure` |
| A linha de `readBytes` diz `Position %d`, sem os dois-pontos de `readByte` | `ReadBytes` |
| `getSize` calcula uma vez e guarda até o próximo `Open` | `Size` |
| `Seek` além do fim é aceito; a leitura seguinte falha | `Seek` |
| No fim do arquivo o `fread` não muda o `errno`: a mensagem cita o valor anterior | `errnoOf` (Go: 0, `Success`) |

### Não reproduzido
- **`FILE*` nulo** em `close`, `getSize`, `getPosition`, `readByte`, `readBytes`, `writeByte` e `writeBytes`. O original chama a libc com ponteiro nulo (indefinido). Em Go, `Close` é inócuo e leituras e escritas devolvem `binary file not open`.
- **`EOF()` sem arquivo**: a interface `stream.Reader` não tem erro em `EOF`, então ele entra em pânico com o erro do original. `AtEOF()` devolve o mesmo erro sem pânico.
- **`ErrorString[100]`**: o `sprintf` não limita, e nomes longos estouram o buffer. Em Go a mensagem não é cortada.
- **`errno` antigo no fim de arquivo**: ver a tabela acima.

## 4. `SaveFile(nome)`
Copia `nome` para `nome#` inteiro (`fseek`/`ftell`/`fread`/`fwrite`). Só registra falhas, nunca lança:

| Falha | Log |
|---|---|
| origem não abre | `SaveFile: Quelldatei <nome> existiert nicht.` |
| cópia não é criada | `SaveFile: Kann Zieldatei <nome#> nicht anlegen.` |
| leitura incompleta | `SaveFile: Fehler beim Lesen der Quelldatei <nome>.` |
| escrita incompleta | `SaveFile: Fehler beim Schreiben der Zieldatei <nome>.` (**QUIRK**: o nome da origem) |
| `fclose` | `SaveFile: Fehler <errno> beim Schließen der Quell-/Zieldatei.` |

**Não reproduzido:** quando a cópia não pode ser criada, o original deixa a origem aberta (vazamento de `FILE*`); o Go a fecha. O L2 confere o vazamento no original. O nome `NULL` (`Filename ist NULL`) não existe em Go.

## 5. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| SCR-1 | Escritor: 500 cenários, **25.500 operações** (todas as escritas, `open`/`close`/`error` com e sem arquivo, coordenadas negativas, sequências vazias, mensagens acima de 99 bytes). Falhas de `fopen`, `fclose` e espaço em disco. Compara exceção, logs, arquivos e `FILE*` abertos depois de cada operação | L2 | pass |
| SCR-2 | Binários: 700 cenários, **29.400 operações** (11.882 com erro), leitor e escritor ao mesmo tempo, inclusive no mesmo arquivo. `readWord`/`readQuad`/`writeWord`/`writeQuad` passam pela vtable do original. Falhas de `fopen`, `fclose`, `fread` (EIO) e disco cheio, inclusive na cópia `#`. Compara retorno, buffer lido, exceção, logs, arquivos e `FILE*` abertos | L2 | pass |
| SCR-3 | `SaveFile` direto: 400 casos, com cada falha e só a criação falhando (`fopen_fail_write`), conferindo o vazamento da origem no original | L2 | pass |
| Mutação | Escape de `\\` e de `\n`, linha do erro, coordenada negativa, separador `-`, texto trocado em `readBytes`, sufixo `#`, `>=` do `eof`, cache de tamanho no `open`, nome no log de `SaveFile`, limite do `seek`, `strerror(0)`: **13 de 13 detectadas** | L2 | pass |

### Mudanças no emulador
- **FakeOS:** passou a ter `putc`, `fwrite`, `fread`, `fseek` e `ftell` sobre a mesma posição por `FILE*`, e falhas injetáveis:
  - `write_limit` (disco cheio por arquivo, `ENOSPC`);
  - `fread_errno`;
  - `fopen_fail_write`;
  - `errno` (o valor antes de cada chamada).
- **Handles:** os `FILE*` fechados são reaproveitados. Sem isso, a área de objetos externos (1 MB) acabava em ~6.000 `fopen`.
- **Inspeção:** `os_get` devolve os `FILE*` abertos, o que permite comparar vazamentos.
