# Módulo original: `operate.c` (as operações sobre os objetos)

- **Status da spec:** em andamento. O módulo é o que o jogo faz com os objetos e o que avisa disso: os anúncios aos clientes, as verificações de um movimento, criar, mover, juntar, trocar e apagar objetos, olhar, usar, falar, o refresh dos setores, os canais e as parties. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Os anúncios** | `AnnounceMovingCreature`, `AnnounceChangedCreature`, `AnnounceChangedField`, `AnnounceChangedContainer`, `AnnounceChangedInventory`, `AnnounceChangedObject`, `AnnounceGraphicalEffect`, `AnnounceTextualEffect`, `AnnounceMissile`, `NotifyCreature` (×2), `NotifyAllCreatures`, `NotifyTrades`, `NotifyDepot`, `CloseContainer`, `GraphicalEffect` (×2), `TextualEffect`, `Missile` | **feita** (2026-11-28) |
| **2. As verificações** | `CheckTopMoveObject`, `CheckTopUseObject`, `CheckTopMultiuseObject`, `CheckMoveObject`, `CheckMapDestination`, `CheckMapPlace`, `CheckContainerDestination`, `CheckContainerPlace`, `CheckDepotSpace`, `CheckInventoryDestination`, `CheckInventoryPlace`, `CheckWeight` (×2) | **feita** (2026-11-28) |
| **3. Os objetos** | `Create`, `Copy`, `Move`, `Merge`, `Change` (×2), `Delete`, `Empty`, `CreatePool`, `CreateAtCreature`, `DeleteAtCreature` | **feita** (2026-11-29) |
| **4a. Girar e escrever** | `Turn`, `EditText` | **feita** (2026-11-29) |
| **4b. Usar** | `Use` (os `Use*` de moveuse.c entram por portas) | **feita** (2026-11-29) |
| **4c. Olhar** | `Look` | **feita** (2026-11-29) |
| **4d. Falar** | `Talk` | **feita** (2026-11-29) |
| **5a. O cron e o refresh** | `ProcessCronSystem`, `SectorRefreshable`, `RefreshSector`, `RefreshCylinders` | **feita** (2026-11-29) |
| **5b. O patch de um setor** | `ApplyPatch` | **feita** (2026-11-29) |
| **5c. Os arquivos do refresh e dos patches** | `RefreshMap`, `ApplyPatches` | **feita** (2026-11-29) |
| **6a. Os canais** | `GetNumberOfChannels`, `ChannelActive`, `ChannelAvailable`, `GetChannelName`, `ChannelSubscribed`, `GetFirstSubscriber`, `GetNextSubscriber`, `MayOpenChannel`, `OpenChannel`, `CloseChannel`, `InviteToChannel`, `ExcludeFromChannel`, `JoinChannel`, `LeaveChannel`, `LeaveAllChannels` | **feita** (2026-11-29) |
| **6b. O registro das falas** | `LogCommunication`, `LogListener`, `ProcessCommunicationControl`, `GetCommunicationContext` | **feita** (2026-11-29) |
| **7. As parties** | `GetParty`, `IsInvitedToParty`, `DisbandParty`, `InviteToParty`, `RevokeInvitation`, `JoinParty`, `PassLeadership`, `LeaveParty` | **feita** (2026-11-29) |

- **Destino Go:** [`internal/game/application/itemaction`](../../internal/game/application/itemaction) (`Operator`); o cron e o refresh (`Refresher`) também em `itemaction`, e os arquivos do refresh e dos patches em [`internal/game/interfaces/persistence/sectorfile`](../../internal/game/interfaces/persistence/sectorfile) (`Map.RefreshMap`, `Map.ApplyPatches`); as parties em [`internal/game/application/party`](../../internal/game/application/party) (`Manager`); os canais, o registro das falas e a fala em [`internal/game/application/chat`](../../internal/game/application/chat) (`Channels`, `Communication`, `Talker`). Os envios (sending.c), a conexão (`State`, `IsVisible`), os estímulos e as trocas das criaturas entram por portas (`Sender`, `Conns`, `Creatures`); a conexão é opaca (`any`).
- **Prova:** [`test/differential/announce_test.go`](../../test/differential/announce_test.go) (fatia 1), [`test/differential/checks_test.go`](../../test/differential/checks_test.go) (fatia 2), [`test/differential/objops_test.go`](../../test/differential/objops_test.go) e [`objscen_test.go`](../../test/differential/objscen_test.go) (fatia 3), [`party_test.go`](../../test/differential/party_test.go) (fatia 7), [`channel_test.go`](../../test/differential/channel_test.go) (fatia 6a), [`statement_test.go`](../../test/differential/statement_test.go) (fatia 6b), [`refresh_test.go`](../../test/differential/refresh_test.go) (fatias 5a e 5b), [`patchfiles_test.go`](../../test/differential/patchfiles_test.go) (fatia 5c), [`actions_test.go`](../../test/differential/actions_test.go) (fatias 4a a 4c), [`talk_test.go`](../../test/differential/talk_test.go) (fatia 4d).

## 1. Fatia 1: os anúncios

| Original | Go | O que faz |
|---|---|---|
| `AnnounceMovingCreature(id, dest)` | `Operator.AnnounceMovingCreature` | os jogadores conectados em volta do caminho (o meio, com o raio de metade da distância mais 17×15) recebem o movimento |
| `AnnounceChangedCreature(id, tipo)` | `Operator.AnnounceChangedCreature` | as conexões no jogo que conhecem a criatura e a veem recebem a vida (1), a luz (2), a roupa (3), a velocidade (4), a caveira (5) ou a party (6); as que não a veem mais ficam marcadas (estado 2) e são puladas depois |
| `AnnounceChangedField(obj, tipo)` | `Operator.AnnounceChangedField` | quem vê o campo (16×14) recebe o objeto posto (1), mudado (2) ou tirado (0) |
| `AnnounceChangedContainer(obj, tipo)` | `Operator.AnnounceChangedContainer` | quem está a 1 campo e tem o container aberto recebe, em cada janela, a mudança |
| `AnnounceChangedInventory(obj, tipo)` | `Operator.AnnounceChangedInventory` | o jogador do corpo recebe a posição posta (1, 2) ou tirada (0) |
| `AnnounceChangedObject(obj, tipo)` | `Operator.AnnounceChangedObject` | um dos três, conforme o container: o campo, o corpo (1–10) ou outro container |
| `AnnounceGraphicalEffect`, `AnnounceTextualEffect` | os mesmos | quem vê o campo (no mapa) recebe o efeito ou o texto |
| `AnnounceMissile` | `Operator.AnnounceMissile` | quem vê um dos dois campos (os dois no mapa) recebe o projétil |
| `NotifyCreature(id, obj, inv)` (×2) | `Operator.NotifyCreature`, `NotifyCreatureType` | o inventário da criatura mudou: com luz no inventário, quem a vê recebe a luz; sempre `NotifyChangeInventory`; nada para o ID 0 nem (a versão do objeto) para uma criatura |
| `NotifyAllCreatures(obj, tipo, velho)` | `Operator.NotifyAllCreatures` | as criaturas a 10 campos da criatura de `obj` recebem o estímulo; num movimento (3), em volta dos dois campos (separados, além de 20) |
| `NotifyTrades(obj)` | `Operator.NotifyTrades` | quem está perto (12×10) e oferece `obj`, algo que o contém ou algo dentro dele tem a troca cancelada |
| `NotifyDepot(id, obj, delta)` | `Operator.NotifyDepot` | o espaço livre do depot aberto do jogador muda se `obj` está nele (com o `print`); um objeto que não existe lança `ERROR` |
| `CloseContainer(con, force)` | `Operator.CloseContainer` | quem está perto (12×10) com `con` (ou algo nele) aberto: com `force`, ou se não alcança mais, a janela fecha; senão, ela é mandada de novo |
| `GraphicalEffect` (×2), `TextualEffect`, `Missile` | `Operator.GraphicalEffectAt`, `GraphicalEffect`, `TextualEffect`, `Missile` | o efeito no campo (do objeto), o texto já formatado, o projétil entre dois objetos |

### Quirks preservados
| Quirk | Onde |
|---|---|
| Um tipo inválido só é registrado quando alguém vê o campo, e para o anúncio dos outros | `AnnounceChangedField`, `AnnounceChangedContainer` |
| Um tipo inválido do inventário só é registrado com o jogador achado | `AnnounceChangedInventory` |
| O movimento manda o estímulo 2 (não 3) às criaturas | `NotifyAllCreatures` |
| O texto vai cortado em 9 bytes (o buffer de 10 do `vsnprintf`) | `TextualEffect` |
| A conexão é marcada fora da vista sem mandar nada | `AnnounceChangedCreature` |

### Emulador
- O mundo é o da CRM (o hash e as cadeias reais, `GetCreature` e `TFindCreatures` reais), com os tipos das posições do corpo (1–10) e uma lâmpada (`LIGHT`). As criaturas são jogadores (às vezes com conexão), monstros e NPCs, com a vtable de `TCreature`, no hash, nas cadeias e (as do andar 7) no mapa, com o corpo cheio de caixas, moedas e lâmpadas; as conexões têm estados dentro e fora do jogo, e cada criatura uma lista de conexões que a conhecem (com os três estados). As janelas abertas, o depot, o espaço livre e as trocas são sorteados de novo de tempos em tempos. Stubs novos: os envios (`SendMoveCreature`, `SendCreatureHealth`/`Light`/`Outfit`/`Speed`/`Party`, `SendAddField`/`ChangeField`/`DeleteField`, `SendCreate`/`Change`/`DeleteInContainer`, `SendDeleteInventory`, `SendGraphicalEffect`, `SendTextualEffect`, `SendMissileEffect`, `SendContainer`), `TConnection::IsVisible` (`"VisibleSeed"`), `TPlayer::InspectTrade` (`"Trade"`), `TPlayer::RejectTrade` e `TCreature::CreatureMoveStimulus`.

## 1b. Fatia 2: as verificações

Cada uma devolve o `RESULT` que o original lança (`NoError`: passou). O `Operator` ganhou as raças (`GetRaceUnpushable`), o `WorldType` e, nas criaturas, os virtuais `MovePossible` e `IsPeaceful`.

| Original | Go | O que faz |
|---|---|---|
| `CheckTopMoveObject(cr, obj, ignore)` | `Operator.CheckTopMoveObject` | um jogador só move o objeto de cima de um campo (pulando `ignore`, o chão e as criaturas; uma criatura não tira o topo de outra, um `UNMOVE` não tira nenhum); a própria criatura sempre; senão `NOTACCESSIBLE` |
| `CheckTopUseObject`, `CheckTopMultiuseObject` | os mesmos | o mesmo para usar: nem criaturas nem poças (uso) ou só poças (uso com alvo) tiram o topo; um `FORCEUSE` para a busca; as criaturas param a do uso com alvo |
| `CheckMoveObject(cr, obj, take)` | `Operator.CheckMoveObject` | alcançar (`NOTACCESSIBLE`), mover (`NOTMOVABLE`, também a criatura de raça que não se empurra, a não ser num mundo sem PvP e pacífica), pegar (`NOTTAKABLE`) |
| `CheckMapDestination(cr, obj, dest)` | `Operator.CheckMapDestination` | o objeto precisa de chão (ou de gancho, se pendura) e, sem `TAKE`, de `dest` a 2 de quem move; a criatura anda um campo, sobe e desce pela altura (24), monstros não trocam de andar, `MovePossible`, nem um campo a evitar nem sair da zona de proteção (empurrada); pendurar pede estar no andar e do lado do gancho; o resto tem de poder ser jogado (`CANNOTTHROW`) |
| `CheckMapPlace(cr, tipo, dest)` | `Operator.CheckMapPlace` | o tipo cabe no campo (chão, gancho; `UNMOVE` não precisa) e, com quem move, num chão que não bloqueia ou deixa deitar |
| `CheckContainerDestination(obj, con)` | `Operator.CheckContainerDestination` | não dentro de si mesmo (`CROSSREFERENCE`) e com lugar (`CONTAINERFULL`; o baú sempre tem) |
| `CheckContainerPlace(tipo, con, velho)` | `Operator.CheckContainerPlace` | o depot e o baú aceitam tudo; o resto se move, se pega e cabe (o que sai deixa o lugar) |
| `CheckDepotSpace(cr, src, dest, n)` | `Operator.CheckDepotSpace` | `n` coisas de fora entrando no depot aberto pedem espaço livre |
| `CheckInventoryDestination(obj, con, split)`, `CheckInventoryPlace(tipo, con, velho)` | os mesmos | a roupa da posição (`WRONGPOSITION`, `WRONGPOSITION2`, `WRONGCLOTHES`), a posição livre, as duas mãos para uma coisa de duas mãos (`HANDSNOTFREE`), nada de duas mãos na outra (`HANDBLOCKED`) e uma arma só (`ONEWEAPONONLY`) |
| `CheckWeight(cr, obj, n)`, `CheckWeight(cr, tipo, valor, livre)` | `Operator.CheckWeight`, `CheckWeightType` | o que já está com a criatura passa; sem `TAKE`, pesado; os direitos `UNLIMITED_CAPACITY` e `ZERO_CAPACITY`; o peso mais o inventário até 100 × a força de carga (mais o que sai) |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| Um objeto de criatura sem criatura derruba o original (lê a posição de NULL); só `CheckMoveObject` confere | `CheckMapDestination` |
| A altura para subir é a do campo de onde se sai; para descer, a do campo de chegada | `CheckMapDestination` |
| A posição ocupada pelo próprio objeto não conta como livre | `CheckInventoryDestination` |
| `CheckMapPlace` não pede chão para um `UNMOVE` | `CheckMapPlace` |

### Emulador (fatia 2)
- O mapa tem os andares 6 a 8; os tipos ganham chãos (que bloqueiam, que não deixam deitar), paredes com gancho ao sul e a leste, quadros e tapeçarias, armadilhas, escadas e degraus, alavanca, estátua, janela, armas (espada, arco, varinha, lança, machado de duas mãos, escudo), roupas, moedas com peso, uma mochila com capacidade, o depot e um baú. As criaturas ficam juntas (num quadrado de 4), cada jogador com as 10 posições do corpo, a raça (às vezes inempurrável), a força de carga (às vezes sem o skill) e os direitos; os campos em volta ganham chão, paredes, escadas, zonas de proteção e coisas soltas, há criaturas gêmeas (o objeto de uma no campo de outra), um objeto de criatura sem criatura e campos montados (chão sobre poça, criatura e alavanca). Stubs novos: `TCreature::MovePossible` (`"MovePossibleSeq"`) e `TCreature::IsPeaceful` (`"Peaceful"`).

## 1c. Fatia 3: os objetos

Cada uma devolve o `RESULT` que o original lança (`Create`, `Copy` e `CreateAtCreature`, também o objeto). Os eventos de movimento (moveuse.c: `MovementEvent`, `CollisionEvent`, `SeparationEvent`) entram pela porta `Events` e devolvem o que lançam; os avisos da criatura (`NotifyCreate`, `NotifyDelete`, `NotifyGo`, `NotifyTurn`) vêm de `Creatures`.

| Original | Go | O que faz |
|---|---|---|
| `Create(con, tipo, valor)` | `Operator.Create` | verifica o lugar (o corpo, o container ou o campo) e o peso; moedas no chão se juntam às de cima se cabem (100); o valor dá a quantidade, o dono do campo mágico, o líquido, a chave ou as cargas; uma criatura ganha as 10 posições do corpo e o objeto dela; os avisos e os eventos |
| `Copy(con, src)` | `Operator.Copy` | o mesmo para uma cópia (com o conteúdo, primeiro) |
| `Move(cr, obj, dest, n, noMerge, ignore)` | `Operator.Move` | moedas para o chão tentam juntar (o que não dá, menos `DESTROYED`, segue normal); as verificações do topo, do movimento e do destino; parte de uma pilha se separa; os avisos de saída e chegada (o depot, as trocas, os containers abertos, a criatura que vira e anda) e os eventos |
| `Merge(cr, obj, dest, n, ignore)` | `Operator.Merge` | junta partes do mesmo tipo cumulativo (até 100), com as mesmas verificações |
| `Change(obj, tipo, valor)` | `Operator.ChangeType` | o tipo 0 apaga; um container não diminui do conteúdo nem deixa de ser com coisas dentro (`EMPTYCONTAINER`); um baú continua baú; uma pilha não troca (`SPLITOBJECT`); quem carrega aguenta; os atributos das flags novas |
| `Change(obj, atributo, valor)` | `Operator.Change` | menos o conteúdo, a quest, as portas, o teleporte e o tempo; mais partes pedem força |
| `Delete(obj, n)` | `Operator.Delete` | parte de uma pilha se separa; o conteúdo sai sem eventos; o evento de separação; a criatura é avisada |
| `Empty(con, resto)` | `Operator.Empty` | até sobrar o resto: um cadáver apaga, o resto vai para o container de cima |
| `CreatePool(campo, tipo, líquido)` | `Operator.CreatePool` | a poça velha sai (um erro só é registrado); outra coisa embaixo não deixa (`NOROOM`) |
| `CreateAtCreature(id, tipo, valor)` | `Operator.CreateAtCreature` | numa posição vazia do corpo ou num container dele (antes os containers, se o tipo tem evento de movimento); pesado demais ou sem lugar, no chão |
| `DeleteAtCreature(id, tipo, n, valor)` | `Operator.DeleteAtCreature` | apaga n do inventário (pilhas inteiras ou em parte) |

### Quirks preservados (fatia 3)
| Quirk | Onde |
|---|---|
| O erro do destino que não existe mostra o tipo do objeto, não o número | `Move` |
| Uma junção que falha (menos `DESTROYED`) é ignorada e o movimento segue | `Move` |
| `Merge` não dispara o evento de movimento (só registra) | `Merge` |
| Ao separar uma parte, o `NotifyTrades` do que sai não acontece | `Delete` |
| O que vira container herda o conteúdo que estiver nos atributos (o original não limpa); o teste não troca não containers por containers | `Change` de tipo |

### Emulador (fatia 3)
- O mundo é o das verificações, com as quantidades das pilhas sorteadas (1–100), cadáveres com coisas, e os tipos de garrafa, chave, estrela de arremesso, monte sem `TAKE` e pedra que brilha. Além do sorteio, cenários montados: criatura posta perto das outras, baú, pilha que soma 100, força de carga na fronteira, a arma da outra mão, junção que o evento destrói, o de baixo pulando o de cima, o depot (tirar, pôr com pouco espaço, juntar), caixa aberta numa janela, lâmpada saindo do corpo, estrelas de uma mão para a outra, troca de tipo de criatura e de pilha, baú apagado com coisas e caixa esvaziada no chão com moedas por cima. Compara a cada operação as chamadas, os erros, o `RESULT`, o objeto devolvido, o cron e o objeto de cada criatura; as posições do mapa inteiras a cada 25 operações e no fim. Stubs novos: os eventos (`"MovementEventSeq"`, `"CollisionEventSeq"`, `"SeparationEventSeq"`) e os avisos da criatura.

## 1d. Fatia 7: as parties

O `Manager` guarda as vagas (`Party`, com `Parties` = o tamanho) e recebe o `GetPlayer` (com o erro de quem não é jogador), a conexão, a rodada, os envios (`SendMessage`, `SendCreatureParty`, `SendCreatureSkull`, `SendResult`) e o log. Os métodos de party do `TPlayer` (`GetPartyLeader`, `JoinParty`, `LeaveParty`) já vinham de crplayer.c.

| Original | Go | O que faz |
|---|---|---|
| `GetParty(líder)` | `Manager.Get` | a primeira vaga com o líder (com 0, uma vaga livre) |
| `IsInvitedToParty(convidado, anfitrião)` | `Manager.IsInvited` | se o convidado está na lista da party |
| `DisbandParty(líder)` | `Manager.Disband` | os membros saem e são avisados (a marca de cada um, para cada um); os convidados deixam de ver o líder |
| `InviteToParty(anfitrião, convidado)` | `Manager.Invite` | quem não está em party cria a sua (numa vaga livre ou nova); o líder convida (uma vez só); quem não é líder não convida; quem já é de uma party não é convidado |
| `RevokeInvitation(anfitrião, convidado)` | `Manager.Revoke` | o líder retira o convite; a party sem mais ninguém se desfaz |
| `JoinParty(convidado, anfitrião)` | `Manager.Join` | o convidado entra; todos se veem marcados |
| `PassLeadership(velho, novo)` | `Manager.PassLeadership` | o líder passa a party a um membro; os convites caem |
| `LeaveParty(id, forçado)` | `Manager.Leave` | não logo depois de uma luta (a não ser forçado); a party de um, ou de dois sem convites, se desfaz; o líder passa a liderança antes de sair |

### Quirks preservados (fatia 7)
| Quirk | Onde |
|---|---|
| A party desfeita só tem o líder zerado: membros e convidados ficam na vaga (e `IsInvitedToParty` com o anfitrião 0 os vê) | `Disband` |
| O convite aceito sai trocado pelo último da lista | `Join` |
| `Join` com a party que não existe diz "%s has not invited you." (sem erro) | `Join` |

### Emulador (fatia 7)
- Jogadores na memória (o `GetPlayer` e os métodos de party do `TPlayer` reais), monstros e um ID que não existe; a rodada (`RoundNr`) e o `EarliestLogoutRound` sorteados. Além do sorteio: jogadores que saem do jogo (saem do hash e ficam na party), quem se acha líder sem party, e cenários montados (uma party de verdade e então o líder sai, um membro sai do jogo e a liderança passa, ou alguém de fora se acha dela). Compara as chamadas, os erros, a resposta de `IsInvitedToParty`, a tabela `Party` inteira (líder, membros e convidados de cada vaga) e os campos de party de cada jogador.

## 1e. Fatia 6a: os canais

`Channels` guarda a tabela (`Channel`: moderador, nome do moderador, inscritos e convidados; os 8 primeiros são os públicos, o 0 é o da guilda) e o iterador dos inscritos, e recebe o `GetPlayer`, a conexão, o `CheckRight`, o `IdentifyPlayer`, o `GetCharacterID` e o `GetCharacterName` (do QueryManager), os envios (`SendMessage`, `SendOpenOwnChannel`, `SendCloseChannel`) e o log.

| Original | Go | O que faz |
|---|---|---|
| `GetNumberOfChannels`, `ChannelActive` | `Channels.Number`, `Active` | o tamanho da tabela; se o canal existe (o privado, se tem moderador) |
| `ChannelAvailable(canal, id)` | `Channels.Available` | a guilda para quem tem guilda, os de staff com o direito (14, 15), os públicos para todos, o privado para o moderador e os convidados |
| `GetChannelName(canal, id)` | `Channels.Name` | o nome da guilda, o público, ou "%s's Channel" |
| `ChannelSubscribed`, `GetFirstSubscriber`, `GetNextSubscriber` | `Subscribed`, `FirstSubscriber`, `NextSubscriber` | os inscritos e o iterador |
| `MayOpenChannel`, `OpenChannel`, `CloseChannel` | `MayOpen`, `Open`, `Close` | só a conta premium abre; quem já tem canal o reabre; o novo vai na última vaga livre ou numa nova |
| `InviteToChannel`, `ExcludeFromChannel` | `Invite`, `Exclude` | o moderador convida e exclui pelo nome (o excluído inscrito sai e recebe o fechamento) |
| `JoinChannel`, `LeaveChannel`, `LeaveAllChannels` | `Join`, `Leave`, `LeaveAll` | entrar (com `RESULT` se não pode); sair (o moderador fecha o canal; o privado vazio se fecha) |

### Quirks preservados (fatia 6a)
| Quirk | Onde |
|---|---|
| O canal novo vai na **última** vaga livre | `Open` |
| `CloseChannel` só zera o moderador (inscritos e convidados ficam) | `Close` |
| Com o código -2 e o personagem no índice, a mensagem do convite vai ao último jogador do casamento parcial | `Invite` |
| Sem o jogador online, a mensagem da exclusão usa o nome digitado (sem `GetCharacterName`) | `Exclude` |
| `LeaveChannel` só tira o primeiro (troca com o último) | `Leave` |

### Emulador (fatia 6a)
- Stubs novos: `IdentifyPlayer` (o código e o jogador sorteados), `GetCharacterID`, `GetCharacterName`, `SendOpenOwnChannel`, `SendCloseChannel`. Os jogadores, monstros e o ID inexistente da fatia 7, com guildas e direitos sorteados; um cenário com a tabela cheia (`Channels` = 0xffff). Compara as chamadas, os erros, o log, as respostas e os `RESULT`, a tabela inteira e o iterador.

## 1f. Fatia 6b: o registro das falas

`Communication` guarda o último número dado (`StatementID`), a fila das falas (`Statement`, com o texto na tabela de textos dinâmicos) e a de quem as ouviu (`Listener`), e recebe o relógio, a tabela de textos, o `CheckRight`, o `MaxPlayers` e o log.

| Original | Go | O que faz |
|---|---|---|
| `LogCommunication(personagem, modo, canal, texto)` | `Communication.LogStatement` | dá o número seguinte à fala e a guarda (sem texto ou sem personagem: erro e 0) |
| `LogListener(fala, jogador)` | `Communication.LogListener` | registra quem ouviu (só quem tem o direito 13) |
| `ProcessCommunicationControl` | `Communication.Process` | apaga as falas de mais de meia hora (e o texto) e os ouvintes de falas que já saíram |
| `GetCommunicationContext(personagem, fala, count, contexto)` | `Communication.Context` | o contexto da denúncia: as falas de 3 minutos antes a 1 minuto depois; com o personagem 0 (o canal), só as dos modos 5, 10 e 12 do mesmo canal, e a denunciada tem de ser de um canal 2 ou 4–7; senão, as que o personagem ouviu. 0 (a fala fica denunciada), 1 ou 2 (já denunciada) |

### Quirks preservados (fatia 6b)
| Quirk | Onde |
|---|---|
| O espaço do contexto é `max(66·MaxPlayers + 2, 0x4000) − 287`, e cada fala gasta o texto mais 46 bytes | `Context` |
| Sem espaço, só as falas **depois** da denunciada (o tempo sem sinal) cortam o fim; as do mesmo segundo ou antes continuam entrando | `Context` |
| Passado o espaço no fim, as falas do começo perdem o ID (ficam no contexto, com ID 0) até caber; a denunciada nunca | `Context` |
| A janela do contexto compara o tempo com sinal; a meia hora de `ProcessCommunicationControl`, sem sinal | `Context`, `Process` |
| `count` só é zerado quando a montagem começa (não nos retornos de fala não achada, que não podia ser denunciada ou já denunciada) | `Context` |

### Emulador (fatia 6b)
- A tabela de textos dinâmicos real nos dois lados (o Go com `stringtable.Dynamic`), o tempo pelo relógio do emulador e o `MaxPlayers` sorteados; os jogadores da fatia 6a com o direito 13 sorteado. Além do sorteio, rajadas de falas longas no mesmo canal e segundo, ouvidas pelo mesmo jogador, enchem o contexto. Compara as respostas, o `count`, o contexto inteiro (o vetor do original), as chamadas, os erros, o `StatementID` e as duas filas (de `Head` a `Tail`).
- O erro "FreeSpace ist immer noch negativ" não acontece: tirado o ID de todas as outras, só sobra a denunciada, que cabe (o texto tem no máximo 255 bytes).

## 1g. Fatia 5a: o cron e o refresh

O cron (`Operator.ProcessCron`) usa as trocas da fatia 3. O `Refresher` recebe o `Operator`, o tamanho do mundo (com `RefreshedCylinders`), o cilindro da vez (`RefreshX`, `RefreshY`) e duas portas: apagar um monstro (o destrutor virtual, de crnonpl.c) e pedir a leitura de um setor (`LoadSectorOrder`, de reader.c).

| Original | Go | O que faz |
|---|---|---|
| `ProcessCronSystem` | `Operator.ProcessCron` | cada objeto que expirou vira o tipo de `ExpireTarget` (o container é esvaziado antes, até a capacidade do tipo novo, ou todo); se falha, é apagado |
| `SectorRefreshable(x, y, z)` | `Refresher.Refreshable` | nenhum jogador no quadrado de 31 em volta do centro que veja o andar (acima do chão, todos os de 0 a 7; abaixo, até 2 de distância) |
| `RefreshSector(x, y, z, dados, tamanho)` | `Refresher.RefreshSector` | renova o setor (o `RefreshSector` de map.c) e tira as criaturas que ficaram sobre algo intransponível: para um campo livre ao lado; sem ele, o NPC volta ao começo e o monstro é apagado |
| `RefreshCylinders` | `Refresher.RefreshCylinders` | passa aos próximos `RefreshedCylinders` cilindros (linha por linha) e pede a leitura dos setores renováveis |

### Quirks preservados (fatia 5a)
| Quirk | Onde |
|---|---|
| A exceção ao recolocar um NPC também diz "Monsters" | `RefreshSector` |
| O ramo do jogador preso ("Spieler auf ... ist von Refresh betroffen") nunca acontece: a busca dos jogadores de `SectorRefreshable` cobre a das criaturas | `RefreshSector` |
| O cilindro anda antes de ser renovado (o primeiro é o seguinte ao de `RefreshX`, `RefreshY`) | `RefreshCylinders` |

### Emulador (fatia 5a)
- O mundo das operações sobre os objetos (fatia 3), com as criaturas nas cadeias das suas posições, os NPCs com começo sorteado, às vezes um jogador abaixo do chão e, em metade dos mundos, os jogadores fora das cadeias (os setores podem ser renovados). Os stubs novos: o destrutor virtual de `TCreature` (o slot 1) e `LoadSectorOrder`. Tipos novos que expiram (cadáveres que viram outros, uma tocha, um baú). Os dados do refresh põem chão, chão bloqueado e paredes nos campos das criaturas e em volta. Compara as respostas, as chamadas, os erros e os prints (os do `Store` também), o mapa, o cron, o objeto de cada criatura e `RefreshX`/`RefreshY`.
- As verificações de "Kreatur existiert nicht" ficam de fora: o `TFindCreatures` já pula quem saiu do hash.

## 1h. Fatia 5b: o patch de um setor

`Refresher.ApplyPatch(x, y, z, patch)` recebe o `PatchSector` de map.c como função (quem lê o arquivo é a fatia 5c) e mais duas portas: a limpeza das casas (`PrepareHouseCleanup`, `FinishHouseCleanup`) e a saída da criatura (`TCreature::StartLogout`).

| Original | Go | O que faz |
|---|---|---|
| `ApplyPatch(x, y, z, completo, arquivo, casas)` | `Refresher.ApplyPatch` | dentro do mundo: o patch entre o começo e o fim da limpeza das casas; depois, cada criatura do andar volta ao próprio campo, se ele ficou passável (`MoveObject`, por cima do que o patch pôs), ou vai a um campo livre ao lado; sem ele, o NPC volta ao começo, o monstro é apagado e sai do jogo e o jogador fica (com um erro) |

### Quirks preservados (fatia 5b)
| Quirk | Onde |
|---|---|
| Ao contrário do refresh, não confere se há jogadores perto: o jogador preso é possível ("Spieler auf ... ist von Patch betroffen") | `ApplyPatch` |
| A criatura que não ficou presa também é mexida: sai e volta para o topo do próprio campo | `ApplyPatch` |
| O monstro sem campo livre é apagado (o objeto) e só então sai (`StartLogout(false, false)`); se apagar falha, não sai | `ApplyPatch` |

### Emulador (fatia 5b)
- No mundo da fatia 5a, com `PatchSector`, `PrepareHouseCleanup`, `FinishHouseCleanup` e `StartLogout` como stubs. Antes do patch, às vezes coisas intransponíveis vão para os campos das criaturas e em volta (o que o patch faria).

## 1i. Fatia 5c: os arquivos do refresh e dos patches

Os dois leem arquivos, então ficam com os arquivos de setor (`sectorfile.Map`): `ApplyPatches` recebe o `ApplyPatch` da fatia 5b como função (`ApplyFunc`), e `RefreshMap` recebe o `SectorRefreshable`.

| Original | Go | O que faz |
|---|---|---|
| `ApplyPatches` | `Map.ApplyPatches` | com `save-houses` (apagado), as casas ficam; os setores inteiros (`x-y-z.sec`, na ordem do readdir) e depois as partes (`000.pat` até o maior número dos nomes `.pat`, as que existem, com o cabeçalho `sector x,y,z`); cada arquivo aplicado é apagado |
| `RefreshMap` | `Map.RefreshMap` | para cada setor renovável com ORIGMAP: junta os campos com `Refresh` e os objetos do `Content`, e os renova (o `RefreshSector` de map.c); um erro no arquivo é registrado e o setor fica |

### Quirks preservados (fatia 5c)
| Quirk | Onde |
|---|---|
| O limite das partes é o maior número de qualquer nome `<número>…​.pat` (`%d.pat` do `sscanf` aceita "12x.pat"), e uma parte que existe sem ser listada também entra | `ApplyPatches` |
| `Sector` no cabeçalho sem diferenciar maiúsculas (`stricmp`) | `ApplyPatches` |
| Um erro de script ou do patch interrompe tudo (a exceção sai de `ApplyPatches`): o arquivo com erro fica | `ApplyPatches` |
| O leitor do ORIGMAP é destruído antes do erro ser registrado ("Datei ist noch offen" vem antes) | `RefreshMap` |

### Emulador (fatia 5c)
- O mundo do `PatchSector` (as casas, o ORIGMAP, a limpeza e o pool reais) e o `TFindCreatures` como stub vazio (a busca é registrada dos dois lados). Os patches sorteados: setores inteiros (alguns fora do mundo), partes com cabeçalhos em maiúsculas e às vezes errados, nomes que não contam, partes que o readdir não lista e o `save-houses`; cenários montados para a ordem do diretório e o ORIGMAP com campos renováveis (às vezes vazios) e um erro depois deles; o SAVEPATH sem diretório. Compara as chamadas, os erros, os prints, as exceções, o mapa, as casas, o pool e os arquivos de SAVEPATH e do ORIGMAP.

## 1j. Fatia 4a: girar e escrever

| Original | Go | O que faz |
|---|---|---|
| `Turn(criatura, objeto)` | `Operator.Turn` | o objeto ao alcance (1 campo) e que gira (`Rotate`) vira o tipo de `RotateTarget` (o 0 o destrói, com um erro); senão `NOTACCESSIBLE` ou `NOTTURNABLE` |
| `EditText(criatura, objeto, texto)` | `Operator.EditText` | escreve num objeto `Write` (ou `WriteOnce` ainda sem texto) ao alcance: o texto tem de caber (`MaxLength` ou `MaxLengthOnce`, senão `TOOLONG`); troca o texto e guarda o nome de quem escreveu; o mesmo texto só dá um print |

### Quirks preservados (fatia 4a)
| Quirk | Onde |
|---|---|
| O atributo do texto é lido de novo a cada uso (num tipo sem a flag `Text`, cada leitura registra o erro) | `EditText` |
| A criatura 0 não é aceita (o `GetCreature` falha antes da conferência do alcance, que pula a criatura 0) | `EditText` |

### Emulador (fatia 4a)
- O mundo da fatia 3 com tipos novos: alavancas que giram uma na outra, um vaso que quebra, uma chave que vira chave (o valor do `Change`), um quadro (`Write`), pergaminhos (`WriteOnce`, com e sem a flag `Text`) e as cartas. Compara as respostas, as chamadas, os erros, o mapa e os textos (o conteúdo, não só o número) de `TextString` e `Editor`.

## 1k. Fatia 4b: usar

`Operator.Use` recebe os usos de cada tipo pela porta `UseHandlers` (`Operator.Uses`): os 14 de moveuse.c e o `UseMagicItem` de magic.c, ainda não portados.

| Original | Go | O que faz |
|---|---|---|
| `Use(criatura, obj, alvo, info)` | `Operator.Use` | confere os dois objetos, o topo (`CheckTopUseObject`; do alvo, `CheckTopMultiuseObject` se obj não é `DistUse`) e o alcance de obj; o alvo fora do alcance só com `DistUse`, no mesmo andar (`UPSTAIRS`, `DOWNSTAIRS`) e com linha de arremesso (`CANNOTTHROW`). Depois, a primeira flag de obj que casa: container, baú, líquido, comida, escrita, anúncio, runa, chave, as três portas, arma (tipos 1–3 contra um alvo `Destroy`), troca, evento de uso (sem e com alvo) e o texto de fonte 1; senão `NOTUSABLE` |

### Quirks preservados (fatia 4b)
| Quirk | Onde |
|---|---|
| O topo do alvo só é conferido quando obj não é `DistUse` | `Use` |
| A arma de distância (tipo 4) e a de tipo 0 não usam a arma: caem nos outros usos | `Use` |

### Emulador (fatia 4b)
- Os 15 usos como stubs que registram (e podem lançar um RESULT); tipos novos com cada flag do despacho. Além do sorteio, um cenário montado: o jogador com o objeto na mão e um alvo a distância, em outro andar ou atrás de uma janela (`Unthrow`).

## 1l. Fatia 4c: olhar

`Looker` (em `itemaction`) recebe o `Operator` e as portas das casas (`GetHouseID`, `GetHouseName`, `GetHouseOwner`), dos direitos (`CheckRight`) e da descrição de uma runa (`GetMagicItemDescription`, de magic.c).

| Original | Go | O que faz |
|---|---|---|
| `Look(jogador, objeto)` | `Looker.Look` | a criatura: o nome (o jogador com o nível, ou "yourself"), a vocação e a guilda (com o cargo e o título); o objeto: o nome e os detalhes do tipo na ordem do original (o nível da porta, o volume, o ataque e a defesa, a armadura, a chave, a porta (com o direito 75), as cargas ou a energia, quem pode empunhar, a runa, quem dorme na cama, a casa da porta, o vazio), o peso e a descrição ao alcance e o que está escrito (pela fonte) |

### Quirks preservados (fatia 4c)
| Quirk | Onde |
|---|---|
| Os pedaços do texto da criatura são cortados como o `snprintf` (50 e 200 bytes), e as linhas do objeto em 500 | `Look` |
| O peso no plural ("They weigh") só para os cumulativos com mais de um e nome contável | `Look` |
| A energia arredonda para cima os segundos (o `CronInfo` do que expira, ou o tempo guardado); 0 minuto é "brand-new" | `Look` |
| A lista de vocações vai do bit 1 ao 4 e o bit 0 ("players without vocation") por último, com ", " e " and " | `Look` |
| O nome da casa NULL sai como "(null)" (o `%s` da glibc) | `Look` |

### Emulador (fatia 4c)
- As casas e a descrição da runa como stubs (com as respostas sorteadas dos dois lados); os jogadores com sexo, vocação, guilda, cargo, título, nível e direitos sorteados. Tipos novos para cada detalhe (armas, escudos, armaduras, portas, anéis que expiram, varinhas, a cama, livros com fontes, moedas contáveis, restrições de nível e de vocação, uma descrição). Além do sorteio, um tipo especial ao lado do jogador que olha.
- O corte em 500 bytes fica de fora: no original, o texto vai num buffer de 512 bytes, e uma linha tão longa já o estoura.

## 1m. Fatia 4d: falar

`Talker` (em `chat`) junta os canais (fatia 6a), o registro das falas (fatia 6b), as criaturas e os jogadores, e recebe por portas a magia (`CheckForSpell`, de magic.c), as conexões (`GetFirstConnection`, o estado, o jogador e a posição de cada uma, de connections.c), os envios de fala (sending.c) e o estímulo das criaturas (`TalkStimulus`, o slot 6 da vtable). `TPlayer::RecordTalk` e `RecordMessage` passam a devolver, como no original, as rodadas do silêncio novo.

| Original | Go | O que faz |
|---|---|---|
| `Talk(criatura, modo, destinatário, texto, conferir)` | `Talker.Talk` | confere a criatura e o texto (até 255), lê o canal dos modos de canal e registra a fala no log; para o jogador: o silêncio que falta, a magia (que encerra a fala ou a torna `say`), o intervalo do grito (30 rodadas, `EXHAUSTED`, e o texto em maiúsculas) e da oferta no canal de troca (120 rodadas) e a contagem do excesso de falas (sem o direito 11); depois entrega pelo modo: em volta (o alcance de cada modo, o cochicho de longe vira "pspsps", o grito entre andares só acima do chão), a um jogador pelo nome (`IdentifyPlayer`, o limite de destinatários, o "Message sent to"), num canal (o da guilda só à guilda), a todos e o anônimo; o `say` de um jogador estimula as criaturas em volta |

### Quirks preservados (fatia 4d)
| Quirk | Onde |
|---|---|
| A magia reconhecida faz a fala virar `say` (com o estímulo das criaturas em volta) | `Talk` |
| O modo inválido sai no erro como `%c` (o byte cru) | `Talk` |
| O ouvinte registrado recebe o número da fala; num canal, os de 2 e 4 a 7 recebem sempre, os outros só com o direito 13 (conferido duas vezes) | `Talk` |
| O `TConnection::GetPlayer` de cada conexão é chamado mesmo sem fala registrada (no anúncio a todos) | `Talk` |
| O texto do modo anônimo é o formato do `SendMessage` no original (um `%` nele seria interpretado); aqui vai como está | `Talk` |
| Não reproduzido: o privado de quem não é jogador (o original usa o `TPlayer` sobre ele) | `Talk` |

### Emulador (fatia 4d)
- O mundo das ações (fatias 4a a 4c), com os vetores de operate.c, os canais públicos, o da guilda, o dos tutores e um particular com inscritos, o registro das falas real e, como stubs, `CheckForSpell`, as conexões (em todos os estados), os três `SendTalk` e o `TalkStimulus`. Os jogadores com direitos 11, 13 e 15 sorteados, a lista de destinatários às vezes cheia, e alguns em outro andar, longe, nas bordas dos alcances e um que fala de baixo do chão. Compara as respostas, as chamadas, os erros, o registro das falas, o percurso dos inscritos e os tempos e o silêncio do falante.

## 2. Dependências
- **Chama:** `GetCreature`, `TFindCreatures` (crmain.c), `GetPlayer`, `GetOpenContainer`, `SetOpenContainer`, `InspectTrade`, `RejectTrade` (crplayer.c), `GetObjectCreatureID`, `GetObjectBodyPosition`, `ObjectAccessible` (info.c), `TConnection::IsVisible` (communication.c), os envios (sending.c), `print`.
- **É chamado por:** as operações sobre os objetos (o resto de operate.c), o movimento, o combate, as magias, o login.

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| OPR-1 | **Os anúncios:** 40 mundos com 200 operações (8.000), em 2 pedaços: todas as funções da fatia com criaturas que existem e que não, objetos no chão, em caixas, em corpos e em criaturas, campos, objetos que não existem e NONE, tipos válidos e inválidos (−1, 3, 7), coordenadas fora do mapa e projéteis longe, movimentos perto e longe (além de 20), trocas do próprio objeto, de dentro e de fora, o depot (inclusive com o objeto que não existe, que lança), e containers abertos com e sem alcance. Compara as chamadas (inclusive cada `IsVisible`), os erros, os `print`, o `RESULT` lançado, o estado das conexões conhecidas, o espaço do depot e as janelas. Cobertura de `announce.go`: 96,8% (o resto é o `GetPlayer` de quem não é jogador, que a busca só de jogadores nunca dá) | L2 | pass |
| OPR-2 | **As verificações:** 60 mundos com 400 operações (24.000), em 3 pedaços: as 13 funções com jogadores, monstros, NPCs e IDs que não existem, objetos de campo, de containers e do corpo, objetos que não existem, destinos a 2 campos e a um andar, ganchos de cada lado, escadas, zonas de proteção, depots cheios, mãos ocupadas e os direitos de carga; o tipo de mundo, os pacíficos e os `MovePossible` sorteados de novo. Compara o `RESULT` lançado, as chamadas, os erros e o estado. Cobertura de `checks.go`: 100% | L2 | pass |
| OPR-3 | **Os objetos:** 40 mundos com 300 operações (12.000), em 3 pedaços: as 11 funções com destinos de todo tipo (campos, caixas, corpo, baús, o que não é container ou não existe), tipos de toda flag, quantidades válidas e inválidas, criaturas que existem e que não, eventos que lançam (1, 4 e 31) e os cenários montados. Cobertura de `objects.go`: tudo menos os erros do `NotifyDepot` (o objeto sempre existe), o objeto apagado pelo próprio evento de separação e a poça que não se apaga | L2 | pass |
| Mutação (fatia 3) | 187 mutantes de `objects.go`; 179 detectados. Os 8 vivos são equivalentes: `body` aceitando 0 (no campo quem carrega é 0 ou uma criatura, e o NotifyCreature delas sai cedo), `CheckMapDestination` de `Copy` (com cr 0 ele passa direto), o `CloseContainer` forçado de algo que não é container com cr 0 (não está em nenhuma janela), o `CountAll` numa pilha que se separa (uma pilha conta 1), o tipo do `NotifyAllCreatures` de `Merge` e o de `Change` de tipo (nunca são criaturas), a quantidade de `Change` de tipo (com mais de uma parte ele já devolveu `SPLITOBJECT`, e uma só não muda o peso) e o limite redundante de `fixedAttribute` | L2 | pass |
| OPR-7 | **As parties:** 60 mundos com 300 operações (18.000), em 2 pedaços, mais os cenários montados. Cobertura de `party.go`: 100% | L2 | pass |
| OPR-6a | **Os canais:** 60 mundos com 300 operações (18.000), em 2 pedaços, mais a tabela cheia. Cobertura de `channel.go`: 100% | L2 | pass |
| OPR-6b | **O registro das falas:** 40 mundos com 300 operações (12.000, mais as falas das rajadas e os contextos que enchem o espaço até o byte), em 2 pedaços. Cobertura de `statement.go`: os erros da tabela de textos e o "FreeSpace ist immer noch negativ" ficam de fora (não acontecem) | L2 | pass |
| OPR-5a | **O cron e o refresh:** 40 mundos com 200 operações (8.000), em 2 pedaços. Cobertura de `refresh.go`: só os três ramos que não acontecem ficam de fora | L2 | pass |
| OPR-5b | **O patch de um setor:** no teste da fatia 5a (40 mundos, 8.000 operações). Cobertura de `ApplyPatch`: o erro da limpeza das casas (o stub não falha) e o "Kreatur existiert nicht" (não acontece) ficam de fora | L2 | pass |
| OPR-5c | **Os arquivos do refresh e dos patches:** 30 mundos com até 4 rodadas de patches e de refresh, em 2 pedaços. Cobertura de `sectorfile/refresh.go`: o erro do `Close` e o setor não renovável (o `TFindCreatures` é vazio aqui; está na fatia 5a) ficam de fora | L2 | pass |
| OPR-4a | **Girar e escrever:** 40 mundos com 200 operações (8.000), em 2 pedaços. Cobertura de `actions.go`: só a falha do `Change` do texto (não acontece depois das conferências) fica de fora | L2 | pass |
| OPR-4b | **Usar:** no teste da fatia 4a (40 mundos, 8.000 operações). Cobertura de `Use`: só a criatura que não existe no uso a distância (o alcance falha antes) fica de fora | L2 | pass |
| OPR-4c | **Olhar:** no teste das fatias 4a e 4b (40 mundos, 8.000 operações). Cobertura de `look.go`: o corte do `snprintf` (ver o emulador) e a poça vazia (o tipo de líquido 0 não fica na poça) ficam de fora | L2 | pass |
| OPR-4d | **Falar:** 40 mundos com 200 operações (8.000), em 2 pedaços, mais as ofertas repetidas na borda do intervalo. Cobertura de `talk.go`: só os ramos que não acontecem (criaturas e inscritos que somem) e o singular de 1 segundo ficam de fora | L2 | pass |
| Mutação (fatia 4d) | 61 mutantes de `talk.go`; 60 detectados. O vivo é o "Message sent" de quem não é jogador (não reproduzido) | L2 | pass |
| Mutação (fatia 4c) | 64 mutantes de `look.go`; 63 detectados. O vivo é a poça vazia (não acontece) | L2 | pass |
| Mutação (fatia 4b) | 32 mutantes de `Use`; todos detectados | L2 | pass |
| Mutação (fatia 4a) | 28 mutantes de `actions.go`; 26 detectados. Os 2 vivos são equivalentes: o caso "sem texto antes e texto vazio" (a leitura a mais cai no outro caso) e a falha do `Change` do texto (não acontece) | L2 | pass |
| Mutação (fatia 5c) | 42 mutantes de `sectorfile/refresh.go`; 39 detectados. Os 3 vivos são equivalentes: o nome de 4 letras (é só o sufixo, sem número), o `continue` depois do limite (o nome não acaba em `.sec`) e o tamanho dos dados do refresh (um `Content` vazio também grava o fim da lista) | L2 | pass |
| Mutação (fatia 5b) | 24 mutantes de `ApplyPatch`; todos detectados | L2 | pass |
| Mutação (fatia 5a) | 60 mutantes de `refresh.go`; 56 detectados. Os 4 vivos são equivalentes: a capacidade do tipo 0 (é 0), o tipo no erro do cron (a troca falha antes de mudar o tipo), a posição na mensagem do monstro (o `SearchFreeField` que falha não a muda) e a quantidade ao mover a criatura (não é cumulativa) | L2 | pass |
| Mutação (fatia 6b) | 84 mutantes de `statement.go`; todos detectados (7 só depois do cenário que enche o espaço até o byte e da conferência dos textos apagados) | L2 | pass |
| Mutação (fatia 6a) | 95 mutantes de `channel.go`; 90 detectados, 1 não aplicado. Os 4 vivos são equivalentes: o primeiro em vez do último índice no canal próprio e nos convidados, e sair de todos os iguais em vez do primeiro (as listas não têm repetidos, e só há um canal por moderador), e o `close` na exclusão (o excluído nunca é o moderador) | L2 | pass |
| Mutação (fatia 7) | 85 mutantes de `party.go`; 83 detectados. Os 2 vivos são equivalentes: o primeiro em vez do último índice (as listas nunca têm repetidos: o convite e a entrada repetidos são recusados) e a ordem do `GetPlayer` do líder e do `GetParty` (este não tem efeito) | L2 | pass |
| Mutação (fatia 2) | 166 mutantes de `checks.go`; 163 detectados. Os 3 vivos são equivalentes: o tipo do jogador em `CheckDepotSpace` (só jogadores têm `Player`), o depot NONE (NONE nunca está na cadeia de um objeto) e o `x != old` de `CheckInventoryPlace` (o `skip` já tira o `old`) | L2 | pass |
| Mutação (fatia 1) | 146 mutantes de `announce.go`; 139 detectados. Os 7 vivos são equivalentes: `abs` com `< 1` (o 0 dá 0), o erro de `GetPlayer` para quem não é jogador (a busca só dá jogadores), o ID 0 de `NotifyCreature` (`NotifyCreatureType` o confere de novo), o tipo e o depot NONE em `NotifyDepot` (só jogadores têm `Player`; NONE nunca está na cadeia de um objeto), o `return` depois do acerto (o depot aparece uma vez na cadeia) e o `MapContainerOf` de `TextualEffect` (as coordenadas são as mesmas) | L2 | pass |
