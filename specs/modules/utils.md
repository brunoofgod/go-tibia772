# Módulo original: `utils.c`

- **Status da spec:** approved · **módulo `verified`** (L1 + L2, 2026-11-24)
- **Tamanho:** 52 funções · 6.359 bytes
- **Faixa de endereços:** `0x0804cfc0`–`0x0804ea16`
- **Destinos Go:**
  - [`internal/kernel/stream`](../../internal/kernel/stream): streams e buffers binários (protocolo e arquivos);
  - [`internal/kernel`](../../internal/kernel): coordenadas empacotadas e `RandomBetween`;
  - [`internal/kernel/text`](../../internal/kernel/text/hex.go): `HexValue`;
  - [`internal/platform/logging`](../../internal/platform/logging/logging.go): `print`/`error` e handlers;
  - [`internal/platform/fsutil`](../../internal/platform/fsutil/fsutil.go): `FileExists`, `TreatAllFiles`;
  - [`internal/platform/mail`](../../internal/platform/mail/mail.go): `SendMail`;
  - [`internal/platform/glibcrand`](../../internal/platform/glibcrand/glibcrand.go): o `rand()` da glibc que `random()` usa.
- **Prova:** [`test/differential/utils_test.go`](../../test/differential/utils_test.go)

## 1. Responsabilidade
Utilitários de base, em quatro grupos:
1. **Log:** `print(nível, fmt, …)` e `error(fmt, …)` despacham para uma função instalada (ou stdout); `LogfileHandler` grava num arquivo.
2. **Streams binários:** `TReadStream`/`TWriteStream` e as implementações `TReadBuffer`, `TWriteBuffer` e `TDynamicWriteBuffer`. São a base do protocolo do cliente e dos arquivos.
3. **Sistema:** `FileExists`, `TreatAllFiles` (percorrer diretório por extensão), `SendMail` (sendmail) e `RemoveZombie`.
4. **Matemática:** `random(min, max)`, `val` (dígito hex) e coordenadas empacotadas.

## 2. Decisões de destino
| Decisão | Motivo |
|---|---|
| Streams no kernel | protocolo (`network`, `session`) e formatos (`game`) usam o mesmo código; entre módulos só se importa o kernel |
| Exceção C++ `throw "buffer empty"` → `error` com o mesmo texto | Go não tem exceções. A verificação ocorre antes de consumir, então uma operação que falha não move a posição (igual ao original) |
| Métodos virtuais → interfaces `Reader`/`Writer` + funções `Base*` | as versões da classe-base (byte a byte) continuam disponíveis para leitores que só implementem `ReadByte` |
| `print`/`error` recebem texto pronto | callers Go formatam com `fmt`; o Logger mantém a truncagem em 1.023 bytes e o despacho |
| Log, arquivos e e-mail em `platform` | são técnicos; só `infrastructure`, `cmd/`, `tools/` e `test/` podem importar (regra do archlint, `test/` incluído agora) |
| `RemoveZombie` → `go cmd.Wait()` | Go recolhe o processo filho sozinho |

## 3. Análise e destino por função
| Original | Destino Go |
|---|---|
| `SetPrintFunction`, `SetErrorFunction` | `Logger.PrintFunc`, `Logger.ErrorFunc` |
| `SilentHandler` (×2) | `logging.Silent`, `logging.SilentError` |
| `LogfileHandler` (×2) + `StandardLogfile` | `FileHandler.Print`/`Error` + `FileHandler.Path` |
| `print`, `error` | `Logger.Print`, `Logger.Error` |
| `TReadStream::readFlag/readString` | `stream.ReadFlag`, `stream.ReadString` |
| `TReadStream::readWord/readQuad/readBytes` | `stream.BaseReadWord/BaseReadQuad/BaseReadBytes` |
| `TWriteStream::writeFlag/writeString` | `stream.WriteFlag`, `stream.WriteString` |
| `TWriteStream::writeWord/writeQuad/writeBytes` | `stream.BaseWriteWord/BaseWriteQuad/BaseWriteBytes` |
| `TReadBuffer::*` (8) | `stream.ReadBuffer` (`NewReadBuffer`, `ReadByte`…`Skip`) |
| `TWriteBuffer::*` (6) | `stream.WriteBuffer` |
| `TDynamicWriteBuffer::*` (11, incluindo 3 destrutores) | `stream.DynamicWriteBuffer` (destrutores: GC) |
| `val` | `text.HexValue` |
| `random` | `kernel.RandomBetween` |
| `FileExists`, `TreatAllFiles` | `fsutil.FileExists` (+ `StatResult`), `fsutil.TreatAllFiles` (+ `MatchingFiles`) |
| `SendMail`, `RemoveZombie` | `mail.Send` (+ `Message`, `Args`) |
| `Pack/UnpackAbsoluteCoordinate`, `Pack/UnpackRelativeCoordinate` | `kernel.*` |

### Formato binário
- Inteiros **little-endian**.
- String: `uint16` com o tamanho, ou `0xFFFF` seguido de `uint32` para 65.535 bytes ou mais.
- `readString(buf, max)` guarda até `max-1` bytes e **pula** o resto (`skip`); `max < 0` não limita.
- Buffers: `{vtable, Data, Size, Position}`. Cada operação checa `Position > Size - n` antes de agir.

### Coordenadas
`x:14 | y:14 | z:4` em 32 bits. Absolutas com deslocamento `0x6000` (o mapa vai de 24.576 a 40.959 em x e y); relativas com `0x2000` em x/y e 8 em z.

### `random(min, max)`
`rand() % (max-min+1) + min`, em aritmética `int32`. Com faixa vazia devolve `min` **sem consumir** `rand()`, o que preserva a sequência do gerador.

### E-mail
```
From: Tibia <auto-responder@tibia.com>
To: <to>
Subject: <subject>
Reply-To: Tibia <cip@tibia.com>
X-Mailer: Tibia
Content-Type: text/plain; charset="iso-8859-1"

<body>
```
O texto vai no stdin de `/usr/sbin/sendmail -f auto-responder@tibia.com <to>`, sem esperar o processo.

## 4. Quirks e divergências
| Item | Tratamento |
|---|---|
| `skip(n)` com n negativo recua sem verificação | preservado; recuar antes do início é indefinido no original e entra em pânico em Go |
| `TDynamicWriteBuffer(0)`: dobrar zero → laço infinito na primeira escrita | preservado e documentado; o L2 usa tamanhos ≥ 1 |
| Versões-base de escrita falham no meio (escrita parcial) | preservado; o L2 compara o buffer inteiro |
| Mensagens truncadas em 1.023 bytes | preservado |
| `readString` com tamanho `uint32` ≥ 2³¹ (memcpy negativo) e `max == 0` | indefinido no original; não reproduzido (o L2 pula esses casos) |
| `readString` em Go checa o tamanho **antes de alocar** | para um pacote declarar 2 GB não alocar 2 GB; mesmo resultado do original (`buffer empty`) |
| Construtores com ponteiro nulo ou tamanho negativo (mensagem no log) | não existem com slices Go |
| `TreatAllFiles` com nome-base ≥ 64 bytes (estouro de buffer) | indefinido no original; Go devolve o nome inteiro |
| `TreatAllFiles` em Go não vê `.` e `..` | só importaria com extensão `"."`, que não é usada |
| `SendMail`: mensagens de erro de `pipe`/`close` | não reproduzidas (Go usa `os/exec`); sendmail ausente e falha ao criar processo têm o mesmo texto |

## 5. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| UT-1 | Coordenadas: 10.000 empacotamentos (no mapa, relativos e com overflow) e 10.000 desempacotamentos de `uint32` aleatório | L2 | pass |
| UT-2 | `val` nos 256 bytes | L2 exaustivo | pass |
| UT-3 | `random(min,max)` com 5 seeds (inclusive 0 e `0xFFFFFFFF`) e faixas vazias e extremas, contra `glibcrand` | L2 | pass |
| UT-4 | `TReadBuffer`: 10.000 operações aleatórias (inclusive versões-base, `readString` com e sem limite e `skip`) comparando valor, exceção e posição após cada uma | L2 | pass |
| UT-5 | `TWriteBuffer`: 10.000 operações, inclusive strings de 65.534/65.535/70.000 bytes, NUL no meio e escritas parciais; buffer inteiro comparado | L2 | pass |
| UT-6 | `TDynamicWriteBuffer`: 10.000 operações comparando posição, tamanho dobrado e conteúdo | L2 | pass |
| UT-7 | `print`/`error`: truncagem (até 3.000 bytes), despacho para funções instaladas com o nível, `LogfileHandler` (caminho vazio, 100 linhas, erro ao fechar com errno) | L2 (FakeOS) | pass |
| UT-8 | `FileExists` (existe, não existe, EACCES, ENOTDIR), `TreatAllFiles` (300 diretórios aleatórios, diretório inexistente) | L2 (FakeOS) | pass |
| UT-9 | `SendMail`: 100 mensagens comparadas byte a byte, argv do filho, `exit(0)`, sendmail ausente | L2 (FakeOS) | pass |
| Mutação | 7 mutações (bordas de `ReadWord`, `skip` do `readString`, limite do marcador 0xFFFF, faixa do `random`, máscara de coordenada, truncagem do log, filtro de extensão): todas detectadas | L2 | pass |

### Lições registradas
- O primeiro teste de mutação de `ReadWord` passou despercebido no modo curto: com 300 operações, o caso "exatamente 1 byte sobrando" não apareceu. A correção foi viciar metade dos buffers para 0–7 bytes. Gerador aleatório precisa mirar as bordas.
- O emulador ganhou um **sistema operacional falso** (arquivos, diretórios, `fork`/`pipe`/`execlp` só em memória), captura de **exceções C++** e **callbacks**. Isso permitiu provar log, arquivos e e-mail sem tocar no disco nem criar processos.
