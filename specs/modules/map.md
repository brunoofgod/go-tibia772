# Módulo original: `map.c` (mapa e objetos)

- **Status da spec:** em andamento. É o maior módulo até agora: **84 funções, 38 KB**. O port é feito em fatias, cada uma com o próprio L2:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Armazenamento de objetos e troca de setores** | blocos de objetos, lista livre, tabela hash, `AccessObject`, acessores de `Object`, `CreateObject`, grade de setores, `InitSector`, troca com o disco (`SwapSector`/`UnswapSector`), `DeleteSwappedSectors` | **feita** (2026-11-24) |
| 2. Cron (expiração de objetos) | `CronSet`, `CronDelete`, `CronExpire`, `CronChange`… (heap de 2.047 entradas) | a fazer |
| 3. Manipulação de objetos | `PlaceObject`, `CutObject`, `MoveObject`, `MergeObjects`, `SplitObject`, `ChangeObject`, `CopyObject`, `DestroyObject`… | a fazer |
| 4. Consultas do mapa e map.dat | `GetMapContainer`, `CoordinateFlag`, `IsProtectionZone`, casas, depots, marcas, `ReadMapConfig` | a fazer |
| 5. Setores em disco | `LoadSector`/`SaveSector`, `LoadMap`/`SaveMap`, `RefreshSector`, `PatchSector` | a fazer |

- **Destinos Go (fatia 1):**
  - [`internal/game/domain/world`](../../internal/game/domain/world): `Store` (objetos, hash, setores, troca), `Object`, `Record`, `Sector`;
  - [`internal/game/interfaces/persistence/swapfile`](../../internal/game/interfaces/persistence/swapfile): o formato `.swp`.
- **Prova (fatia 1):** [`test/differential/mapstore_test.go`](../../test/differential/mapstore_test.go)

## 1. Fatia 1: armazenamento de objetos

### Estruturas
| Original | Go | Notas |
|---|---|---|
| `TObject` (32 B): `ObjectID`, `NextObject`, `Container`, `Type`, `Attributes[4]` | `Record` | também é o registro dos arquivos `.swp` |
| `ObjectBlock[OBCount]` de 32.768 `TObject` | `Store.slots` | posições globais `bloco*32768 + i` |
| `FirstFreeObject` + `NextObject` dos livres | `Store.free`, `freeNext` | pilha (LIFO) |
| `HashTableData`, `HashTableType`, `HashTableMask`, `HashTableFree` | `hashData`, `hashType`… | 0 vazio, 1 presente, 2 trocado (dado = número do arquivo), `0xff` posição 0 reservada |
| `CreateObject::Iterator`, `SwapSector::FileNumber` | `iterator`, `fileNumber` | — |
| `matrix3d<TSector*> *Sector`, `TSector` (4.104 B) | `sectorGrid`, `Sector` | `MapCon[x][y]`, `TimeStamp`, `Status`, `MapFlags` |

Um container do mapa (tipo 0) guarda o primeiro objeto dentro em `Attributes[0]`, x e y em `[1]` e `[2]`, e z e as flags do campo nos dois bytes baixos de `[3]`.

### Comportamento
- **Tabela hash:** o ObjectID é o índice (`id & mask`), sem colisão: o `CreateObject` procura, a partir do `Iterator`, o próximo ID cuja posição está vazia.
  - O `Iterator` não avança depois da criação.
  - Quando sobram menos de `Size/16` posições, a tabela dobra.
  - A posição 0 é reservada e guarda um objeto vazio: é o que `AccessObject` devolve para um objeto que não existe.
- **Troca de setores:** quando a lista livre acaba, o setor carregado com o menor `TimeStamp` vai para `SAVEPATH/%08ld.swp`, com os objetos em pré-ordem (container antes do conteúdo). As posições são liberadas e a hash passa a apontar para o número do arquivo.
  - O primeiro acesso a qualquer objeto do setor traz o setor inteiro de volta e apaga o arquivo.
  - O número do arquivo pula os que já existem e volta a 1 depois de 99.999.999.
- **Logs:** `print(2, "Lagere Sektor %d/%d/%d aus...")` e `"Lagere Sector %d/%d/%d ein..."` (com "Sector" em inglês na volta).

### Quirks preservados
| Quirk | Onde |
|---|---|
| `AccessObject` de um objeto inexistente devolve o objeto vazio da posição 0, sem log; quem escreve nele altera esse objeto | `access` |
| `Exists`/`AccessObject` de **qualquer** ID cuja posição na hash esteja trocada traz aquele setor de volta, mesmo que o ID não seja dele | `lookup` |
| `ResizeHashTable` traz de volta **todos** os setores trocados antes de reorganizar | `resizeHash` |
| A hash conta os objetos trocados como ocupados: só a dobra os libera | `hashFree` |
| Empate de `TimeStamp` na troca: fica o primeiro, na ordem x, y, z | `swapOut` |
| Índice fora da grade de setores registra o erro e usa a primeira posição | `sectorGrid.at` |
| `InitSector` acessa o objeto três vezes por campo: se a criação falha, são três erros de objeto nulo, gravando no objeto vazio | `InitSector` |
| `setAttribute` com 0: vira 1 em Amount, Charges e PoolLiquidType, e vira `TotalUses` em RemainingUses | `SetAttribute` |
| Um objeto do arquivo de troca que já existe ocupa uma posição que nunca volta à lista livre | `swapIn` |
| `DeleteSwappedSectors` apaga os nomes de 12 caracteres que terminam em `.swp`, mesmo sem número (`1234567X.swp`) | `swapfile.Clear` |

### Não reproduzido
- **`abort()`:** nenhum setor para trocar, ou arquivo de troca que não abre ou não grava, viram `panic(*world.FatalError)` depois das mesmas mensagens `FATAL ERROR…`.
- **Arquivo de troca truncado:** o original restaura registro a registro e aborta no que faltar; o Go lê o arquivo antes e aborta sem restaurar nada.
- **Recursão infinita:** um `Content` apontando para um ID cuja posição na hash esteja trocada, durante a troca de um setor, faz o original trazer outro setor de volta e trocar o mesmo setor de novo, até estourar a pilha.
- **Leitura para o endereço 0:** no `UnswapSector` sem posição livre, o original lê para o endereço 0.

## 2. Verificação (fatia 1)
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MAP-1 | 9 cenários, ~9.000 operações, em três tipos: tabela hash pequena (dobra várias vezes), mais setores do que cabem num bloco (troca), e ~65 setores com a tabela dobrando enquanto há setores trocados. Antes há o `InitMap` real (com `ReadMapConfig` e `LoadMap` vazios), com `SAVEPATH` contendo arquivos velhos, nomes que não são de troca, arquivos que existem sem aparecer no `readdir` e o diretório ausente. As operações são `InitSector` (inclusive fora da grade e repetido), `CreateObject`, `RoundNr`, `exists`, `AccessObject`, `get/setAttribute`, `GetObjectCoordinates`, `GetMapContainerFlags`, `getCreatureID`, `getNextObject`, `getContainer` e `getObjectType`. Depois de cada uma: retorno, logs, `print` e os arquivos (inclusive os bytes dos `.swp`). A cada 150, e no fim: tabela hash inteira, lista livre, `Iterator`, `FileNumber` e todos os setores. No fim: as 32.768 posições, inclusive o encadeamento e o conteúdo velho das livres | L2 | pass |

### O que fica para a fatia 3
A troca de containers com conteúdo, `getCreatureID` de uma criatura, `GetObjectCoordinates` subindo por containers e os quirks de `setAttribute` dependem de pôr objetos dentro de outros e de mudar o tipo, o que vem com `PlaceObject`/`ChangeObject`. Até lá essas funções ficam `ported`.

### Emulador
- **`unlink`:** novo stub, que apaga o arquivo e o tira do diretório.
- **`noop`:** troca uma função interna por uma vazia, como foi feito com `ReadMapConfig` e `LoadMap` no `InitMap`.
- **`Client.MaxInstructions`:** o `InitSector` com troca de setor passa de 50 milhões de instruções.
