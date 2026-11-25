# Módulo original: `crplayer.c` (jogadores)

- **Status da spec:** em andamento. O módulo tem o `TPlayer` (a criatura do jogador, com conexão, trocas, vocação, VIPs e ataques) e, por baixo dele, os dados persistentes. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Pool, índice e depots** | `InitPlayerPool`, `SavePlayerPoolSlot`, `FreePlayerPoolSlot`, `GetPlayerPoolSlot`, `AssignPlayerPoolSlot`, `AttachPlayerPoolSlot` (×2), `IncreasePlayerPoolSlotSticky`, `DecreasePlayerPoolSlotSticky` (×2), `ReleasePlayerPoolSlot`, `SavePlayerPoolSlots`, `ExitPlayerPool`; `GetPlayerIndexEntryNumber`, `InsertPlayerIndex`, `SearchPlayerIndex`, `InitPlayerIndex`, `PlayerExists`, `GetCharacterID`, `GetCharacterName`; `LoadDepot`, `SaveDepot`; `GetProfessionName` | **feita** (2026-11-25) |
| 2. Lista de jogadores | `GetNumberOfPlayers`, `GetPlayer` (×2), `IsPlayerOnline`, `IdentifyPlayer`, `LogoutAllPlayers`, `CloseProcessedRequests`, `NotifyBuddies`, `CreatePlayerList`, `PrintPlayerPositions`, `SendExistingRequests` | a fazer; depende de `TPlayer` e das conexões |
| 3. `TPlayer` | construtor, destrutor, `LoadData`/`SaveData`, inventário, trocas, vocação, VIPs, estímulos, ataques… | a fazer; depende de criaturas, conexões e `operate.c` |

- **Destinos Go:**
  - [`internal/game/domain/player`](../../internal/game/domain/player): `Pool` (o pool de slots), `Index` (o índice de nomes), `Depots` e `ProfessionName`;
  - [`internal/game/application/players`](../../internal/game/application/players): `InitIndex`, que carrega o índice do banco;
  - [`internal/game/application/port`](../../internal/game/application/port): `PlayerDirectory`/`PlayerQuery` (o banco de personagens do QueryManager);
  - [`internal/game/interfaces/persistence/characterfile`](../../internal/game/interfaces/persistence/characterfile): `Storage`, os arquivos `.usr` para o pool.
- **Prova:** [`test/differential/playerpool_test.go`](../../test/differential/playerpool_test.go) (pool, índice, vocações) e [`test/differential/depot_test.go`](../../test/differential/depot_test.go).

## 1. Fatia 1: pool de jogadores

### Responsabilidade
Os dados dos personagens (`TPlayerData`, ver [dbfuncs.md](dbfuncs.md)) ficam num pool de **2.000 slots**. Um slot é usado por uma thread de cada vez (o jogo, o leitor de logins, o escritor), que o **trava** com o próprio pid (`Locked`); quem ainda precisa dos dados, mesmo sem travar, o **segura** (`Sticky`). Os dados mudados (`Dirty`) são gravados no `.usr` antes de o slot ser reaproveitado.

### Estado global
| Original | Go |
|---|---|
| `PlayerDataPool[2000]` (`TPlayerData`, 7.628 bytes cada) | `player.Pool.Slots` |
| `PlayerDataPoolMutex` (`Semaphore(1)`) | o `sync.Mutex` de `Pool` |
| `getpid()`, `DelayThread`, `time()` | `Pool.Thread`, `Pool.Delay`, `Pool.Now` (injetados) |

### Funções
| Original | Go | O que faz |
|---|---|---|
| `InitPlayerPool` | `Pool.Init` | zera só o `CharacterID` de cada slot |
| `GetPlayerPoolSlot` | `Pool.Get` | busca linear pelo ID; ID 0 é erro |
| `AssignPlayerPoolSlot(id, dontWait)` | `Pool.Assign` | devolve o slot travado, carregando o `.usr` se o personagem não estava no pool |
| `AttachPlayerPoolSlot(id, dontWait)` | `Pool.Attach` | trava o slot de um personagem que já está no pool |
| `AttachPlayerPoolSlot(slot, dontWait)` | `Pool.AttachSlot` | trava um slot |
| `Increase/DecreasePlayerPoolSlotSticky` | `IncreaseSticky`, `DecreaseSticky`, `DecreaseStickyID` | segura e solta |
| `ReleasePlayerPoolSlot` | `Pool.Release` | destrava (só quem travou) |
| `SavePlayerPoolSlot` | `Pool.SaveSlot` | grava se mudou |
| `FreePlayerPoolSlot` | `Pool.Free` | grava se mudou e esvazia |
| `SavePlayerPoolSlots` | `Pool.SaveSlots` | grava os personagens que saíram há 15 minutos |
| `ExitPlayerPool` | `Pool.Exit` | fim do jogo: espera, entrega cartas, grava e esvazia tudo |

### Quirks preservados
| Quirk | Onde |
|---|---|
| Com o slot travado por outra thread, `Assign` com `dontWait` devolve **o slot sem travar**, e o segura (`Sticky + 1`); `Attach` com `dontWait` devolve NULL | `AssignPlayerPoolSlot`, `AttachPlayerPoolSlot` |
| Sem `dontWait`, a espera é `DelayThread(0, 100)` em laço, mesmo se a própria thread travou o slot | idem |
| Um personagem novo toma o 1º slot vazio; sem nenhum, o 1º com `Sticky == 0`, limpo e destravado; sem nenhum, o 1º com `Sticky == 0` e destravado (gravando antes); sem nenhum, "Kein Slot mehr frei" | `AssignPlayerPoolSlot` |
| `Sticky` negativo bloqueia o reaproveitamento (`!= 0`), mas não `Free` (`> 0`) nem `SaveSlots` (`> 0`) | idem |
| "Spieler … loggt sich zum ersten Mal ein" vai para o log `game` quando o `.usr` não existe | `AssignPlayerPoolSlot` |
| `SaveSlots` só grava quem saiu há pelo menos 900 s (`LastLogoutTime <= time() − 900`) | `SavePlayerPoolSlots` |
| `Exit` espera com `DelayThread(1, 0)`, avisando "Warte auf Freigabe von Slot %d" (o índice, não o ID); para cada `Sticky`, espera 1 s, trava, entrega as cartas (`SendMails`), solta e destrava; depois grava e esvazia. O "Gebe Slot von Spieler %ld frei" depois do `Free` sai com ID 0 | `ExitPlayerPool` |
| Os IDs saem com `%ld`: acima de 2³¹ ficam negativos | todas |
| `Free` não zera os ponteiros do inventário e dos depots; ninguém lê um slot sem personagem, então o Go zera | `FreePlayerPoolSlot` |

### Não se aplica
- **Ponteiros NULL:** `AssignPlayerPoolSlot` com `LoadPlayerData` falhando só acontece com `CharacterID == 0`, que já foi recusado; o ramo existe no Go, mas não é alcançável.
- **Concorrência real:** no L2 o semáforo é anulado e a "outra thread" é um roteiro de escritas em `DelayThread`; o Go usa um mutex de verdade.

## 2. Fatia 1: índice de nomes

### Responsabilidade
`GetCharacterID("bubble")` acha o personagem sem diferenciar maiúsculas. O índice é carregado no início do jogo com todos os personagens do banco (`InitPlayerIndex`).

### Estrutura
Uma árvore de prefixos com raiz fixa (`PlayerIndexHead`):
- **Nó interno:** 27 filhos. A letra na profundidade *k* escolhe o filho: `A`–`Z`/`a`–`z` dão 1–26, e qualquer outra coisa ou o fim do nome dá 0 (`GetPlayerIndexEntryNumber`).
- **Folha:** até **10** entradas (nome com 30 bytes e ID).
- **Folha cheia:** vira um nó interno; as entradas descem um nível (na ordem), e o nome novo entra depois.

### Quirks preservados
| Quirk | Onde |
|---|---|
| A busca na folha compara sem maiúsculas (`stricmp`), mas a inserção só ignora o nome **idêntico** (`strcmp`): "Bubble" e "BUBBLE" entram os dois, e a busca acha o primeiro da folha | `InsertPlayerIndex`, `SearchPlayerIndex` |
| `GetCharacterName` devolve o nome como está no índice; sem ele, registra "Spieler existiert nicht" e devolve "Unknown" | `GetCharacterName` |
| O banco devolve até 10.000 personagens por vez; uma página cheia pede a próxima a partir do último ID + 1, mesmo que venha vazia ("0 Spielernamen geladen.") | `InitPlayerIndex` |
| Uma falha no meio mantém o que já entrou | `InitPlayerIndex` |
| Sem conexão, a conexão vaza | `InitPlayerIndex` |

### Não reproduzido
- **11 nomes com a mesma sequência de filhos** (diferindo só em maiúsculas ou fora das letras): a folha se divide sem fim e a pilha estoura. O Go faz o mesmo; o gerador do teste evita esse caso.
- **Nome NULL:** não existe em Go.

## 3. Fatia 1: depots e vocações

### `LoadDepot(data, nr, con)` e `SaveDepot(data, nr, con)` → `player.Depots`
O depot de cada cidade (0–8) fica em `TPlayerData` no formato binário de `world.Store.LoadObjects`.
- **Load:** cria em `con` (o baú aberto) os objetos do depot. Um depot que nunca foi gravado ganha um baú de depot vazio (`Create(con, GetSpecialObject(DEPOT_CHEST), 0)`, de `operate.c`, injetado).
- **Save:** grava o conteúdo de `con` (um buffer de 16 KB que cresce) e marca os dados como mudados.
- **Erros:** dados NULL, container inexistente, objeto que não é container e depot fora de 0–8 registram o motivo e lançam `-1` (`player.ErrDepot`). Um erro de leitura vira "Kann Depot nicht lesen (%s)" e `-1`, e o que já foi criado fica. Os erros de `Create` (`RESULT`) passam direto.

| Quirk | Onde |
|---|---|
| `Dirty` fica ligado mesmo se a gravação falhar; o depot fica NULL, com o tamanho antigo | `SaveDepot` |
| A ordem das checagens: dados, existência, container, número | ambos |

### `GetProfessionName(buf, prof, article, capital)` → `player.ProfessionName`
Nomes 0–4 (None, Knight, Paladin, Sorcerer, Druid) e 11–14 (Elite Knight, Royal Paladin, Master Sorcerer, Elder Druid). Com artigo, "an " para 11 e 14, "a " para o resto (inclusive o desconhecido). Sem `capital`, o texto inteiro vai para minúsculas. Desconhecido: "GetProfessionName: Unbekannter Beruf %d." e "None".

## 4. Dependências
- **Chama:** `LoadPlayerData`, `SavePlayerData`, `PlayerDataExists` (dbfuncs.c); `LoadObjects`, `SaveObjects`, `GetFirstContainerObject` (map.c); `GetSpecialObject` (objects.c); `Create` (operate.c, injetado); `SendMails` (mail.c, injetado); `DelayThread`, `Semaphore` (threads.c); `TQueryManagerConnection::loadPlayers` (query.c, porta).
- **É chamado por:** login e logout (communication.c, reader.c), as casas (`houses.c`, fatias 3–4) e o `TPlayer`.

## 5. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CRP-1 | **Pool:** 50 mundos com 80 operações aleatórias cada (4.080 no total) (`Assign`, `Attach` dos dois tipos, `Sticky`, `Release`, `Free`, `SaveSlot`, `Get`, `SaveSlots`, `Init`, mudanças de `Dirty` e de logout), em cinco tipos de mundo: esparso, cheio com slot limpo, cheio só com slots mudados, cheio sem slot livre. Slots travados pela própria thread e por outra, `Sticky` negativo, `.usr` existentes, com erro e ausentes. A "outra thread" é um roteiro de `DelayThread` que solta o slot depois de 0–2 esperas. `Exit` em todo mundo esparso (cheio, o original passa do limite de instruções do emulador). Compara o slot devolvido, os logs, os prints, o log `game`, as chamadas (`DelayThread`, `SendMails`), os `.usr` gravados e os slots que mudaram (controle e dados); no fim, todos os slots | L2 | pass |
| CRP-2 | **Índice:** 400 bancos de 0 a 13.000 nomes (página cheia exata e duas páginas), com prefixos em comum, variações de maiúsculas e caracteres fora das letras; falha de conexão e de consulta. Compara as consultas ao banco, os logs e, em 150 buscas por banco (nomes, maiúsculas, prefixos, ausentes), `GetCharacterID`, `PlayerExists` e `GetCharacterName` | L2 | pass |
| CRP-3 | **Vocações:** todas de −3 a 17, com e sem artigo e maiúsculas | L2 | pass |
| CRP-4 | **Depots:** 100 mundos com 50 operações: caixas com objetos aninhados e moedas gravadas e recarregadas noutra caixa, baús de depot, depots NULL e truncados, `Create` falhando, cada erro de argumento. Compara a exceção, os logs, as chamadas a `Create`, os depots e o `Dirty` da `TPlayerData` e o estado inteiro do mapa de objetos | L2 | pass |
| Cobertura | 98,2% do código novo sob o L2 completo. Faltam três ramos inalcançáveis numa thread só: `LoadPlayerData` falhando em `Assign` (só falha sem personagem), a falha de `SaveObjects` em `SaveDepot` (o buffer dinâmico não falha) e `SaveSlots` sem conseguir travar o slot (outra thread o travou entre a checagem e o `Attach`) | L2 | pass |
| Mutação | 41 mutações (pool, índice, vocações, `InitIndex`, depots). **38 de 38 não equivalentes detectadas**; 9 só depois de reforçar o gerador (pids variados para a outra thread, logout exatamente no limite de 900 s, `Init` em todo 3º mundo, nome vazio, não-container não cumulativo, caixa vazia e depot de 1 byte). Equivalentes: `break` no lugar de `return` no fim de `InitIndex`, zerar o depot antes de gravar e a duplicata comparada sem maiúsculas (a busca acha a mesma entrada) | L2 | pass |
