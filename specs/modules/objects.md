# Módulo original: `objects.c` (tipos de objeto)

- **Status da spec:** approved · **22/22 `verified`** (2026-11-24)
- **Destinos Go:**
  - [`internal/game/domain/item`](../../internal/game/domain/item): `Catalog` (o vetor `ObjectTypes`, `SpecialObjects` e a tabela de conversão), `ObjectType` e as enums;
  - [`internal/game/interfaces/persistence/objecttypes`](../../internal/game/interfaces/persistence/objecttypes): `LoadObjects` (`objects.srv`), `LoadConversionList` (`conversion.lst`) e `Load` (`InitObjects`).
- **Gerador:** [`specs/tools/gen_item_enums.py`](../tools/gen_item_enums.py) gera `enums.go` a partir do DWARF e das tabelas de `.data`.
- **Prova:** [`test/differential/objects_test.go`](../../test/differential/objects_test.go)

## 1. Responsabilidade
Cada item do jogo é uma instância de um **tipo de objeto** definido em `objects.srv`. Um tipo tem nome, descrição, 66 flags (Container, Take, Unmove…) e 62 atributos numéricos (Weight, WeaponAttackValue…). As flags também decidem quais dos 18 **atributos de instância** (Amount, Charges, Content…) cada item guarda, e em que posição. O `conversion.lst` leva os tipos do formato antigo (grupo/número) aos `TypeID`s atuais.

## 2. Estruturas
| Original | Go | Notas |
|---|---|---|
| `vector<TObjectType> ObjectTypes` (368 B), `TObjectType` (340 B) | `Catalog`, `typeData` | `Name`+0, `Description`+4, `Flags[9]`+8, `Attributes[62]`+20, `AttributeOffsets[18]`+268 |
| `ObjectType` (só o `TypeID`) | `ObjectType` (catálogo + id) | métodos iguais |
| `SpecialObjects[49]` | `Catalog.special` | `TypeID` por `SPECIALMEANING` |
| `OldGroup[8192]`, `OldNumber[8192]`, `NewType[65536]` | idem em `Catalog` | conversão |
| `FlagNames`, `TypeAttributeNames`, `TypeAttributeFlags`, `InstanceAttributeFlags` | `enums.go` (gerado) | — |

O vetor começa com os tipos 0 a 5000, zerados. Como o `vector` da CipSoft, ele **cresce** quando o arquivo define um `TypeID` fora da faixa, inclusive para baixo; os tipos novos começam zerados. O `objects.srv` real chega a 5090.

## 3. `objects.srv`
Pares `chave = valor`, lidos com o léxico de `script.c`:
- `TypeID = n` reinicia o tipo: sem nome nem descrição, sem flags, atributos 0 e posições de instância -1;
- `Name = "…"` e `Description = "…"`;
- `Flags = {a, b, …}` liga as flags e, no fim do bloco, numera os atributos de instância que elas dão;
- `Attributes = {Nome=n, …}` grava os atributos. `Meaning=m` também registra o tipo em `SpecialObjects[m]`.

Erros (lançados com linha, pelo léxico): `Identifier expected`, `Invalid type id`, `Unknown flag`, `Unknown attribute`, `Unknown meaning`, `Special object already defined`. O que foi lido antes do erro fica no catálogo.

### Quirks preservados
| Quirk | Onde |
|---|---|
| Chave desconhecida não consome o valor: ele vira a próxima "chave" (passa se for identificador; senão, `Identifier expected`) | `LoadObjects` |
| `TypeID` negativo estende o vetor para baixo e só então falha com `Invalid type id` | `LoadObjects`, `Catalog.at` |
| Vírgulas nas listas são opcionais e podem se repetir | `nextListItem` |
| Vários blocos `Flags` acumulam as flags; a numeração dos atributos de instância recomeça do zero e os sem flag mantêm o valor anterior | `UpdateAttributeOffsets` |
| `Meaning` aceita até 49, uma posição além do fim de `SpecialObjects[49]` (cai no espaço livre antes de `OldGroup`) | `Catalog.special` |
| `TypeAttributeFlags[Meaning]` é `Bank`, não `Special`: `getAttribute(Meaning)` exige `Bank` | `enums.go` |
| `Content` também vale para tipos `Chest` | `AttributeOffset` |
| "Sem nome" (NULL) e `Name = ""` são estados diferentes; `GetObjectTypeByName` pula os dois | `Catalog.TypeByName` |

## 4. `conversion.lst`
Linhas `grupo número tipo`, lidas com `std::ifstream >> int`. Antes de ler, a tabela é apagada. No fim, os tipos 0 a 10 convertem para eles mesmos e a criatura (99) para o antigo 250/0. Um tipo fora de 1–8191 registra `LoadConversionList: Ungültiger Typ` e lança `Error while loading conversion.lst`.

**QUIRK:** numa linha incompleta no fim do arquivo, o que falta repete os valores da linha anterior.

### Não reproduzido
- **Texto não numérico:** o `istream` entra em erro sem chegar ao fim, e o original fica em **laço infinito**. Em Go, `ErrConversionSyntax`.
- **Arquivo ausente:** o log do original tem um `%s` sem argumento (indefinido); em Go ele traz o caminho.
- **Grupo ou número fora de 0–255:** o original escreve fora de `NewType`; em Go a escrita é ignorada.

## 5. Consultas
| Original | Go | Falha (log, resultado) |
|---|---|---|
| `ObjectType::setTypeID` | `Catalog.Type` | fora da faixa: `Ungültiger Typ`, tipo 0 |
| `getName(n)` | `ObjectType.Name` | criatura: `Der Kreaturtyp hat keinen Namen`, NULL. O resto passa por `Plural` |
| `getAttribute` | `ObjectType.Attribute` | sem a flag do atributo: `Typ %d hat kein Flag %d für Attribut %d`, 0 |
| `GetSpecialObject` | `Catalog.SpecialObject` | fora de 1–49 ou indefinido: log, tipo 0 |
| `GetNewObjectType` / `GetOldObjectType` | `NewType` / `OldType` | sem conversão: log, tipo 0 |
| `GetObjectTypeByName(nome, móvel)` | `TypeByName` | o primeiro nome exato (sem artigo, sem maiúsculas); senão o primeiro que contém a palavra; nenhum: tipo 0 |

**QUIRK de `TypeByName`:** a busca por palavra compara `" nome "` cortado em 49 bytes (`snprintf` de 50), então só o começo de nomes longos conta.

### Não reproduzido
- Nomes de 64 bytes ou mais estouram o buffer de `getName`.
- `ObjectType` com `TypeID` inválido não existe em Go: `Type` o troca por 0. `GetOldObjectType` com tipo acima de 8191 lê fora de `OldGroup`.
- `GetObjectTypeByName(NULL)`.

## 6. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| OBJ-1 | 80 pares `objects.srv`/`conversion.lst` aleatórios: ~70 tipos por arquivo, com nomes, descrições Latin-1, flags e atributos em qualquer caixa, vários blocos `Flags`, significados (inclusive 49), tipos 0–10 e 99, e `TypeID` que estende o vetor (para cima e para baixo). Um terço dos arquivos tem um erro, alternando os 9 tipos. Compara exceção, logs, faixa do vetor e, para cada tipo, nome, descrição, as 66 flags, os atributos com flag e as 18 posições de instância. Também compara `SpecialObjects` e as 65.536 entradas da conversão | L2 | pass |
| OBJ-2 | 16.000 chamadas aleatórias às 14 funções de consulta (inclusive tipos fora da faixa, significados -1–51, nomes perto do corte de 49 bytes, `GetFlagByName`/`GetTypeAttributeByName` com caixa trocada) | L2 | pass |
| OBJ-3 | `objects.srv` e `conversion.lst` reais do tarball carregam sem log: faixa 0–5090, moeda = 3031, `5 gold coins` | manual, local | pass |
| Mutação | 12 mutações (nome da criatura, bit da flag, flag do atributo, Content via Chest, primeira correspondência parcial, corte de 49 bytes, conversão da criatura, posições -1, numeração, limite 49, estado do istream, vírgulas): **11 detectadas**. A do estado do `istream` só muda o resultado com texto não numérico, que trava o original e está fora do L2 | L2 | pass |

### Emulador
- **libstdc++ (`tibiaemu/libstdcxx.py`):** um `std::ifstream` mínimo para o `LoadConversionList`: construtores e destrutores vazios, `filebuf::open`/`close` sobre o FakeOS, `basic_ios::init`/`clear` e `operator>>(int&)`. O estado do stream fica na memória do objeto (`ios` em +0x90, estado em +0x14), onde o código original o lê.
- **Custo:** cada caso reaproveita o emulador, restaurando o cabeçalho do vetor e zerando os tipos usados. Ele só é recriado quando o vetor foi realocado.

### Lições registradas
- **Gerador:** um erro por arquivo, alternado de forma determinística. Com chances por tipo, ~70 tipos por arquivo faziam 75% dos arquivos falharem logo no começo.
- **Fronteira do corte de 49 bytes:** com artigo, um nome de 50 bytes já cai no QUIRK do `Plural`, que repete caracteres. A mutação do corte só foi detectada com nomes sem artigo de 47–48 bytes, gerados de propósito.
