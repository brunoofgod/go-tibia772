# Módulo original: `crplayer.c` (jogadores)

- **Status da spec:** completa. O módulo tem o `TPlayer` (a criatura do jogador, com conexão, trocas, vocação, VIPs e ataques) e, por baixo dele, os dados persistentes. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Pool, índice e depots** | `InitPlayerPool`, `SavePlayerPoolSlot`, `FreePlayerPoolSlot`, `GetPlayerPoolSlot`, `AssignPlayerPoolSlot`, `AttachPlayerPoolSlot` (×2), `IncreasePlayerPoolSlotSticky`, `DecreasePlayerPoolSlotSticky` (×2), `ReleasePlayerPoolSlot`, `SavePlayerPoolSlots`, `ExitPlayerPool`; `GetPlayerIndexEntryNumber`, `InsertPlayerIndex`, `SearchPlayerIndex`, `InitPlayerIndex`, `PlayerExists`, `GetCharacterID`, `GetCharacterName`; `LoadDepot`, `SaveDepot`; `GetProfessionName` | **feita** (2026-11-25) |
| **2. Lista de jogadores** | `GetNumberOfPlayers`, `GetPlayer` (×2), `IsPlayerOnline`, `IdentifyPlayer`, `LogoutAllPlayers`, `CloseProcessedRequests`, `NotifyBuddies`, `CreatePlayerList`, `PrintPlayerPositions`, `SendExistingRequests` | **feita** (2026-11-25) |
| **3a. Estado do `TPlayer`** | vocação e promoção (`ClearProfession`, `GetRealProfession`, `GetEffectiveProfession`, `GetActiveProfession`, `GetActivePromotion`), magias (`SpellKnown`, `LearnSpell`), quests (`GetQuestValue`, `SetQuestValue`), `CheckOutfit`, janelas (`SetOpenContainer`, `GetOpenContainer`), party (`GetPartyLeader`, `JoinParty`, `LeaveParty`, `GetPartyMark`), fala (`RecordTalk`, `RecordMessage`, `CheckForMuting`), ataques (`IsAttacker`, `IsAggressor`, `IsAttackJustified`, `GetPlayerkillingMark`, `CheckPlayerkilling`), `AttackStimulus`, `DamageStimulus`, `StartCoordinates` | **feita** (2026-11-27) |
| **3b. Dados e skills** | `LoadData`, `SaveData`, `CheckState`, `SetProfession` | **feita** (2026-11-27) |
| **3c. VIPs e ataques** | `AddBuddy`, `RemoveBuddy`, `SendBuddies`, `RecordAttack`, `RecordMurder`, `ClearAttacker`, `ClearPlayerkillingMarks`, `CloseAllContainers` | **feita** (2026-11-27) |
| **3d. Inventário e trocas** | `LoadInventory`, `SaveInventory`, `InspectTrade`, `AcceptTrade`, `RejectTrade`, `Regenerate` | **feita** (2026-11-28) |
| **3e. Ciclo de vida** | `SetInList`, `DelInList`, `ClearConnection`, `IdleStimulus`, `MovePossible`, `TakeOver`, `Death` | **feita** (2026-11-28) |
| **3f. Login e logout** | construtor e destrutor do `TPlayer`, `InitPlayer`, `ExitPlayer` | **feita** (2026-11-28) |

- **Destinos Go:**
  - [`internal/game/domain/player`](../../internal/game/domain/player): `Pool` (o pool de slots), `Index` (o índice de nomes), `Depots`, `ProfessionName` `List` (a lista de jogadores no jogo, com `Online`, a parte do `TPlayer` que ela usa) e `Player` (o `TPlayer`, com o `Env` do que ele pede ao resto do jogo);
  - [`internal/game/application/players`](../../internal/game/application/players): `InitIndex`, que carrega o índice do banco, e `Module` (`InitPlayer` e `ExitPlayer`);
  - [`internal/game/application/port`](../../internal/game/application/port): `PlayerDirectory`/`PlayerQuery` (o banco de personagens do QueryManager);
  - [`internal/game/interfaces/persistence/characterfile`](../../internal/game/interfaces/persistence/characterfile): `Storage`, os arquivos `.usr` para o pool.
- **Prova:** [`test/differential/playerpool_test.go`](../../test/differential/playerpool_test.go) (pool, índice, vocações) e [`test/differential/depot_test.go`](../../test/differential/depot_test.go); a lista em [`test/differential/playerlist_test.go`](../../test/differential/playerlist_test.go); o `TPlayer` em [`test/differential/tplayer_test.go`](../../test/differential/tplayer_test.go) (o login e o logout em [`tplayer_login_test.go`](../../test/differential/tplayer_login_test.go)); `InitPlayer` e `ExitPlayer` em [`playermodule_test.go`](../../test/differential/playermodule_test.go).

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

## 4. Fatia 2: lista de jogadores

### Responsabilidade
`PlayerList` (um `vector<TPlayer*>`) tem os jogadores no jogo, de 0 a `FirstFreePlayer − 1`; o `TPlayer` entra e sai dela em `SetInList`/`DelInList` (fatia 3). `PlayerMutex` só protege a consulta de outra thread (`IsPlayerOnline`). No Go, `player.List` guarda `Players` (o tamanho é `FirstFreePlayer`) e cada jogador é um `player.Online`: ID, nome, vocação, skills (o nível), posição, conexão, `PlayerData` e o pedido de ajuda (`Request`, `RequestTimestamp`, `RequestProcessingGamemaster`). As dependências ficam em interfaces: `Rights` (`CheckRight`, info.c), `Sender` (`SendCloseRequest`, `SendBuddyData`, `SendBuddyStatus`, `SendTalk`, sending.c), `Creatures` (`GetCreature`, crmain.c), `DynamicStrings` (`GetDynamicString`) e `ListOrder` (`PlayerlistOrder`, writer.c).

### Funções
| Original | Go | O que faz |
|---|---|---|
| `GetNumberOfPlayers` | `List.Count` | `FirstFreePlayer` |
| `GetPlayer(char*)` | `List.ByName` | o primeiro com o nome, sem diferença de maiúsculas (`stricmp`) |
| `GetPlayer(unsigned long)` | `List.ByID` | `GetCreature`; uma criatura que não é jogador é erro e dá NULL |
| `IsPlayerOnline` | `List.IsOnline` | `GetPlayer(char*)` com `PlayerMutex` |
| `IdentifyPlayer(name, exact, ignoreGM, &player)` | `List.Identify` | o nome exato ganha na hora; sem `exact` e com o nome terminado em `~` (que é tirado do buffer), conta os que começam com o nome (com `ignoreGM`, sem os `NO_STATISTICS`): 0 com um, −1 com nenhum, −2 com mais de um (o jogador é o último); nome NULL ou vazio é erro e −1 |
| `LogoutAllPlayers` | `List.LogoutAll` | `print(1, ...)` e `delete` de cada um (o destrutor o tira da lista; uma entrada NULL é erro e é pulada) |
| `CloseProcessedRequests(gm)` | `List.CloseProcessedRequests` | fecha (`SendCloseRequest`) os pedidos que `gm` atendia |
| `NotifyBuddies(id, name, online)` | `List.NotifyBuddies` | a cada jogador com conexão e `PlayerData` que tem `id` na lista VIP: `SendBuddyStatus` se o nome guardado é o mesmo (`strcmp`), senão `SendBuddyData` e o nome novo é guardado; um `NO_STATISTICS` só é visto por quem tem `READ_GAMEMASTER_CHANNEL` |
| `CreatePlayerList(online)` | `List.CreateList` | `PlayerlistOrder` com nome, nível e vocação de quem não é `NO_STATISTICS` (sem conta premium, a vocação perde a promoção: acima de 9, menos 10); com `online`, `Log("load", "%ld %d")` com `time()` e o total; sem `online`, n é −1 |
| `PrintPlayerPositions` | `List.PrintPositions` | `Log("players", "[x,y,z] nível vocação")` de cada um |
| `SendExistingRequests(conn)` | `List.SendExistingRequests` | os pedidos abertos sem gamemaster, do mais antigo ao mais novo, por `SendTalk(conn, 0, nome, 6, texto, RoundNr − RequestTimestamp)` |

### Quirks preservados
| Quirk | Onde |
|---|---|
| Sem `exact`, só um nome terminado em `~` procura pelo começo; os outros são exatos | `IdentifyPlayer` |
| O `~` é tirado no buffer de quem chamou | `IdentifyPlayer` |
| Um nome exato depois de outros pelo começo ainda ganha (0), e o jogador do resultado −2 é o último achado | `IdentifyPlayer` |
| A vocação mostrada sem conta premium perde a promoção (11–14 viram 1–4; 10 vira 0) | `CreatePlayerList`, `PrintPlayerPositions` |
| Sem `online`, `PlayerlistOrder` recebe n −1 e listas não preenchidas (o original as aloca e não libera) | `CreatePlayerList` |
| `NotifyBuddies` não confere entradas NULL da lista; `LogoutAllPlayers`, `CloseProcessedRequests` e `SendExistingRequests` dão erro e pulam | lista |
| A ordenação dos pedidos é por trocas (instável nos empates) | `SendExistingRequests` |
| O nome novo é copiado na lista VIP sem limite de tamanho (`strcpy`) | `NotifyBuddies` |

### Emulador
- `_GLOBAL__I_PlayerList` constrói o vetor e o semáforo; os jogadores falsos entram pelo `operator()` do próprio vetor e por `FirstFreePlayer`.
- O `delete` de `LogoutAllPlayers` vai a uma vtable falsa cujo destrutor é o `TPlayer::DelInList` do original (que chama `NotifyBuddies` e tira o jogador da lista); o lado Go faz o mesmo.
- Stubs novos: `SendCloseRequest`, `SendBuddyData`, `SendBuddyStatus`, `SendTalk` (texto e número), `PlayerlistOrder` (lê os nomes de 30 bytes e os números) e `GetDynamicString` (os textos de `QMData`). Os textos vão ao stub em Unicode e voltam a Latin-1.

## 5. Fatia 3a: estado do `TPlayer`

### Responsabilidade
`player.Player` é o `TPlayer` (3.560 bytes): por enquanto, os campos de `TCreature` que estas funções leem (ID, nome, vocação, sexo, morto, as roupas, o ponto de partida) e os do `TPlayer` (o `PlayerData`, as magias, as quests, as 16 janelas, os jogadores atacados agora e antes do último logout, a party, o buffer de fala, o silêncio e os 20 destinatários recentes). O que ele pede ao resto do jogo fica em `player.Env`: `RoundNr`, `ServerMilliseconds`, `time()`, `WorldType`, `CheckRight`, o `GetPlayer` de dentro, `IsInvitedToParty` (operate.c), `IncrementNewbiesOnline` (shm.c), `TCombat::CheckCombatValues`, `TCreature::BlockLogout`, `GetStartPosition` e o mapa.

### Funções
| Original | Go | O que faz |
|---|---|---|
| `ClearProfession` | `Player.ClearProfession` | sem vocação: `CheckCombatValues` e mais um novato no jogo |
| `GetRealProfession` / `GetEffectiveProfession` | `RealProfession` / `EffectiveProfession` | a vocação com e sem a promoção (acima de 9, menos 10) |
| `GetActiveProfession` / `GetActivePromotion` | `ActiveProfession` / `ActivePromotion` | a promoção só vale com `PREMIUM_ACCOUNT` |
| `SpellKnown` / `LearnSpell` | `SpellKnown` / `LearnSpell` | as 256 magias; aprender a que já conhece é erro |
| `GetQuestValue` / `SetQuestValue` | `QuestValue` / `SetQuestValue` | as 500 variáveis, com `print(3, …)` |
| `CheckOutfit` | `CheckOutfit` | com `GAMEMASTER_OUTFIT`, a roupa 75; senão, uma de 128–134 (masculino) ou 136–142, com as cores 78/69/58/76; se mudou, a atual vira a original |
| `AttackStimulus` / `DamageStimulus` | `AttackStimulus` / `DamageStimulus` | vivo: `BlockLogout(60, false)` |
| `SetOpenContainer` / `GetOpenContainer` | `SetOpenContainer` / `OpenContainer` | as 16 janelas; só NONE ou um `CONTAINER` que existe |
| `GetPartyLeader(former)` | `PartyLeaderOf` | o líder; quem saiu ainda conta por 5 rodadas com `former` |
| `JoinParty` / `LeaveParty` | `JoinParty` / `LeaveParty` | entrar zera a saída; sair guarda a rodada (o líder fica) |
| `GetPartyMark(observer)` | `PartyMark` | 4 líder do observador, 3 mesma party, 2 convidou o observador líder, 1 foi convidado pelo observador sendo líder, 0 nada |
| `RecordTalk` | `RecordTalk` | cada fala enche 2,5 s do buffer; com mais de 7,5 s à frente, silêncio de 5·n² rodadas |
| `RecordMessage(addressee)` | `RecordMessage` | 20 destinatários nos últimos 600 s (o último lugar livre é usado); lista cheia silencia |
| `CheckForMuting` | `CheckForMuting` | as rodadas de silêncio que faltam |
| `IsAttacker` / `IsAggressor` | `IsAttacker` / `IsAggressor` | as listas de agora e, com `former`, as de antes do logout por 5 rodadas |
| `IsAttackJustified(victim)` | `IsAttackJustified` | justificado num mundo sem punição (`WorldType` 2), contra um assassino ou agressor, na mesma party ou contra quem o atacou; vítima que não existe também |
| `GetPlayerkillingMark(observer)` | `PlayerkillingMark` | num mundo normal: 4 assassino, 3 agressor, 2 mesma party, 1 atacou o observador |
| `CheckPlayerkilling` | `CheckPlayerkilling` | as mortes injustificadas de 1, 7 e 30 dias: 2 (mais de 5, 9 ou 19), 1 (mais de 2, 4 ou 9) |
| `StartCoordinates` | `StartCoordinates` | o ponto de partida de novato |

### Quirks preservados
| Quirk | Onde |
|---|---|
| O erro de janela inválida imprime o que estiver na pilha (não a janela); o teste não passa janelas inválidas | `SetOpenContainer`, `GetOpenContainer` |
| Só um `CONTAINER` abre numa janela, não um `CHEST` | `SetOpenContainer` |
| `CheckOutfit` com a roupa já válida não copia para a atual | `CheckOutfit` |
| `RecordMessage` usa o último lugar livre (vazio ou de mais de 600 s), não o primeiro | `RecordMessage` |
| `RecordTalk` com o buffer abaixo de 7.500 ms dá a volta (sem sinal) e silencia | `RecordTalk` |
| `GetPlayerkillingMark` olha só o `Aggressor` de agora e a party sem a saída recente; `IsAttackJustified` olha os dois com as 5 rodadas | ataques |
| Uma vítima que não existe torna o ataque justificado (com o erro) | `IsAttackJustified` |

### Emulador
- Os jogadores falsos têm o layout do `TPlayer`; `AttackedPlayers` e `FormerAttackedPlayers` são construídos e preenchidos pelo `vector<unsigned long>` do original.
- Stubs novos: `TCreature::BlockLogout`, `IsInvitedToParty` (os pares de `QMData({"Invited": …})`), `IncrementNewbiesOnline` e `print` (registra o nível e o texto, para conferir o nível).

## 6. Fatia 3b: dados e skills

### Responsabilidade
O `Player` ganha os skills (`Skills`, um `skill.Base` de 25), a raça, a direção, a posição, os tempos mais cedo (grito, canal de trocas, magia, multiuso, zona de proteção), a conexão e o último estado mandado. Ele é o dono dos seus skills por `Player.Owner()`, um adaptador para `skill.Owner` (os métodos do `TCreature` colidiriam com os campos): `CheckState` vem daqui, e os envios, os anúncios, o dano e o resto vão para o `Env`.

### Funções
| Original | Go | O que faz |
|---|---|---|
| `CheckState` | `Player.CheckState` | com conexão, os ícones: envenenado, queimando, eletrificado (temporizador ≥ 1), bêbado (temporizador ligado com valor 0), escudo de mana (temporizador ou valor), lento ou rápido (o bônus mágico da velocidade), em luta (`EarliestProtectionZoneRound` à frente); manda `SendPlayerState` se mudou |
| `SetProfession(prof)` | `Player.SetProfession` | um novato ganha a vocação 1–4: as curvas (`ChangeSkill`) de espada, machado, clava, punho, distância, escudo e magia e o crescimento de vida, capacidade e mana por nível; com 10, a promoção: a alma vai até 200 e o temporizador dela é refeito em ciclos de 15 |
| `LoadData` | `Player.LoadData` | raça (e `SetSkills` dela), roupas, ponto de partida e posição (os de novato, ou os gravados se o x não é 0), direção 2, vocação, magias, quests, os skills gravados (`TSkill::Load`, menos os `SkillUnset`) e os tempos de fala |
| `SaveData` | `Player.SaveData` | o caminho de volta; um skill que não existe vira `SkillUnset` (só o `Minimum`) |

### Vocações
| Vocação | Espada, machado, clava | Punho | Distância | Escudo | Magia | Vida, capacidade, mana por nível |
|---|---|---|---|---|---|---|
| 1 | 1100/50 | 1100/50 | 1400/30 | 1100/100 | 3000/1600 | 15, 25, 5 |
| 2 | 1200/50 | 1200/50 | 1100/30 | 1100/100 | 1400/1600 | 10, 20, 15 |
| 3 | 2000/50 | 1500/50 | 2000/30 | 1500/100 | 1100/1600 | 5, 10, 30 |
| 4 | 1800/50 | 1500/50 | 1800/30 | 1500/100 | 1100/1600 | 5, 10, 30 |

### Quirks preservados
| Quirk | Onde |
|---|---|
| "Bêbado" é o temporizador ligado com o valor 0 | `CheckState` |
| A promoção não confere se a vocação é válida (só 0 e acima de 9) | `SetProfession` |
| O ponto de partida e a posição gravados só valem se o x não é 0 (o y e o z não contam) | `LoadData` |
| `SaveData` não grava a raça; os destinatários recentes e as mortes não passam por `LoadData` nem `SaveData` | `LoadData`, `SaveData` |
| Os skills de `SetSkills` e os gravados indexam `Skills` sem conferir NULL | `LoadData` |

### Emulador
- Os jogadores falsos têm um `TSkillBase` nativo com os 25 skills de `NewSkill`, com o jogador como dono; o `TPlayer::CheckState` do original roda (sem stub). Stubs novos: `SendPlayerState` e `DecrementNewbiesOnline`.

## 7. Fatia 3c: VIPs e ataques

O `Env` ganha o `IdentifyPlayer` da lista (portado em `List.Identify`), o índice de nomes (`Index`), a lista de jogadores, `TConnection::KnownCreature`, os envios (`SendCreatureSkull`, `SendBuddyData`, `SendResult`, `SendCloseContainer`) e as ordens ao banco (`AddBuddyOrder`, `RemoveBuddyOrder`, `PunishmentOrder`, writer.c); o `Player` ganha o endereço IP.

| Original | Go | O que faz |
|---|---|---|
| `AddBuddy(name)` | `Player.AddBuddy` | até 100 VIPs com `PREMIUM_ACCOUNT`, 20 sem; acha o personagem no jogo (`IdentifyPlayer` exato, sem gamemasters) ou no índice (sem ele, `SendResult` 26); um repetido é avisado; manda `SendBuddyData` (online só se ele pode ser visto: `NO_STATISTICS` só por quem lê o canal dos gamemasters), `AddBuddyOrder` e guarda |
| `RemoveBuddy(id)` | `Player.RemoveBuddy` | o último vai para o lugar; `RemoveBuddyOrder` |
| `SendBuddies` | `Player.SendBuddies` | cada VIP: no jogo, com o nome de agora e online se pode ser visto; fora, com o nome guardado e offline |
| `RecordAttack(victim)` | `Player.RecordAttack` | num mundo normal, um ataque que não é revide (a vítima não o atacou, nem antes do logout), nem repetido, nem na mesma party entra na lista e mostra a caveira à vítima (se o cliente dela já o conhece); um ataque injustificado torna o jogador agressor (`AnnounceChangedCreature` 5) |
| `RecordMurder(victim)` | `Player.RecordMurder` | uma morte injustificada entra nas 20 mais recentes e é avisada; passando dos limites, a caveira vermelha por 30 dias (anunciada se é nova); com o dobro (`CheckPlayerkilling` 2), `PunishmentOrder` de banimento por `KILLING_EXCESSIVE_UNJUSTIFIED` |
| `ClearAttacker(victim)` | `Player.ClearAttacker` | tira a vítima da lista (o último vai para o lugar) e a caveira do cliente dela |
| `ClearPlayerkillingMarks` | `Player.ClearPlayerkillingMarks` | no logout: os ataques e a agressão viram os "de antes do logout" (com a rodada); as vítimas deixam de ver a caveira; e todos os jogadores tiram este das suas listas |
| `CloseAllContainers` | `Player.CloseAllContainers` | fecha cada janela aberta e avisa o cliente |

### Quirks preservados
| Quirk | Onde |
|---|---|
| O direito de ler o canal dos gamemasters não tira o limite de 20 VIPs (só a conta premium) | `AddBuddy` |
| Um agressor que sai do jogo não tira a caveira das vítimas (a lista é zerada antes do aviso) | `ClearPlayerkillingMarks` |
| A vítima que não existe em `RecordMurder` nunca chega ao erro: `IsAttackJustified` já a dá por justificada | `RecordMurder` |
| As mortes mais antigas saem pela frente; a nova entra na última posição | `RecordMurder` |

### Emulador
- O `PlayerList` e o `PlayerIndex` são os do original (o índice carregado pelo `InitPlayerIndex` com as linhas do banco falso). Stubs novos: `TConnection::KnownCreature` (`QMData({"Known": {"conn:id": n}})`), `SendCreatureSkull`, `PunishmentOrder`, `AddBuddyOrder`, `RemoveBuddyOrder`, `SendResult` e `SendCloseContainer`.

## 8. Fatia 3d: inventário e trocas

O `Env` ganha as consultas de objetos e do corpo (`Objects`, o `objectinfo.Info` de info.c), o que ainda não foi portado de operate.c (`Create`, `Move`, `CheckInventoryPlace`) e de moveuse.c (`UseObjects`), cada um devolvendo o `RESULT` que o original lança, e os envios `SendSetInventory` e `SendCloseTrade`. O `Player` ganha o objeto da criatura no mapa (`Object`) e o estado da troca (`TradeObject`, `TradePartner`, `TradeAccepted`); os skills, `NrFed` (14).

| Original | Go | O que faz |
|---|---|---|
| `LoadInventory(default)` | `Player.LoadInventory` | lê de `PlayerData` cada posição do corpo (1 byte) e os objetos dela (`LoadObjects`), até 0xff, e manda ao cliente as posições ocupadas; sem inventário gravado, um personagem sem vocação e sem `ZERO_CAPACITY` ganha, se `default`, o inicial: arma (5), escudo (6), armadura de homem ou de mulher (4), a mochila (3) e a comida dentro dela (`Create` com valor 1), parando no primeiro `RESULT` |
| `SaveInventory` | `Player.SaveInventory` | apaga o gravado; com a criatura no mapa, grava cada posição ocupada (o número e a lista de objetos) e 0xff; um corpo vazio fica sem inventário |
| `InspectTrade(own, pos)` | `Player.InspectTrade` | o objeto número `pos` da própria oferta ou da do parceiro (se ele também oferece a este), contando cada objeto e tudo dentro dele em profundidade |
| `AcceptTrade` | `Player.AcceptTrade` | marca a aceitação; com as duas, confere cada oferta: alcançável por quem oferece, que se move (`UNMOVE`) e se leva (`TAKE`), o peso que quem recebe aguenta (`ZERO_CAPACITY` nunca, `UNLIMITED_CAPACITY` sempre; senão o inventário mais a oferta, menos a oferta dele se ela está com ele, até a força de carga × 100) e um lugar no corpo dele; acha os dois e fecha a troca (`SendCloseTrade` aos dois) e faz os quatro `Move`: cada oferta para o chão do outro e dali para o lugar achado |
| `RejectTrade` | `Player.RejectTrade` | desfaz a própria oferta; o parceiro que oferecia a este perde a dele, recebe `SendCloseTrade` e "Trade cancelled." |
| `Regenerate` | `Player.Regenerate` | a primeira cama (`BED`) do campo, com texto, com o nome do jogador (sem maiúsculas): o tempo fora (desde `LastLogoutTime`) paga, a cada 15 s e enquanto a comida guardada dá (3 por ponto), 1 de mana e 1/4 de vida, gastando a comida (`SetTimer` do skill 14); a cada 15 min, 1 de alma; e a cama é usada (`UseObjects`) |

### O lugar de uma oferta
Duas passadas pelas posições 1–10 do corpo de quem recebe. Um objeto com `MOVEMENTEVENT` procura primeiro um container e depois uma posição vazia; os outros, o contrário. Uma posição vazia vale se `CheckInventoryPlace` não lança nada (sem contar a oferta de quem recebe). Um container vale se não é a oferta de quem recebe e tem espaço (`CAPACITY`), sem contar essa oferta se ela está nele. Sem lugar, `NOROOM`.

### Quirks preservados
| Quirk | Onde |
|---|---|
| O próprio cliente não recebe o `SendCloseTrade` | `RejectTrade` |
| O peso e a falta de lugar vão a quem recebe; os outros resultados, a quem oferece (sem força de carga, `ERROR`) | `AcceptTrade` |
| O container cheio (`CONTAINERFULL`) e um `CheckInventoryPlace` que lança só passam para a próxima posição | `AcceptTrade` |
| A troca já está fechada quando os `Move` rodam: um que falha só é registrado, e as ofertas ficam onde pararam (no chão do outro) | `AcceptTrade` |
| `InspectTrade` da própria oferta não confere o parceiro | `InspectTrade` |

### Não reproduzido
- A mensagem de uma falha de `SaveObjects` em `SaveInventory`, que o original escreve com um `%s` sem argumento. Não acontece: as posições gravadas existem e o buffer cresce.

### Emulador
- O mundo é o da CRP-7 com cada jogador numa criatura no mapa (às vezes sem ela), os 10 containers do corpo e objetos neles, no chão em volta e em camas. Stubs novos: `CheckInventoryPlace`, `SendSetInventory` e `SendCloseTrade`. `Create`, `Move` e `CheckInventoryPlace` aceitam um resultado por chamada (`QMData({"CreateSeq": […], "MoveSeq": […], "CheckInventoryPlaceSeq": […]})`), e `Create` devolve os objetos de `"CreateRet"`.

## 9. Fatia 3e: ciclo de vida

O `Env` ganha a lista de jogadores para mudar (`PlayerList`, `PlayerMutex`), o `NotifyBuddies` e o `CloseProcessedRequests` dela, as contagens de shm.c, o que ainda não foi portado de `TCreature` (`SetInCrList`, `Death`, as tarefas `ToDoAttack`, `ToDoStart`, `ToDoClear` e `ToDoWait`), de `TCombat` (`StopAttack`, `DistributeExperiencePoints`), da conexão (`EnterGame`, `GetIPAddress`, `Die`), dos canais e dos pedidos (`LeaveAllChannels`, `SendFinishRequest`, `DeleteGamemasterRequest`), `IsInvited` (houses.c), o pool de dados e os envios do começo do jogo. O `Player` ganha a guilda, o título, os direitos, o pedido aberto, o alvo do ataque (`TCombat.AttackDest`), `EarliestProtectionZoneRound`, `LoggingOut` e `LogoutAllowed`.

**Correção da fatia 3b:** o campo 0x29c, que `CheckState` usa para o ícone de luta, é `EarliestLogoutRound` (DWARF), não `EarliestProtectionZoneRound` (0x2a0, o de `MovePossible`). O comportamento não muda, só o nome.

| Original | Go | O que faz |
|---|---|---|
| `SetInList` | `Player.SetInList` | põe a criatura e o jogador nas listas, avisa quem o tem na lista VIP e conta o jogador (e o novato, sem vocação) |
| `DelInList` | `Player.DelInList` | avisa quem o tem na lista VIP; achado na lista, sai (o último vai para o lugar) e é descontado |
| `ClearConnection` | `Player.ClearConnection` | solta a conexão e encerra o pedido aberto: avisa o gamemaster que o atendia (`SendFinishRequest`) ou tira o pedido da fila |
| `IdleStimulus` | `Player.IdleStimulus` | com alvo, volta a atacar (`ToDoAttack`, `ToDoStart`); uma falha limpa as tarefas, vai ao cliente (menos `NOWAY`) e o jogador espera 1 s |
| `MovePossible(x, y, z, execute, jump)` | `Player.MovePossible` | o campo tem chão sem `UNPASS` (num pulo, `JumpPossible`); sem `execute`, também sem `AVOID`; com `execute`, quem lutou há pouco não entra numa zona de proteção vindo de fora (`ENTERPROTECTIONZONE`), e numa casa só entra o convidado ou quem tem `ENTER_HOUSES` (`NOTINVITED`) |
| `TakeOver(conn)` | `Player.TakeOver` | o jogador que ainda está no jogo passa para a conexão nova: tira um `Sticky` do slot (conferindo a trava e o valor), copia dele o nome (que entra no índice), os direitos, o sexo, a guilda, o posto e o título, o IP da conexão; confere a roupa; fecha as janelas, o ataque, os canais, o pedido e a troca (como `RejectTrade`); um gamemaster fecha os pedidos que atendia; e manda o jogo inteiro, o estado e a lista VIP |
| `Death` | `Player.Death` | avisa o cliente e o mata; a criatura morre; num mundo PvP sem punição, divide 1/20 da experiência do nível; perde de cada skill (espada, machado, clava, distância, punhos, escudo, magia, pesca, nível) 10% da experiência (7% promovido com conta premium), menos 1% por bênção (quests 101–105, gastas); `INVULNERABLE` não morre: volta à vida cheia |

### Quirks preservados
| Quirk | Onde |
|---|---|
| O nome do jogador é o do slot do pool, mesmo vazio | `TakeOver` |
| O `Sticky` errado (até 1) e a trava de outra thread só são registrados | `TakeOver` |
| `DelInList` avisa a lista VIP mesmo de quem não estava na lista | `DelInList` |
| A falha do segundo `ToDoStart` (depois da espera) não é tratada: sobe para quem chamou (em Go, o `RESULT` devolvido) | `IdleStimulus` |

### Não reproduzido
- Um `RESULT` 0 lançado em `IdleStimulus` (só limparia as tarefas): os módulos que lançam nunca lançam `NOERROR`.

### Emulador
- O mundo é o da CRP-8 (a lista sem NULL, que `NotifyBuddies` não aceita) com os skills da CRP-7, num mapa com chão, pedras, fogo, zonas de proteção e uma casa, e slots do pool com o nome, os direitos, a guilda, a trava e o `Sticky` sorteados. Stubs novos: `TCreature::SetInCrList`, `Death`, `ToDoAttack` e `ToDoStart` (lançam o próximo de `"ToDoAttackSeq"`, `"ToDoStartSeq"`), `ToDoClear`, `ToDoWait`; `TCombat::StopAttack`, `DistributeExperiencePoints`; `TConnection::EnterGame`, `GetIPAddress` (`"IP": {conexão: texto}`), `Die`; `IsInvited` (`"HouseInvited": ["casa:ID"]`); `IncrementPlayersOnline`, `DecrementPlayersOnline`, `LeaveAllChannels`, `SendFinishRequest`, `DeleteGamemasterRequest`, `SendInitGame`, `SendRights`, `SendFullScreen`, `SendBodyInventory` e `SendAmbiente`. Os testes do `TPlayer` passam a comparar os `Log`.

## 10. Fatia 3f: login e logout

O `Env` ganha o que o construtor e o destrutor pedem de fora: as raças (para `LoadData`), `SendMails`, `TCreature::SetID`, `GetExitPosition`, `TCreature::SetOnMap` (que lança), os dois `GraphicalEffect`, `NotifyChangeInventory`, `SendOutfit`, `localtime`, `LogoutOrder`, `LeaveParty` e o destrutor de `TCreature` (crmain.c, fatia 3b). `IsInvited` passa a receber o tempo (o `MovePossible` dá `INT_MAX`). O `Player` ganha `AccountID`, `Depot`, `ConstructError` e `TutorActivities`.

| Original | Go | O que faz |
|---|---|---|
| `TPlayer::TPlayer(conn, id)` (×2) | `Player.Construct` | a criatura (`TCreature::TCreature`) e os campos do jogador zerados; trava o slot do personagem (`AttachPlayerPoolSlot` esperando; sem ele, o erro e `ConstructError` `ERROR`); as cartas; a conexão, o nome, o ID e o índice; `LoadData`; a conta, o IP, os direitos (com o `Log` da conta premium), o sexo, guilda, posto e título; a marca de assassino vencida some; a roupa; as listas de criaturas e de jogadores, a lista VIP avisada e as contagens; a alma (máximo 200 promovido com conta premium, senão 100; acima de 14, o temporizador refeito em ciclos de 15 ou 120); quem saiu sem vida volta com vida e mana cheias na partida, sem temporizadores nem mudanças e com a roupa original; um gamemaster (`GAMEMASTER_OUTFIT`) que entra pela primeira vez vai ao nível 2; numa cama, `Regenerate`; numa casa sem convite desde o logout (e sem `ENTER_HOUSES`), na saída dela; sem conta premium, a cidade premium vira a de novato ou a da vocação, e quem está na área premium vai para ela; `SetOnMap`; o cliente (o jogo, os direitos, a tela, o efeito 11, o inventário, inicial na primeira vez, o ambiente, o anúncio ou o erro se a criatura não ficou registrada, os skills, o estado, a escolha da roupa na primeira vez sem `GAMEMASTER_OUTFIT`, a lista VIP e a última visita); a hora do login |
| `TPlayer::~TPlayer` (×3) | `Player.Destroy` | o pedido de logout; quem não entrou só sai da lista; de quem entrou, a hora da saída e `SaveData`; morto, o `Log`, o inventário gravado some, quem tem vocação e nível 5 ou menos, ou não tem vida máxima, volta ao começo (roupa, partida, posição, vocação, magias, quests e skills sem valor) e perde tudo, como quem tem a marca de assassino, e `KEEP_INVENTORY` não perde nada; vivo, o `Log`, o efeito 3 e `SaveInventory`; os pedidos atendidos por um gamemaster, o pedido aberto, os canais, a party, as marcas de ataque, a lista; o slot fica `Dirty`, é solto e destravado; e o destrutor de `TCreature` |
| `InitPlayer` | `players.Module.Init` | a lista vazia, o pool vazio, a lista mandada (`CreatePlayerList(true)`) e o índice (`InitPlayerIndex`) |
| `ExitPlayer` | `players.Module.Exit` | `ExitPlayerPool` e a lista mandada vazia (`CreatePlayerList(false)`) |
| `vector<TPlayer*>::operator()` | `Env.PlayerList` (slice) | a lista de jogadores |

### Quirks preservados
| Quirk | Onde |
|---|---|
| `LoseInventory` volta a 1 (o construtor de `TCreature` pôs 2) | `TPlayer` |
| `AddresseesTimes`, `FormerLogoutRound` e `PartyLeavingRound` não são zerados | `TPlayer` |
| Um `RESULT` lançado depois de `SetID` fica em `ConstructError` e o resto do construtor não roda (só `SetOnMap` lança aqui) | `TPlayer` |
| O convite da casa vale desde o último logout | `TPlayer` |
| Sem vida máxima, os dois motivos vão ao log ("wegen MaxHitpoints" e "wegen Level") | `~TPlayer` |
| A última visita sai no `strftime` "%d. %b %Y %X %Z" do locale C | `TPlayer` |

### Não reproduzido
- A `PlayerData` NULL no destrutor de quem entrou: o original já escreveu nela a hora da saída (cairia antes do erro "PlayerData ist NULL").

### Emulador
- O mundo é o da CRP-10 com camas (com o nome de quem vai entrar, outras maiúsculas, nenhum texto), a saída da casa (às vezes nenhuma) e 30 slots livres no pool. Cada login sorteia o slot (às vezes nenhum) com os dados inteiros, a memória do jogador com lixo no que o construtor zera ou deixa, a conexão (às vezes NULL), se `GetCreature` acha o jogador e o `SetOnMap` lançando. Stubs novos: `TCreature::SetOnMap` (lança o próximo de `"SetOnMapSeq"`), `NotifyChangeInventory` e o destrutor de `TCreature` (`_ZN9TCreatureD2Ev`), `SendOutfit`, `LogoutOrder`, `LeaveParty`, `GraphicalEffect(int, int, int, int)` e `GetExitPosition` (`"ExitPosition": {casa: [x, y, z]}`). A libc ganha `strftime` (locale C) e o `tm_zone` de `localtime`. O `SetID` do `Env` do teste vê o `GetCreature` do stub (um ID registrado antes conta como repetido).

## 11. Dependências
- **Chama:** `LoadPlayerData`, `SavePlayerData`, `PlayerDataExists` (dbfuncs.c); `LoadObjects`, `SaveObjects`, `GetFirstContainerObject`, `GetFirstObject`, `GetMapContainer` (map.c); `GetSpecialObject` (objects.c); o corpo, os pesos, as contagens e o acesso (info.c); `Create`, `Move`, `CheckInventoryPlace` (operate.c, injetados); `UseObjects` (moveuse.c, injetado); `SendSetInventory`, `SendCloseTrade` (sending.c, injetados); `SendMails` (mail.c, injetado); `DelayThread`, `Semaphore` (threads.c); `TQueryManagerConnection::loadPlayers` (query.c, porta).
- **É chamado por:** login e logout (communication.c, reader.c), as casas (`houses.c`, fatias 3–4), o `TPlayer` e o início e o fim do jogo (main.c).

## 12. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CRP-1 | **Pool:** 50 mundos com 80 operações aleatórias cada (4.080 no total) (`Assign`, `Attach` dos dois tipos, `Sticky`, `Release`, `Free`, `SaveSlot`, `Get`, `SaveSlots`, `Init`, mudanças de `Dirty` e de logout), em cinco tipos de mundo: esparso, cheio com slot limpo, cheio só com slots mudados, cheio sem slot livre. Slots travados pela própria thread e por outra, `Sticky` negativo, `.usr` existentes, com erro e ausentes. A "outra thread" é um roteiro de `DelayThread` que solta o slot depois de 0–2 esperas. `Exit` em todo mundo esparso (cheio, o original passa do limite de instruções do emulador). Compara o slot devolvido, os logs, os prints, o log `game`, as chamadas (`DelayThread`, `SendMails`), os `.usr` gravados e os slots que mudaram (controle e dados); no fim, todos os slots | L2 | pass |
| CRP-2 | **Índice:** 400 bancos de 0 a 13.000 nomes (página cheia exata e duas páginas), com prefixos em comum, variações de maiúsculas e caracteres fora das letras; falha de conexão e de consulta. Compara as consultas ao banco, os logs e, em 150 buscas por banco (nomes, maiúsculas, prefixos, ausentes), `GetCharacterID`, `PlayerExists` e `GetCharacterName` | L2 | pass |
| CRP-3 | **Vocações:** todas de −3 a 17, com e sem artigo e maiúsculas | L2 | pass |
| CRP-4 | **Depots:** 100 mundos com 50 operações: caixas com objetos aninhados e moedas gravadas e recarregadas noutra caixa, baús de depot, depots NULL e truncados, `Create` falhando, cada erro de argumento. Compara a exceção, os logs, as chamadas a `Create`, os depots e o `Dirty` da `TPlayerData` e o estado inteiro do mapa de objetos | L2 | pass |
| CRP-5 | **Lista de jogadores:** 400 mundos com até 40 operações (até 9 jogadores, nomes com maiúsculas, prefixos e Latin-1 em comum; um em cada seis mundos com entradas NULL), com conexão ou não, `PlayerData` ou não, listas VIP com IDs de quem está e de quem não está no jogo e nomes iguais ou não, direitos `PREMIUM_ACCOUNT`, `READ_GAMEMASTER_CHANNEL` e `NO_STATISTICS` sorteados, pedidos abertos, atendidos e com empates de tempo, e `RoundNr` qualquer. Cada uma das 11 funções, com `IdentifyPlayer` no buffer do emulador (`~`, NULL, vazio) e `LogoutAllPlayers` no fim do mundo. Compara o retorno, o jogador devolvido, o nome no buffer, a lista, os pedidos, os nomes VIP, as chamadas (`CheckRight` e os envios, na ordem), os erros, os `print` e os `Log`. Cobertura de `list.go`: 100% | L2 | pass |
| CRP-6 | **`TPlayer`:** 60 mundos com 300 operações (18.000), em 3 pedaços paralelos, com 2 a 5 jogadores (vocações de 0 a 14, sexo, mortos ou não, roupas dentro e fora das faixas, magias, quests e janelas sorteadas, listas de ataque de agora e de antes do logout, parties com e sem saída, buffer de fala, silêncios e destinatários, assassinos e mortes em volta dos limites de 1, 7 e 30 dias), monstros e IDs que não existem, os direitos `PREMIUM_ACCOUNT` e `GAMEMASTER_OUTFIT`, convites de party, o tipo de mundo e o tempo andando. As 27 funções, com a rodada e os milissegundos postos nos limites (as 5 rodadas da party e do logout, o fim do buffer e −7.500, os 600 s das mensagens). Compara o retorno, os campos do jogador na memória, as chamadas (`CheckRight`, `BlockLogout`, `IsInvitedToParty`, `CheckCombatValues`, `IncrementNewbiesOnline` e `print` com o nível) e os erros. Cobertura de `tplayer.go`: 100%, menos os erros de janela inválida | L2 | pass |
| Mutação (fatia 3a) | 84 mutações: o direito de roupa, cada condição e efeito de vocação e promoção, as faixas e os erros de magias e quests, o nível e o texto do `print`, as roupas, faixas e cores de `CheckOutfit`, os estímulos, o `CONTAINER` e a gravação das janelas, as 5 rodadas da party, entrar e sair, cada marca de party e os convites, o silêncio (5·n²), os limites do buffer de fala e dos 600 s, o lugar livre, cada condição de `IsAttacker`, `IsAggressor`, `IsAttackJustified` e `GetPlayerkillingMark`, os limites de dias e de contagem de `CheckPlayerkilling` e o ponto de partida. **84 de 84 detectadas**, doze depois de reforçar o gerador (as vocações 9 e 10, os limites de rodada e de tempo, as mortes perto de cada limite e o `print` com o nível) | L2 | pass |
| CRP-7 | **Dados e skills:** 40 mundos com 150 operações (6.000), em 4 pedaços, sobre o mundo da CRP-6 com os skills nativos (às vezes sem os skills 23 e 24): `LoadData` de dados sorteados (raças com e sem skills, inválidas, skills `SkillUnset`, temporizadores, a alma longa, o ponto de partida e a posição com o x ou o y zerado), `SaveData` (e os dois sem `PlayerData`), `SetTimer` de veneno, fogo, energia, bebida, escudo, velocidade, alma e luz, `SetMDAct` da velocidade, `CheckState` com a zona de proteção nos limites, `SetProfession` de 0 a 11 e 255 com a vocação antes e a alma perto de 15, e os tempos mudando. Compara as chamadas (inclusive as dos skills), os erros, o jogador, os 25 skills e a lista de temporizadores, e a `TPlayerData` gravada. Cobertura das quatro funções: 100% | L2 | pass |
| Mutação (fatia 3b) | 70 mutações: a conexão, cada ícone de `CheckState` e os seus limites, o envio e o estado guardado, a promoção (as duas condições, o +10, o `CheckCombatValues`, a alma 200, o limite 14 e o temporizador refeito), a vocação já dada, os valores de cada vocação, cada `ChangeSkill` e cada crescimento, o `DecrementNewbiesOnline`, e cada campo de `LoadData` e de `SaveData` (raça, roupas, partida, posição, direção, `SetSkills`, vocação, magias, quests, `SkillUnset`, a ordem do `Load` e do `Save`, os tempos). **68 de 68 não equivalentes detectadas**, quatro depois de reforçar o gerador (a vocação 10 promovida, a alma em 15, o ponto de partida com um eixo zerado, os tempos mudando antes de gravar). Equivalentes: a clava com a curva do machado e a magia com o Delta 1600 (iguais em todas as vocações) | L2 | pass |
| CRP-8 | **VIPs e ataques:** 60 mundos com 200 operações (12.000), em 3 pedaços, sobre o mundo da CRP-6 com a lista de jogadores (às vezes com NULL) e o índice do original, conexões, IPs, o que cada cliente já conhece e listas VIP de 0 a 100 (com personagens no jogo, fora dele e monstros). `AddBuddy` de quem está no jogo, no índice, desconhecido e NULL; `RemoveBuddy`; `SendBuddies`; `RecordAttack`, `RecordMurder` e `ClearAttacker` contra vítimas das listas e outras; `ClearPlayerkillingMarks`; `CloseAllContainers`; as três da lista VIP sem `PlayerData`; e o tempo, o tipo de mundo e os direitos mudando. Compara as chamadas, os erros, o jogador e, de todos, as listas de ataque (agora e antes do logout), a agressão, as mortes, a caveira vermelha e a lista VIP. Cobertura das oito funções: 100%, menos o erro inalcançável de `RecordMurder` | L2 | pass |
| Mutação (fatia 3c) | 67 mutações: os limites de 100 e 20 VIPs, as mensagens e o resultado, cada direito conferido em `AddBuddy`, o jogador achado no jogo e o nome dele, o ID e o nome do índice, o repetido, o "online" (cada condição), a ordem ao banco e o nome guardado; a troca pelo último e a ordem em `RemoveBuddy`; o gamemaster, o offline, o nome de agora e o erro de `GetPlayer` em `SendBuddies`; a caveira (conhecida, com conexão, o ID); em `RecordAttack` o tipo de mundo, os dois `IsAttacker`, a party (os dois lados), a lista, o aviso, a justificativa e a agressão; em `RecordMurder` o tipo de mundo, o próprio jogador, o deslocamento das mortes, a nova, a mensagem, o limite, os 30 dias, o anúncio, a punição (o limite, o motivo, a ação, o IP); a busca, a troca e o aviso de `ClearAttacker`; a rodada, a cópia, a agressão de antes, o zerar da lista, o anúncio e a limpeza dos outros em `ClearPlayerkillingMarks`; e cada passo de `CloseAllContainers`. **66 de 66 não equivalentes detectadas**, duas depois de reforçar o gerador (nomes com outras maiúsculas e ataques na mesma party logo depois de sair dela). Equivalente: aceitar o jogador com qualquer código não positivo (o `IdentifyPlayer` do `Env` só o devolve com 0) | L2 | pass |
| CRP-9 | **Inventário e trocas:** 60 mundos com 200 operações (12.000), em 3 pedaços, sobre o mundo da CRP-7 com cada jogador numa criatura no mapa (às vezes sem ela), perto uns dos outros, com os 10 containers do corpo (às vezes vazios) e espadas, escudos, roupas, mochilas e bolsas com coisas dentro, maçãs, estátuas e bigornas; o chão em volta com coisas que não se movem ou não se levam; camas com o nome, com outras maiúsculas, com outro nome, sem texto e esteiras sem texto; a força de carga de 0 a 5.000 (às vezes sem o skill), a vida, a mana, a alma e a comida sorteadas; `LastLogoutTime` em volta dos 15 s e dos 15 min; os direitos `ZERO_CAPACITY` e `UNLIMITED_CAPACITY`; e trocas com ofertas do próprio corpo, do chão, de outro, NONE e que não existem, parceiros monstros, desconhecidos e que oferecem a outro. `SaveInventory`; `LoadInventory` de inventários gravados, truncados e vazios, com o inicial (com e sem vocação, `Create` falhando); `InspectTrade` das duas ofertas em várias posições; `AcceptTrade` com `CheckInventoryPlace` e os `Move` falhando; `RejectTrade`; `Regenerate` com `UseObjects` falhando; as seis sem `PlayerData`. Compara as chamadas, os erros (do mapa e do jogador, na ordem), o jogador, os skills e a lista de temporizadores, de todos as trocas e o inventário gravado, e o mapa inteiro. Cobertura das seis funções: 100%, menos a falha inalcançável de `SaveObjects` | L2 | pass |
| Mutação (fatia 3d) | 97 mutações: os direitos de capacidade, as posições do inventário inicial e o fim da lista; em `LoadInventory` cada condição do inicial, o erro do `Create`, o fim, o erro de leitura e o envio de cada posição ocupada; o sexo, a parada no primeiro `RESULT`, o container e o valor da comida; o apagar, a criatura, as posições, o número e o fim em `SaveInventory`; cada condição e a contagem em profundidade de `InspectTrade`; a oferta desfeita, o parceiro, o envio e a mensagem de `RejectTrade`; em `AcceptTrade` cada condição do parceiro, a aceitação, quem recebe o resultado, o fechamento dos dois lados, cada destino e a contagem dos quatro `Move`, o passo e os logs; o acesso (quem e o alcance), `UNMOVE`, `TAKE`, os dois direitos, a força de carga (quem, o erro, o limite exato), o peso (de quem, a oferta, o desconto da oferta de quem recebe), o `MOVEMENTEVENT`, as duas passadas e a ordem, as posições, a posição vazia, o `ignore`, o container (a oferta de quem recebe, o `CONTAINER`, o desconto, o `CAPACITY`) e o `NOROOM`; em `Regenerate` a cama, o texto, o nome sem maiúsculas, o tempo fora, os 15 s, os 3 por ponto, a vida, a mana, a comida gasta, os 15 min, a alma e o erro do `UseObjects`. **92 de 92 não equivalentes detectadas**, quatro depois de reforçar o gerador (posições gravadas sem objetos, mais `Move` falhando, trocas que chegam aos `Move`, a força de carga no peso exato e tempos fora curtos). Equivalentes: `SaveInventory` sem a checagem da criatura (o corpo de uma criatura sem objeto é todo NONE), `InspectTrade` sem a checagem do parceiro 0 e da oferta dele (dão NONE do mesmo jeito), `Regenerate` sem a checagem do texto 0 (o texto vazio não é o nome) e o `extra` do `SetTimer` (a comida não o usa) | L2 | pass |
| CRP-10 | **Ciclo de vida:** 60 mundos com 200 operações (12.000), em 3 pedaços, sobre o mundo da CRP-8 com os skills, num mapa com chão, pedras, fogo, zonas de proteção e uma casa; slots do pool (às vezes nenhum) com nome, direitos, sexo, guilda, posto, título, a trava desta thread, de outra ou nenhuma e `Sticky` de 0 a 7; pedidos abertos (atendidos por jogadores, monstros, desconhecidos ou ninguém), alvos de ataque, a rodada da zona de proteção, `LoggingOut` e `LogoutAllowed`, os direitos `INVULNERABLE`, `PREMIUM_ACCOUNT`, `READ_GAMEMASTER_CHANNEL`, `ENTER_HOUSES` e `NO_STATISTICS`, convites da casa, bênçãos e a experiência de cada skill, o tipo de mundo e trocas abertas. `SetInList` (às vezes de quem já está), `DelInList` (às vezes de quem não está), `ClearConnection`, `IdleStimulus` com `ToDoAttack` e `ToDoStart` falhando (`NOWAY` e outros), `MovePossible` a pé e num pulo, com e sem `execute`, `TakeOver` com conexões e IPs novos e `Death`. Compara as chamadas, os erros, os `Log`, os `print`, o resultado e o `RESULT` lançado, a lista de jogadores e `FirstFreePlayer`, de todos os campos desta fatia, os skills e os temporizadores, o slot (`Sticky` e nome) e o índice. Cobertura das sete funções: 100% | L2 | pass |
| Mutação (fatia 3e) | 87 mutações: os direitos `ENTER_HOUSES` e `INVULNERABLE`; em `SetInList` a lista de criaturas, a entrada, o aviso VIP, as duas contagens; em `DelInList` o aviso, a busca, a troca pelo último, o corte, as contagens e a parada no primeiro; o pedido (aberto, atendido, a quem vai o aviso, a fila, o zerar) e a ordem de soltar a conexão em `ClearConnection`; em `IdleStimulus` o alvo, a sequência, a limpeza, o `NOWAY`, a espera e o `ToDoStart` depois dela (e o `RESULT` dele); em `MovePossible` o pulo e o `avoidPlayers`, o chão, o `UNPASS`, o `AVOID`, a rodada e as duas zonas de proteção, o resultado, o convite, `ENTER_HOUSES` e `NOTINVITED`; em `TakeOver` o `Log`, os dois campos de logout, `EnterGame`, a trava, o limite e o desconto do `Sticky`, o nome, o índice, o IP, os direitos, o sexo, guilda, posto e título, a roupa, as janelas, o ataque, os canais, o pedido e os seus dois campos, a troca, o direito do gamemaster, os envios e o estado; em `Death` o `INVULNERABLE` (o aviso, a vida, a volta), a conexão, a mensagem, `Die`, a morte da criatura, o tipo de mundo e o 1/20, os 10% e 7%, as duas condições da promoção, as bênçãos (as faixas, o desconto, o gasto), a conta de 64 bits e os skills perdidos. **87 de 87 detectadas**, duas depois de reforçar o gerador (criaturas de jogadores e de monstros no mapa, e o gamemaster que atende o próprio pedido) | L2 | pass |
| Mutação (fatia 2) | 56 mutações: os três direitos, o nível, a contagem, `stricmp` × `strcmp`, o erro de `GetPlayer`, o semáforo, o `~` (a condição, o corte, o exato), o nome exato antes do começo, o comprimento do prefixo, `ignoreGM`, o jogador e os três resultados, os erros de nome, o `print`, o laço de `LogoutAllPlayers`, cada condição e efeito de `CloseProcessedRequests`, de `NotifyBuddies` e de `CreatePlayerList`, a vocação mostrada, o `Log` de carga e de posições, e o filtro, a ordenação e os argumentos de `SendExistingRequests`. **55 de 55 não equivalentes detectadas**, uma depois de fazer o `NotifyBuddies` usar IDs das listas VIP. Equivalente: separar em dois `if` a condição de conexão e `PlayerData` | L2 | pass |
| Cobertura | 98,2% do código novo sob o L2 completo. Faltam três ramos inalcançáveis numa thread só: `LoadPlayerData` falhando em `Assign` (só falha sem personagem), a falha de `SaveObjects` em `SaveDepot` (o buffer dinâmico não falha) e `SaveSlots` sem conseguir travar o slot (outra thread o travou entre a checagem e o `Attach`) | L2 | pass |
| Mutação | 41 mutações (pool, índice, vocações, `InitIndex`, depots). **38 de 38 não equivalentes detectadas**; 9 só depois de reforçar o gerador (pids variados para a outra thread, logout exatamente no limite de 900 s, `Init` em todo 3º mundo, nome vazio, não-container não cumulativo, caixa vazia e depot de 1 byte). Equivalentes: `break` no lugar de `return` no fim de `InitIndex`, zerar o depot antes de gravar e a duplicata comparada sem maiúsculas (a busca acha a mesma entrada) | L2 | pass |
| CRP-11 | **Login e logout:** 40 mundos com 60 operações (2.400), em 2 pedaços, sobre o mundo da CRP-10: o construtor com slots sorteados (raça, roupas, primeiro login, login antigo, logout recente e antigo, partida e posição nulas, numa cama, no mapa, na área premium por x e por y e fora do mapa, vocações de 0 a 12, a marca de assassino antes, agora e depois, a alma longa e acima do máximo, quem saiu sem vida, a comida guardada) ou sem slot, com conexão ou NULL, os direitos `PREMIUM_ACCOUNT`, `GAMEMASTER_OUTFIT`, `ENTER_HOUSES` e `ZERO_CAPACITY`, o convite da casa e `SetOnMap` lançando; o destrutor de quem entrou e de quem não entrou, morto ou não, com o nível de 1 a 20, sem vida máxima, a vocação mudada, a party, a marca de assassino, `KEEP_INVENTORY`, `READ_GAMEMASTER_CHANNEL`, pedidos e o slot travado por outra thread ou por ninguém. Compara as chamadas, os erros, os `Log`, os `print`, de todos os jogadores os campos das fatias 3a–3f, os skills e os temporizadores, o slot inteiro (controle, tempos, roupas, posições, vocação, magias, quests, skills, inventário), a lista de jogadores, `FirstFreePlayer` e o índice. Cobertura de `login.go`: 100% | L2 | pass |
| CRP-12 | **`InitPlayer` e `ExitPlayer`:** 12 mundos do pool da CRP-1 (esparsos), com a lista de jogadores cheia antes, o índice de 0 a 40 nomes (às vezes sem conexão ou com falha) e a saída com slots travados e seguros (o roteiro de `DelayThread`). Compara as chamadas (`PlayerlistOrder`, `DelayThread`, `SendMails`), os erros, os `print`, os `Log` (a carga), os slots, os `.usr` gravados, `FirstFreePlayer` e o índice. Cobertura de `lifecycle.go`: 100% | L2 | pass |
| Mutação (fatia 3f) | 156 mutações: `KEEP_INVENTORY`, a mensagem, os dois efeitos, o anúncio e o formato da última visita, a alma (200, 100, 15 e 120); no construtor cada campo zerado (a criatura, o depot, o erro, a vocação, o tipo, a troca, o estado, as janelas, magias e quests, o pedido e `TutorActivities`, a party, `LoseInventory` 1, guilda, a agressão, a fala, os destinatários), a espera do slot, o `ERROR`, as cartas, a conexão, o nome, o ID, o índice, `LoadData`, a conta, o IP, os direitos, o `Log` da conta premium, sexo, guilda, posto e título, a marca de assassino (o limite e o zerar), a roupa, as duas listas, o aviso VIP, as contagens, o `RESULT` de `SetOnMap` (guardado e a parada); a promoção (as duas condições e a ordem), o `Check` e o limite 14 da alma, o temporizador refeito; a ressurreição (o limite, a vida, a posição, os temporizadores, as mudanças, a roupa, a mana); o gamemaster novo (as duas condições, os quatro valores); a cama, a casa (o convite e o tempo dele, `ENTER_HOUSES`, a saída), a conta premium, a cidade e a área premium (a vocação, o novato, a volta); o cliente (cada envio, o efeito, o inventário inicial, o anúncio ou o erro, o estado, a escolha da roupa nas duas condições, a lista VIP, a última visita, a hora do login); no destrutor o pedido de logout, quem não entrou, a hora da saída, `SaveData`, o inventário apagado, a marca de assassino e `KEEP_INVENTORY`, o efeito e `SaveInventory`, os pedidos do gamemaster, o pedido aberto, os canais, a party (agora e antes), as marcas, a lista, `Dirty`, o `Sticky`, a trava, o destrutor de `TCreature` (nos dois caminhos); a volta ao começo (o nível 5, a vocação, a vida máxima, os dois `Log`, a roupa, partida, posição, vocação, magias, quests, `SkillUnset`, a perda); e cada passo de `InitPlayer` e `ExitPlayer`. **155 de 155 não equivalentes detectadas**, 24 depois de reforçar o gerador (o lixo do que o construtor zera dos dois lados, o slot travado por outra thread, VIPs de quem vai entrar, esteiras, a vocação 10, a marca de assassino vencida e um inventário gravado no logout). Equivalente: o `extra` do temporizador da alma (só o veneno o usa) | L2 | pass |
