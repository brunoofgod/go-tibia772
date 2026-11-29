# Módulo original: `operate.c` (as operações sobre os objetos)

- **Status da spec:** em andamento. O módulo é o que o jogo faz com os objetos e o que avisa disso: os anúncios aos clientes, as verificações de um movimento, criar, mover, juntar, trocar e apagar objetos, olhar, usar, falar, o refresh dos setores, os canais e as parties. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Os anúncios** | `AnnounceMovingCreature`, `AnnounceChangedCreature`, `AnnounceChangedField`, `AnnounceChangedContainer`, `AnnounceChangedInventory`, `AnnounceChangedObject`, `AnnounceGraphicalEffect`, `AnnounceTextualEffect`, `AnnounceMissile`, `NotifyCreature` (×2), `NotifyAllCreatures`, `NotifyTrades`, `NotifyDepot`, `CloseContainer`, `GraphicalEffect` (×2), `TextualEffect`, `Missile` | **feita** (2026-11-28) |
| **2. As verificações** | `CheckTopMoveObject`, `CheckTopUseObject`, `CheckTopMultiuseObject`, `CheckMoveObject`, `CheckMapDestination`, `CheckMapPlace`, `CheckContainerDestination`, `CheckContainerPlace`, `CheckDepotSpace`, `CheckInventoryDestination`, `CheckInventoryPlace`, `CheckWeight` (×2) | **feita** (2026-11-28) |
| 3. Os objetos | `Create`, `Copy`, `Move`, `Merge`, `Change` (×2), `Delete`, `Empty`, `CreatePool`, `CreateAtCreature`, `DeleteAtCreature` | a fazer |
| 4. As ações | `Look`, `Talk`, `Use`, `Turn`, `EditText` e o resto | a fazer |
| 5. O refresh | os setores, o cron e os patches | a fazer |
| 6. Os canais | | a fazer |
| 7. As parties | | a fazer |

- **Destino Go:** [`internal/game/application/itemaction`](../../internal/game/application/itemaction) (`Operator`). Os envios (sending.c), a conexão (`State`, `IsVisible`), os estímulos e as trocas das criaturas entram por portas (`Sender`, `Conns`, `Creatures`); a conexão é opaca (`any`).
- **Prova:** [`test/differential/announce_test.go`](../../test/differential/announce_test.go) (fatia 1), [`test/differential/checks_test.go`](../../test/differential/checks_test.go) (fatia 2).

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

## 2. Dependências
- **Chama:** `GetCreature`, `TFindCreatures` (crmain.c), `GetPlayer`, `GetOpenContainer`, `SetOpenContainer`, `InspectTrade`, `RejectTrade` (crplayer.c), `GetObjectCreatureID`, `GetObjectBodyPosition`, `ObjectAccessible` (info.c), `TConnection::IsVisible` (communication.c), os envios (sending.c), `print`.
- **É chamado por:** as operações sobre os objetos (o resto de operate.c), o movimento, o combate, as magias, o login.

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| OPR-1 | **Os anúncios:** 40 mundos com 200 operações (8.000), em 2 pedaços: todas as funções da fatia com criaturas que existem e que não, objetos no chão, em caixas, em corpos e em criaturas, campos, objetos que não existem e NONE, tipos válidos e inválidos (−1, 3, 7), coordenadas fora do mapa e projéteis longe, movimentos perto e longe (além de 20), trocas do próprio objeto, de dentro e de fora, o depot (inclusive com o objeto que não existe, que lança), e containers abertos com e sem alcance. Compara as chamadas (inclusive cada `IsVisible`), os erros, os `print`, o `RESULT` lançado, o estado das conexões conhecidas, o espaço do depot e as janelas. Cobertura de `announce.go`: 96,8% (o resto é o `GetPlayer` de quem não é jogador, que a busca só de jogadores nunca dá) | L2 | pass |
| OPR-2 | **As verificações:** 60 mundos com 400 operações (24.000), em 3 pedaços: as 13 funções com jogadores, monstros, NPCs e IDs que não existem, objetos de campo, de containers e do corpo, objetos que não existem, destinos a 2 campos e a um andar, ganchos de cada lado, escadas, zonas de proteção, depots cheios, mãos ocupadas e os direitos de carga; o tipo de mundo, os pacíficos e os `MovePossible` sorteados de novo. Compara o `RESULT` lançado, as chamadas, os erros e o estado. Cobertura de `checks.go`: 100% | L2 | pass |
| Mutação (fatia 2) | 166 mutantes de `checks.go`; 163 detectados. Os 3 vivos são equivalentes: o tipo do jogador em `CheckDepotSpace` (só jogadores têm `Player`), o depot NONE (NONE nunca está na cadeia de um objeto) e o `x != old` de `CheckInventoryPlace` (o `skip` já tira o `old`) | L2 | pass |
| Mutação (fatia 1) | 146 mutantes de `announce.go`; 139 detectados. Os 7 vivos são equivalentes: `abs` com `< 1` (o 0 dá 0), o erro de `GetPlayer` para quem não é jogador (a busca só dá jogadores), o ID 0 de `NotifyCreature` (`NotifyCreatureType` o confere de novo), o tipo e o depot NONE em `NotifyDepot` (só jogadores têm `Player`; NONE nunca está na cadeia de um objeto), o `return` depois do acerto (o depot aparece uma vez na cadeia) e o `MapContainerOf` de `TextualEffect` (as coordenadas são as mesmas) | L2 | pass |
