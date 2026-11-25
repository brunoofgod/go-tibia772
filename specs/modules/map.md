# Módulo original: `map.c` (mapa e objetos)

- **Status da spec:** em andamento. É o maior módulo até agora: **84 funções, 38 KB**. O port é feito em fatias, cada uma com o próprio L2:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Armazenamento de objetos e troca de setores** | blocos de objetos, lista livre, tabela hash, `AccessObject`, acessores de `Object`, `CreateObject`, grade de setores, `InitSector`, troca com o disco (`SwapSector`/`UnswapSector`), `DeleteSwappedSectors` | **feita** (2026-11-24) |
| **2. Cron** (expiração de objetos) | heap mínimo por rodada e tabela de 2.047 listas: `CronSet`, `CronDelete`, `CronCheck`, `CronInfo`, `CronStop`, `CronExpire`, `CronChange` | **feita** (2026-11-24, junto com a 3) |
| **3. Manipulação de objetos** | `PlaceObject`, `CutObject`, `MoveObject`, `MergeObjects`, `SplitObject`, `ChangeObject`, `CopyObject`, `AppendObject`, `SetObject`, `DestroyObject`, `DeleteObject` e as consultas de container e de campo (`GetMapContainer`, `GetFirstObject`…) | **feita** (2026-11-24) |
| **4. Consultas do mapa e map.dat** | `IsOnMap`, `CoordinateFlag`, `IsPremiumArea`, `IsProtectionZone`, `IsNoLogoutField`, casas, depots, marcas, posições iniciais, `ReadMapConfig` | **feita** (2026-11-24) |
| **5. Setores em disco** | `LoadSector`/`SaveSector`, `LoadMap`/`SaveMap`, `RefreshSector`, `LoadObjects`/`SaveObjects`, `InitMap`, `ExitMap` | **feita** (2026-11-24) |
| **6. Patch de setores** | `PatchSector` (com `CleanHouseField`, de `houses.c`) | **feita** (2026-11-25) |

- **Destinos Go (fatia 1):**
  - [`internal/game/domain/world`](../../internal/game/domain/world): `Store` (objetos, hash, setores, troca), `Object`, `Record`, `Sector`;
  - [`internal/game/interfaces/persistence/swapfile`](../../internal/game/interfaces/persistence/swapfile): o formato `.swp`.
- **Prova:** fatia 1 em [`test/differential/mapstore_test.go`](../../test/differential/mapstore_test.go); fatias 2 e 3 em [`test/differential/mapobjects_test.go`](../../test/differential/mapobjects_test.go)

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

### Emulador
- **`unlink`:** novo stub, que apaga o arquivo e o tira do diretório.
- **`noop`:** troca uma função interna por uma vazia, como foi feito com `ReadMapConfig` e `LoadMap` no `InitMap`.
- **`Client.MaxInstructions`:** o `InitSector` com troca de setor passa de 50 milhões de instruções.

## 3. Fatias 2 e 3: cron e manipulação de objetos

O `ChangeObject` e o `DestroyObject` usam o cron, por isso as duas fatias foram juntas.

### Cron
Heap mínimo com índices a partir de 1, ordenado pela rodada de expiração (`TCronEntry`: objeto, rodada, `Previous`, `Next`). A posição 0 é a área de troca do `CronMove`. A tabela `CronHashTable[2047]` (`ObjectID % 2047`) aponta para listas encadeadas por `Previous`/`Next`, que dizem onde está cada objeto no heap.

| Função | Comportamento |
|---|---|
| `CronSet(obj, d)` | nova entrada na rodada `RoundNr+d`. **Não** confere se o objeto já está no cron: duas chamadas criam duas entradas |
| `CronCheck()` | o primeiro do heap, se a rodada dele já chegou (sem tirá-lo) |
| `CronInfo(obj, remover)` | rodadas que faltam, **no mínimo 1**; com `remover`, tira a entrada |
| `CronStop(obj)` | `CronInfo(obj, true)` |
| `CronExpire(obj, d)` | só para tipos `Expire`; `d = -1` usa `TotalExpireTime` |
| `CronChange(obj, d)` | muda a rodada e reordena |

### Manipulação de objetos
Um objeto está numa lista encadeada por `Next` que começa no `Content` do container.

- **Container comum:** `PlaceObject` põe no começo, ou no fim com `append`.
- **Container do mapa:** a lista é ordenada pela prioridade de `GetObjectPriority`: Bank 0, Clip 1, Bottom 2, Top 3, criatura 4 e o resto 5. Sem `append`, o objeto novo entra antes dos objetos comuns e das criaturas de mesma prioridade, ou seja, fica por cima deles.

| Função | Comportamento |
|---|---|
| `SetObject` / `AppendObject` | cria, muda o tipo (`ChangeObject`) e põe por cima / no fim; para uma criatura, guarda o id |
| `CutObject` / `MoveObject` | tira da lista / tira e põe em outro container |
| `ChangeObject(obj, tipo)` | antes (se o tipo antigo não é 0): guarda o Amount, tira do cron, apaga os textos se o tipo novo não tem Text, recupera o `SavedExpireTime` e zera o `Responsible` de campos mágicos. Depois: Amount ≥ 1, Charges, PoolLiquidType e RemainingUses padrão, `SavedExpireTime` e `CronExpire` |
| `CopyObject` | `SetObject` do mesmo tipo, cópia crua dos 4 atributos, Content zerado e textos duplicados |
| `SplitObject` | copia para o mesmo container e divide o Amount |
| `MergeObjects` | soma no destino, até 100, e apaga a origem |
| `DestroyObject` | apaga os textos, destrói o conteúdo, tira do cron (se `Expire`) e libera a posição; **não** tira o objeto do container |
| `DeleteObject` | `CutObject` + `DestroyObject` |

### Quirks preservados
| Quirk | Onde |
|---|---|
| `GetMapContainer(x,y,z)` marca o setor como usado (`TimeStamp = RoundNr`), mesmo trocado: é o que decide o próximo setor a trocar | `MapContainer` |
| `GetFirstContainerObject` não confere se o container existe, só se é `NONE`; o log de "kein Container" mostra o **tipo**, não o objeto | `FirstInContainer` |
| Dois objetos Bank, Bottom ou Top no mesmo campo registram `Zwei %s-Objekte`, e o novo entra assim mesmo | `Place` |
| `PlaceObject` não tira o objeto de onde ele estava | `Place` |
| O que passa de 100 num `MergeObjects` se perde | `Merge` |
| O log de `GetMapContainer(Object)` escreve "übergebenes" com ü minúsculo | `MapContainerOf` |
| `CronSet` repetido cria entradas duplicadas | `CronSet` |

### Não reproduzido (indefinido ou travamento no original)
- **Cortar um objeto que não está na lista do seu container** (inclusive um objeto solto): o original percorre a lista para sempre.
- **`DestroyObject` de um container cujo `Content` aponta para um objeto que não existe:** registra o erro para sempre.
- **`MergeObjects` de tipo não cumulativo:** o log tem dois `%d` e um argumento só.
- **`CopyObject` de um objeto Text cujo número de texto não existe:** `GetDynamicString` devolve NULL e o `AddDynamicString` lê o endereço 0. Acontece com um objeto que **virou** carta com `ChangeObject` e herdou no slot do texto o valor do tipo anterior.

## 4. Verificação (fatias 2 e 3)
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MAP-2 | 8 cenários, **20.000 operações**, metade com troca de setores, de modo que containers com conteúdo vão para o disco e voltam. Um tipo de objeto para cada caso de `ChangeObject` e para cada prioridade. As operações são `SetObject` (inclusive criatura com id 0), `AppendObject`, `MoveObject` (sem ciclos), `DeleteObject`, `SplitObject`, `MergeObjects` (inclusive acima de 100), `CopyObject` (inclusive cartas com texto e editor), `ChangeObject` (tipo e atributo), `AddDynamicString`, as 7 funções do cron, `RoundNr`, `GetObjectCoordinates`, as duas `GetMapContainer`, `GetFirstObject`, `GetFirstSpecObject`, `GetFirstContainerObject`, `GetContainerObject`, `getCreatureID`, `GetObjectPriority` e os quirks de `get/setAttribute`. Depois de cada operação: retorno, logs, `print` e arquivos. A cada 250 e no fim: hash, lista livre, setores e o cron inteiro (heap e `CronHashTable`). No fim, todas as posições | L2 | pass |

Com isso, 4 das 5 funções que estavam `ported` na fatia 1 (`setAttribute`, `getCreatureID`, `GetObjectCoordinates`, `SwapObject`) passaram a `verified`. O `InitMap` continua `ported`, porque depende das fatias 4 e 5.

## 5. Fatia 4: consultas do mapa e map.dat

- **Destinos Go:**
  - [`world/mapinfo.go`](../../internal/game/domain/world/mapinfo.go): as consultas;
  - [`persistence/mapconfig`](../../internal/game/interfaces/persistence/mapconfig): o `map.dat`.
- **Prova:** [`test/differential/mapconfig_test.go`](../../test/differential/mapconfig_test.go).

### `map.dat` (`ReadMapConfig`)
Chaves (em qualquer caixa), lidas com o léxico de scripts; includes como `@"mem.dat"` funcionam.

| Chave | Padrão |
|---|---|
| `SectorXMin`/`SectorXMax`, `SectorYMin`/`SectorYMax` | 1000 / 1015 |
| `SectorZMin`/`SectorZMax` | 0 / 15 |
| `RefreshedCylinders` | 1 |
| `Objects` (tamanho da tabela hash) | 1.048.576 |
| `CacheSize` (objetos na memória) | 655.360, que na saída vira o número de blocos de 32.768 |
| `NewbieStart`, `VeteranStart` = `[x,y,z]` | sem padrão |
| `Mark = ("nome", [x,y,z])` e `Depot = (n, "cidade", tamanho)` | — |

A validação é feita no fim, nesta ordem, e o primeiro valor inválido vira o erro:
1. `SectorXMin` > 0 e `SectorXMax` ≤ 2046; `SectorYMin` > 0 e `SectorYMax` ≤ 2046; `SectorZMin` ≥ 0 e `SectorZMax` ≤ 15;
2. mínimo ≤ máximo em x, y e z;
3. `CacheSize` múltiplo de 32.768 e positivo;
4. `Objects` positivo e potência de 2;
5. `NewbieStart` e `VeteranStart` com x diferente de 0.

Os valores numéricos e as marcas voltam ao padrão a cada leitura, mas os **depots se acumulam**. O vetor de depots começa em 0–4 e cresce, inclusive para baixo, com `n` fora da faixa.

### Consultas
| Função | Comportamento |
|---|---|
| `IsOnMap` | x/32, y/32 e z dentro da grade |
| `CoordinateFlag(x,y,z,f)` | algum objeto do campo tem a flag f |
| `IsPremiumArea` | regiões **fixas no código**, em setores absolutos: x/32 > 1035, ou > 1031 com y/32 ≤ 998, e assim por diante; senão y/32 ≥ 1016. z não conta |
| `IsProtectionZone` / `IsNoLogoutField` | bits 2 e 1 das flags do campo |
| `IsHouse` / `GetHouseID` / `SetHouseID` | número da casa nos 16 bits altos de `Attributes[3]` do container do mapa |
| `GetDepotNumber` / `GetDepotName` / `GetDepotSize` | pela cidade, sem diferenciar maiúsculas / pelo número (`unknown` se inválido) / tamanho, o dobro para premium |
| `GetStartPosition` / `GetMarkPosition` | novato ou veterano / ponto pelo nome |

### Quirks preservados
| Quirk | Onde |
|---|---|
| `SetHouseID` num campo que já é de uma casa registra uma mensagem com três `%d` e nenhum argumento. O original imprime o que ficou na pilha, que é **y, z, z** (confirmado pelo L2) | `SetHouseID` |
| `SetHouseID` **soma** o número ao campo; como só é chamado com o campo em 0, equivale a gravar | `SetHouseID` |
| `SetHouseID` fora do mapa não faz nada; sem container, só `print(3, …)` | `SetHouseID` |
| O log de container inexistente em `IsHouse` diz "GetHouseID" | `IsHouse` |
| `GetDepotSize` de um depot com tamanho ≤ 0 registra o erro e **grava** 1 | `DepotSize` |
| Os depots não voltam ao padrão entre leituras de `map.dat` | `mapconfig.Read` |

### Não reproduzido
- **Nomes longos:** um nome de ponto com 20 bytes ou mais estoura `TMark::Name[20]`.
- **Cidade NULL:** `GetDepotNumber(NULL)` não existe em Go.

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MAP-4a | **400 `map.dat` aleatórios** lidos em sequência, para os depots se acumularem. Incluem caixa trocada, include, depots de -2 a 7, marcas, cada valor inválido, os limites exatos (2046, cidade com 19 e com 20 caracteres), chave desconhecida e arquivo ausente. Compara exceção, logs, todos os globais, as marcas e o vetor de depots inteiro | L2 | pass |
| MAP-4b | **8.000 consultas** depois do `InitMap` real, com `ReadMapConfig` lendo um `map.dat`. Há 6 de 8 setores criados, objetos de cada prioridade, flags de campo gravadas nos dois lados e casas | L2 | pass |
| MAP-4c | O `map.dat` real do tarball, com `@"mem.dat"`, é lido sem log: setores 996–1043 × 984–1031 × 0–15, 640 blocos, 50 marcas e depots 0–8 | manual, local | pass |
| Mutação | 15 mutações: regiões premium, bits de flag, a pilha do log, soma × atribuição, premium × 2, conserto do tamanho, cidade vazia, comparação sem caixa, limites 2046 e 19, conversão de `CacheSize`, acúmulo dos depots e padrão de `RefreshedCylinders`. **15 de 15 detectadas** | L2 | pass |

## 6. Fatia 5: setores em disco

- **Destinos Go:**
  - [`world/sectordata.go`](../../internal/game/domain/world/sectordata.go): o formato binário dos objetos (`LoadObjects`/`SaveObjects`), `RefreshSector` e `MarkField`;
  - [`persistence/sectorfile`](../../internal/game/interfaces/persistence/sectorfile): os arquivos `.sec` (`LoadSector`, `SaveSector`), o mapa inteiro (`Map.Load`, `Map.Save`) e `Map.Exit`;
  - [`item.InstanceAttributeByName`](../../internal/game/domain/item/catalog.go): os nomes dos atributos nos arquivos.
- **Prova:** [`test/differential/sectorfile_test.go`](../../test/differential/sectorfile_test.go).
- **Fatia 6:** `PatchSector`, que chama `CleanHouseField` do módulo de casas, ficou para depois da fatia 3 de `houses.c` (ver a seção 7). O caminho `skip` de `LoadObjects` do script só é usado por ele.

### Arquivo de setor (`MAPPATH/xxxx-yyyy-zz.sec`)
Um script com um campo por linha:

```
0-0: Refresh, Content={102 Amount=7}
3-31: NoLogout, ProtectionZone,
31-2: Content={100 Content={105 String="oi", 102 Amount=2}, 102 Amount=100}
```

- **Campo:** uma sequência de bytes `x-y`, de 0 a 31 dentro do setor, seguida de `:`. Erros de sintaxe: "coordinate expected" para uma flag antes do campo, "next map point expected" e "unknown map flag".
- **Flags** (identificadores, em qualquer caixa): `Refresh`, `NoLogout` e `ProtectionZone`. Ligam o bit no campo e no setor (`TSector::MapFlags`).
- **`Content`:** uma lista de objetos. Cada objeto é um tipo seguido de atributos `Nome=valor`, com os nomes de `InstanceAttributeNames` (`Level` é `DOORLEVEL`, `String` é `TEXTSTRING`). `Content={…}` dentro de um objeto abre a lista dos objetos de dentro. Um símbolo qualquer encerra os atributos e é examinado de novo como início do próximo objeto. Erros: "unknown object type" e "unknown attribute".

A lista vai primeiro para um formato binário, que `LoadObjects(TReadStream&)` lê. É o mesmo formato dos dados de `RefreshSector`:

```
uint16 tipo, { byte atributo, valor }…, 0xff
```

- O valor é um uint32 ou, para `String` e `Editor`, um texto.
- O atributo 0 (`Content`) abre a lista dos objetos de dentro, terminada por `0xffff`.
- Os tipos 1 a 10 (posições do corpo) não criam objeto: pegam a posição já existente no container.
- `RemainingExpireTime` diferente de 0 muda a expiração no cron.

### Gravação
- **`SaveSector`:** grava o cabeçalho `# Tibia - graphical Multi-User-Dungeon` / `# Data for sector x/y/z` e os campos com objetos ou flags. A ordem é x e, dentro dele, y.
- **`SaveObjects`:** grava os atributos 1 a 17 que o tipo tem e que não valem 0, com `RemainingExpireTime` gravando o que falta no cron. Depois vem o `Content`. Criaturas não são gravadas.
- **Setor vazio:** registra "ist leer" e apaga o arquivo.
- **`SaveMap`:** grava todos os setores da grade em `%04u-%04u-%02u.sec`.

### Carga do mapa (`LoadMap`)
- Lê os nomes do diretório na ordem do `readdir`: os que têm mais de 8 caracteres, terminam em `.sec` e passam em `sscanf("%d-%d-%d.sec")` com 3 números.
- O `sscanf` aceita brancos e sinal antes de cada número e satura no estouro. Depois do z, nada é conferido: `1000-1000-7x.sec` é o setor 1000/1000/7.
- Um setor fora do mapa é ignorado, mas entra na contagem de "Sektoren geladen".
- Um setor carregado duas vezes, por nomes diferentes, registra "existiert schon" e recebe os objetos das duas vezes.
- Erro em um setor: registra "LoadSector: Kann Datei … nicht lesen" e "# Fehler: <motivo>", e lança "Cannot load sector", que interrompe o `LoadMap`. Sem o diretório, lança "Cannot load map".

### `RefreshSector`
Num setor com a flag `Refresh`, para cada campo dos dados apaga tudo o que não é criatura e cria os objetos lidos. Um erro de leitura é registrado como "RefreshSector: Fehler beim Auslesen der Daten (…)".

### Quirks preservados
| Quirk | Onde |
|---|---|
| Depois dos atributos, qualquer símbolo encerra o objeto e é lido de novo como separador ou fim da lista | `objectscript.Read` |
| Os tipos 1 a 10 não criam objeto: usam a n-ésima posição do container, e sem ela registram o erro e seguem com NONE | `Store.LoadObjects` |
| O `sscanf` do nome ignora o que vem depois do z e satura números grandes; arquivos fora do mapa contam como carregados | `Map.Load` |
| `SaveObjects` com `single` não grava nada para uma criatura | `Store.SaveObjects` |
| Um setor sem nada é apagado do disco ao gravar | `Map.SaveSector` |

### Não reproduzido
- **Flags num campo fora do setor:** um campo `x-y` com x ou y acima de 31 e uma flag escreve fora de `TSector::MapCon` no original. Em Go a flag do campo é ignorada. Só com `Content`, o campo cai no setor vizinho, e isso é reproduzido.
- **Atributo inválido no binário:** um número de atributo acima de 17 lê fora da tabela de nomes ao converter para texto.
- **`SavingMap`:** a proteção contra duas gravações simultâneas, impossível numa goroutine só.

### Emulador
- **Desempilhamento de exceções C++** ([`tools/emu/tibiaemu/unwind.py`](../../tools/emu/tibiaemu/unwind.py)):
  - o `throw` agora procura o `catch` do original pelas regras de CFI do `.eh_frame` e pelas LSDA, roda os destrutores no caminho e entra no `catch`;
  - sem `catch`, a chamada externa faz o papel do `catch` de quem chamaria a função no jogo;
  - era preciso para os `catch` de `LoadSector`, `SaveSector` e `RefreshSector`;
  - toda a suíte diferencial anterior continua passando com ele.
- **`sscanf`** com `%d`, como a glibc.
- **`fopen` de escrita** registra o arquivo novo no diretório (para o `readdir`).

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MAP-5a | **250 mapas aleatórios** (175 carregados, 75 com erro), com o `InitMap` real (`ReadMapConfig` e `LoadMap`). Os arquivos têm campos com flags em qualquer caixa, campos repetidos, campos fora do setor, objetos aninhados, posições do corpo, criaturas, atributos inválidos para o tipo, atributo depois do `Content`, textos com escapes e cada erro de sintaxe. Os nomes incluem `+x- y-z.sec`, `x-y-zx.sec`, o mesmo setor com dois nomes, setores fora do mapa e um arquivo listado que não existe; também há o diretório ausente e um caso com troca de setores durante a carga. Compara a exceção, os logs, os `print`, os arquivos e o estado inteiro: hash, posições, setores, cron e `ObjectCounter` | L2 | pass |
| MAP-5b | **4.375 operações** depois da carga: `RefreshSector` (em campos com criatura, com dados truncados, num setor sem `Refresh` e fora da grade) e `SaveObjects` de um objeto ou de uma lista, com containers cheios e buffer pequeno demais (exceção "buffer full") | L2 | pass |
| MAP-5c | `SaveMap`, também com falha ao criar e ao fechar o arquivo, e `ExitMap` com e sem gravação. Compara os `.sec` gravados byte a byte e os `.swp` apagados | L2 | pass |
| MAP-5d | O **mapa real do tarball**: 9.873 setores e 8.878.707 objetos carregados sem nenhum log e regravados **idênticos byte a byte** | manual, local | pass |
| Mutação | 19 mutações: posições do corpo, `CronChange` com 0, atributos depois do conteúdo, criaturas no `SaveObjects` e no refresh, atributo inicial, `CronInfo` na gravação, OR das flags, o retorno de `single`, ordem x-y do campo, brancos do `sscanf`, setor vazio, campo sem nada, o erro relançado, o formato do nome, a contagem de setores, separadores e o `first` da conversão para texto. **19 de 19 detectadas**; 3 só depois de reforçar o gerador (atributo depois do `Content`, refresh em campo com criatura e `SaveObjects` único de container) | L2 | pass |
| Emulador | Teste Python do `catch` de `LoadSector`. A suíte diferencial anterior inteira passa com o desempilhamento | L1 | pass |

## 7. Fatia 6: patch de setores

- **Destinos Go:** `sectorfile.Map.PatchSector` (com `OrigPath` e `Rename` no `Map`); `world.Store.ClearField` e `SetFieldFlag`.
- **Prova:** [`test/differential/patchsector_test.go`](../../test/differential/patchsector_test.go), no mundo de casas da fatia 3 de `houses.c` (casas, pool de jogadores e depots).

### `PatchSector(sx, sy, sz, fullSector, script, saveHouses)` @0x0805dcf0, 4.947 bytes
Aplica um patch (no formato do arquivo de setor) ao setor com o jogo rodando, e atualiza o mapa original (ORIGMAP).

1. **Setor:** se não existe, "Lege Sektor %d/%d/%d neu an." e `InitSector`.
2. **Campos do patch:** cada `x-y:` marca o campo como "no patch".
   - **Campo de casa:** é da casa (`IsHouse`), ou tem algo pendurado virado para um campo de casa:
     - `HOOKSOUTH`: (x−1, y+1), (x, y+1), (x+1, y+1);
     - `HOOKEAST`: (x+1, y−1), (x+1, y), (x+1, y+1).
   - **Com `saveHouses`:** o campo de casa fica como está.
   - **Sem `saveHouses`:** as coisas do campo de casa vão para o depot do dono (`CleanHouseField`), e o campo é trocado.
   - **Troca:** apaga tudo o que não é criatura, sempre a partir do primeiro objeto, e zera as flags do campo; o campo fica marcado como "trocado".
   - **`Refresh`, `NoLogout`, `ProtectionZone`:** ligam a flag do setor sempre, e a do campo só se ele não é uma casa preservada.
   - **`Content=`:** os objetos são criados no campo; numa casa preservada, só são lidos.
3. **`fullSector`:** os campos que não estavam no patch também passam pela troca (ou pela preservação de casa).
4. **ORIGMAP:** grava `ORIGMAPPATH/xxxx-yyyy-zz.sec~`:
   - **Cabeçalho:** o mesmo do `SaveSector`.
   - **Cópia:** se o setor já existia, copia do arquivo antigo os campos que não foram trocados, com flags e conteúdo como estavam.
   - **Campos trocados:** escreve-os a partir do mapa (como `SaveSector`).
   - **Troca do arquivo:** apaga o antigo (se havia) e renomeia o `.sec~`. Se o rename falha, registra o erro com o errno e lança "cannot patch ORIGMAP".

### Quirks preservados
| Quirk | Onde |
|---|---|
| As flags do patch ligam a flag do setor mesmo num campo de casa preservado | `PatchSector` |
| Na cópia do ORIGMAP, um campo que só tem flags fica sem quebra de linha (o original só quebra depois de `Content=`), e o campo seguinte continua na mesma linha | cópia do ORIGMAP |
| O `Content=` do arquivo antigo é lido mesmo num campo trocado, que não é copiado | cópia do ORIGMAP |
| O erro do rename mostra o retorno (−1) e o nome do `.sec~` | ORIGMAP |
| Um erro de script no patch para no meio: o que já foi trocado fica, e o ORIGMAP não é tocado; um erro de `CleanHouseField` (depot) passa direto | `PatchSector` |
| Sem o arquivo antigo de um setor que existe, o erro de abertura passa direto (o mapa já foi trocado) | ORIGMAP |

### Não reproduzido
- **Campo acima de 31:** um `x-y` com x ou y acima de 31 (no patch ou no ORIGMAP) escreve fora das tabelas do original. Aqui é um erro de script ("next map point expected").
- **Setor fora da matriz:** o original registra o erro de `matrix3d` e usa o primeiro setor da matriz.

### Emulador
- **`rename`:** o FakeOS move o arquivo; `rename_errno` força a falha.
- **`TReadScriptFile`:** o teste monta o léxico do patch na memória do emulador (construtor, `open`, destrutor) e passa a referência ao `PatchSector`.

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MAP-6 | **40 mundos com 10 patches** (400 no total) sobre o mundo de casas, com ORIGMAP para os setores que existem (às vezes faltando ou com erro), criaturas nos campos e quadros pendurados. Patches com campos repetidos, flags, conteúdo aninhado, campos com algo pendurado virado para casas, `fullSector` e `saveHouses` aleatórios, um setor novo e erros (sem coordenada, flag desconhecida, separador inválido, número solto, tipo inexistente), e o rename às vezes falhando. `PrepareHouseCleanup`/`FinishHouseCleanup` em volta. Compara exceção, logs, prints, as chamadas (`Create`…), cada objeto do mapa, as casas, o pool, os depots auxiliares e os arquivos (o ORIGMAP byte a byte) | L2 | pass |
| Cobertura | 100% de `PatchSector`, a não ser o campo acima de 31 (não reproduzido) | L2 | pass |
| Mutação | 22 mutações: os vizinhos das paredes (sul e leste), a casa limpa e a preservada, a marca de campo trocado e de campo no patch, a flag do setor e a do campo, o conteúdo numa casa preservada, a coordenada, `fullSector`, o arquivo antigo (abrir e apagar), a mensagem e a exceção do rename, a cópia só dos campos não trocados, a quebra de linha depois de `Content=`, só os campos trocados do mapa, o cabeçalho, as flags zeradas na troca e as criaturas preservadas. **21 de 21 não equivalentes detectadas**; 3 só no modo completo, uma delas depois de pôr um ORIGMAP velho de um setor que ainda não existe. Equivalente: o nível do print "Lege Sektor" (o L2 compara o texto na saída, não o nível) | L2 | pass |
