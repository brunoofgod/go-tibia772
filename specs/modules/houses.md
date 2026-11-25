# Módulo original: `houses.c` (casas)

- **Status da spec:** **feito** (2026-11-25), **47 funções, 31 KB: 47 de 47 `verified`**. O módulo depende de jogadores, do QueryManager e do mapa, então é portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Modelo, arquivos e consultas** | `THouse`, `THouseArea`, os vetores, `LoadHouseAreas`, `LoadHouses` (com `insertHouses`), `GetHouseArea`, `GetHouse`, `CheckAccessRight`, `IsOwner`, `IsSubowner`, `IsGuest`, `IsInvited`, `GetHouseName`, `GetHouseOwner`, `GetExitPosition` | **feita** (2026-11-24) |
| **2. Donos, listas e portas** | `LoadOwners`, `SaveOwners`, `ExitHouses`, `ShowSubownerList`/`ShowGuestList`, `ChangeSubowners`/`ChangeGuests`, `MayOpenDoor`, `ShowNameDoor`, `ChangeNameDoor` | **feita** (2026-11-24) |
| **3. Limpeza e expulsão** | `KickGuest`(×2), `KickGuests`, `CleanField`, `CleanHouse`, `ClearHouse`, `CleanHouseField` (libera o `PatchSector` de `map.c`), `PrepareHouseCleanup`, `FinishHouseCleanup` | **feita** (2026-11-25) |
| **4. Leilões e aluguéis** | `DeleteCoins`, `DeleteMoney`, `FinishAuctions`, `CollectRents`, `StartAuctions`, `InitHouses` | **feita** (2026-11-25) |

- **Destinos Go:**
  - [`internal/game/domain/house`](../../internal/game/domain/house): `Registry` (as áreas e as casas), `House`, `Area`, `Visitor` e as consultas;
  - [`internal/game/interfaces/persistence/housefile`](../../internal/game/interfaces/persistence/housefile): `houseareas.dat` e `houses.dat`;
  - [`internal/game/application/port`](../../internal/game/application/port): `HouseDirectory` (o banco de casas do QueryManager) e `BedUser`;
  - [`internal/game/domain/result`](../../internal/game/domain/result): o enum `RESULT`, que essas funções lançam;
  - [`internal/game/application/housing`](../../internal/game/application/housing): `Kicker` (expulsão) e `Cleanup` (limpeza com os depots dos donos), da fatia 3.
- **Prova:** fatia 1 em [`test/differential/houses_test.go`](../../test/differential/houses_test.go); fatia 2 em [`test/differential/houseowners_test.go`](../../test/differential/houseowners_test.go); fatia 3 em [`test/differential/housecleanup_test.go`](../../test/differential/housecleanup_test.go); fatia 4 em [`test/differential/houserents_test.go`](../../test/differential/houserents_test.go).

## 1. Fatia 1: modelo, arquivos e consultas

### Estruturas
| Original | Tamanho | Go |
|---|---|---|
| `THouseArea` | 12 bytes: ID, preço por campo, depot | `house.Area` |
| `THouse` | 824 bytes: ID, nome (50), descrição (500), tamanho, aluguel, depot, `NoAuction`, `GuildHouse`, saída, centro, dono (ID e nome), `LastTransition`, `PaidUntil`, subdonos e convidados (`vector<THouseGuest>`, regras de 60 bytes) | `house.House` |
| `HouseArea`/`HouseAreas`, `House`/`Houses`, `MaxHouseX`/`MaxHouseY` | globais | `house.Registry` |
| `TPlayer` | só ID, nome, guilda e título | `house.Visitor` |

Os `vector<T>` do original crescem sob demanda e viram slices. O teste escreve nas listas pelo layout real: mínimo, máximo, início, blocos, incremento, elemento padrão e dados.

### `houseareas.dat`
```
Area = (1, "Thais", 10, 0)
```
Cada linha é um identificador qualquer seguido de `= (id, "nome", preço por campo, depot)`. O nome é descartado.

- **Sem o arquivo:** só registra no log de casas.
- **Leitura repetida:** as áreas não são zeradas antes, então uma segunda leitura acrescenta (quirk).

### `houses.dat`
Cada casa é `ID = n`, seguido nesta ordem de nome, descrição, ajuste do aluguel, área, casa de guilda, saída, centro e campos. Os nomes dos campos não são conferidos.

- **Casa de guilda:** o identificador lido, em minúsculas, igual a `true`.
- **Campos:** `{[x,y,z], …}`; cada um recebe `SetHouseID`.
- **Aluguel:** preço da área × número de campos + ajuste.
- **`MaxHouseX`/`MaxHouseY`:** a maior distância de um campo ao **centro**.
- **Erros que lançam "Cannot load houses":** ID 0 ("Ungültige ID"), ID que não é maior que o anterior ("IDs nicht aufsteigend sortiert") e área inexistente.
- **QueryManager:** no fim, mesmo com 0 casas, abre a conexão e chama `insertHouses`. Uma falha só é registrada.

### Consultas
| Função | Comportamento |
|---|---|
| `GetHouseArea` / `GetHouse` | busca linear nas áreas / binária nas casas; não achar registra o erro |
| `CheckAccessRight(regra, jogador)` | `!` nega. Com `@`, a regra é comparada com `título@guilda` ou `@guilda` (sem guilda nunca casa); senão, com o nome. Usa os curingas de `MatchString`. Devolve 1, -1 (regra negada) ou 0 |
| `IsSubowner` / `IsGuest` | antes da última troca de dono (`since < LastTransition`) não vale; depois, a primeira regra que casa decide |
| `IsInvited` | dono, subdono ou convidado |
| `GetHouseName`, `GetHouseOwner`, `GetExitPosition` | campos da casa; casa inexistente registra o erro |

### Quirks preservados
| Quirk | Onde |
|---|---|
| `insertHouses` recebe o **centro** da casa, não a saída | `LoadHouses` |
| Saída ou centro com x = 0 registram o mesmo texto, "Ausgang für Haus … nicht gesetzt" | `LoadHouses` |
| As áreas se acumulam entre leituras | `LoadHouseAreas` |
| `IsInvited` de uma casa inexistente registra o erro de `GetHouse` três vezes, junto com os de `IsOwner`, `IsSubowner` e `IsGuest` | `IsInvited` |

### Não reproduzido
- **Estouro de buffer:** nome com 50 bytes ou mais, ou descrição com 500 ou mais, estouram `THouse`.
- **Regra NULL:** `CheckAccessRight` com regra NULL não existe em Go.

### Emulador
- **QueryManager falso** ([`tools/emu/tibiaemu/querymanager.py`](../../tools/emu/tibiaemu/querymanager.py)):
  - substitui o construtor, o destrutor e `insertHouses`;
  - cada chamada sai no stream `qm`, com os argumentos decodificados;
  - o resultado vem de `Client.QMSet`.
- **`Log` e `InitLog`** (`writer.c`): o `Log` vai para o stream `log:<arquivo>`; o `InitLog` não faz nada.

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| HOU-1a | **60 mundos** com o `InitMap` real e 3 setores. Os arquivos aleatórios de áreas e casas incluem leitura repetida, arquivo ausente, cada erro de sintaxe, ID 0, ID igual ou menor que o anterior, área inexistente, saída e centro sem x, campos fora do mapa e campos já de outra casa. O QueryManager às vezes falha. Compara a exceção, `error`, `Log`, `print`, as áreas, as casas byte a byte, `MaxHouseX`/`Y`, o que foi ao QueryManager e todos os objetos do mapa (as marcas de casa) | L2 | pass |
| HOU-1b | **18.000 consultas** com dono, subdonos, convidados e `LastTransition` aleatórios, escritos na memória do original. Os jogadores falsos (`TPlayer`) têm nome, guilda e título, ou são NULL. As regras usam curingas, `!` e `@`. `since` cai também exatamente em `LastTransition` | L2 | pass |
| Mutação | 19 mutações: negação, os dois formatos com `@`, sem guilda, regra negada interrompendo, os limites de `LastTransition`, a ordem de `IsInvited`, a comparação do dono, a busca binária, o aluguel, a distância ao centro, `true`, o centro sem x, IDs repetidos, a cidade, `MaxHouseX` zerado, a falha do QueryManager e o acúmulo de áreas. **19 de 19 detectadas**; 2 só depois de reforçar o gerador (`since` igual a `LastTransition` e ID repetido) | L2 | pass |
| Cobertura | 100% das instruções de `domain/house` e `housefile` sob o L2 | L2 | pass |

## 2. Fatia 2: donos, listas e portas

### `owners.dat`
```
Extension = 1148000000
ClearGuests
ID = 12
Owner = 5
LastTransition = 1147000000
PaidUntil = 1149000000
Guests = {"Bubble","@Red Rose"}
Subowners = {"Cip"}
```
- **Palavras-chave:** `Extension` (até quando o aluguel atrasado não é cobrado), `ClearGuests` e `ClearBeds` (sem valor) e `ID`. Qualquer outra dá "Unknown identifier". Depois de `ID`, os nomes dos campos não são conferidos.
- **Casa inexistente:** registra o erro e lança "Cannot load owners".
- **Nomes dos donos:** vêm do QueryManager (`getHouseOwners`). Só as casas que têm dono no arquivo recebem o nome. Uma falha registra e lança "Cannot load owners".
- **`ClearBeds`:** na área de cada casa (centro ± `MaxHouseX`/`MaxHouseY`, em todos os andares), usa a primeira cama de cada campo que tem alguém (`TextString` ≠ 0) com `UseObjects`. Uma falha (`throw RESULT`) só é registrada.
- **`SaveOwners`:** grava `Extension`, se ainda não passou, e as casas com dono. `ExitHouses` só registra uma falha de gravação.

### Listas e portas
| Função | Quem pode | Comportamento |
|---|---|---|
| `ShowSubownerList` / `ChangeSubowners` | o dono | texto `# Subowners of <casa>` e uma regra por linha |
| `ShowGuestList` / `ChangeGuests` | dono ou subdono, com conta premium (`CheckRight(PREMIUM_ACCOUNT)`) | `# Guests of <casa>` |
| `MayOpenDoor` | — | porta `NameDoor` com texto; a primeira regra (uma por linha) que casa decide |
| `ShowNameDoor` / `ChangeNameDoor` | o dono da casa da porta | texto da porta; sem texto, `# Players allowed to open this door` |

- **Edição de lista:** ignora linhas vazias e as que começam com `#`, corta cada regra em 59 bytes e aceita até 10 subdonos ou 100 convidados. Depois expulsa quem deixou de ser convidado (`KickGuests`).
- **Recusas:** lançam `RESULT`. NOTACCESSIBLE quando o jogador não pode; ERROR para casa, jogador ou porta inexistentes, porta fora de casa e porta sem texto.

### Dependências injetadas (módulos ainda não portados)
| Original | Go | No L2 |
|---|---|---|
| `KickGuests` (fatia 3) | `Registry.KickGuests` | stub que registra a chamada |
| `Change(Object, INSTANCEATTRIBUTE, …)` (operate.c) | `Registry.Change` | stub que registra; o teste aplica o `setAttribute` nos dois lados |
| `CheckRight(…, PREMIUM_ACCOUNT)` (info.c) | `Visitor.Premium` | stub com o resultado de cada jogador |
| `UseObjects` (moveuse.c) | `port.BedUser` | stub que registra e, às vezes, lança `RESULT` |

### Quirks preservados
| Quirk | Onde |
|---|---|
| As listas não são esvaziadas antes da leitura; `ClearGuests` só vale para as casas lidas depois dele | `LoadOwners` |
| O erro de casa inexistente em `owners.dat` não tem `
` | `LoadOwners` |
| Subdono "de qualquer época" (`since` = 2^31-1) pode editar convidados | `ShowGuestList`, `ChangeGuests` |
| Só a primeira cama de cada campo é verificada | `LoadOwners` (`ClearBeds`) |

### Não reproduzido
- **`%d` sem argumento:** "Exception %d beim Aufräumen eines Bettes" não recebe o valor, e o original imprime lixo da pilha (um endereço). O Go imprime o código, e o L2 compara essa linha sem o número.
- **Estouro de regra:** regras com 60 bytes ou mais em `owners.dat` estouram `THouseGuest`.

### Emulador
- **Exceção `RESULT`:** `throw RESULT` (`_ZTI6RESULT`) e `throw int` agora vêm com o valor.
- **QueryManager falso:** ganhou `getHouseOwners`, que devolve as linhas de `Client.QMData`.
- **Stubs sob demanda** ([`gamestubs.py`](../../tools/emu/tibiaemu/gamestubs.py), `Client.Stub`): `KickGuests`, `CheckRight`, `UseObjects` e `Change` registram cada chamada no stream `call`.

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| HOU-2a | **50 mundos** com casas, camas (com e sem texto, com e sem a flag `Text`) e portas (`NameDoor` com e sem texto, e cartas). O `owners.dat` aleatório tem `Extension` (às vezes exatamente igual a agora), `ClearGuests`, `ClearBeds`, cada erro e arquivo ausente. O QueryManager devolve donos, uma casa inexistente ou falha, e `UseObjects` às vezes lança. Compara exceção, logs, `Log`, `print`, as listas e os donos byte a byte, `PaymentExtension`, as camas usadas e todos os objetos do mapa | L2 | pass |
| HOU-2b | **10.000 operações** de mostrar e trocar listas e portas, com o dono da casa da porta, subdonos, jogadores com e sem premium e NULL. Os textos têm comentários, linhas vazias, regras longas e mais que o limite. Compara o texto devolvido, as recusas `RESULT`, as chamadas a `KickGuests` e `Change` e, no fim, os textos dinâmicos depois de uma limpeza | L2 | pass |
| HOU-2c | `SaveOwners` e `ExitHouses`, também com falha ao criar o arquivo: `owners.dat` byte a byte | L2 | pass |
| Mutação | 21 mutações: os limites 10, 100 e 59, comentários, premium, subdono, a lista mostrada, `KickGuests`, a flag `NameDoor`, a regra negada na porta, o texto padrão, o `DeleteText`, `Extension` (leitura e limite), `ClearGuests`, o nome do dono, a ordem das listas, a flag e o texto da cama, `SaveOwners` sem dono e a falha do `ExitHouses`. **21 de 21 detectadas**; 6 só depois de reforçar o gerador, e uma (o texto padrão da porta) só no modo completo | L2 | pass |

## 3. Fatia 3: limpeza e expulsão

### Expulsão → `housing.Kicker`
| Original | Go | O que faz |
|---|---|---|
| `KickGuest(house, guest)` | `KickGuest` | efeito 3 onde o jogador está; se ele está numa cama ocupada (a primeira cama do campo, com `TextString`), usa a cama (`UseObjects`); leva a criatura para a saída (`Move`); efeito 11 |
| `KickGuest(house, host, guest)` | `KickGuestBy` | o dono ou um subdono tira alguém, ou o próprio jogador sai |
| `KickGuests(house)` | `KickGuests` | tira quem está na casa sem ser convidado nem ter `ENTER_HOUSES` |

- **Recusas (`NOTACCESSIBLE`):** o jogador fora da casa; quem tira não é dono nem subdono; tirar quem tem `ENTER_HOUSES`; tirar o dono. As três últimas não valem para quem sai sozinho (`host == guest`, o mesmo `TPlayer`).
- **Erros (`ERROR`):** casa inexistente, `host` ou `guest` NULL.
- **Cama:** um erro (`RESULT`) ao usar a cama só é registrado ("KickGuest: Exception %d beim Aufräumen des Bettes"), com o valor de verdade; o erro do `Move` passa direto e pula o segundo efeito.

### Limpeza → `house.Registry.CleanField`, `House.Clear` e `housing.Cleanup`
- **`CleanField(x, y, z, depot)`:** em cada objeto do campo, uma porta com nome perde o texto e o `Editor` (`DeleteDynamicString` e `Change`). O que se pode levar e não é fixo vai para o depot. O conteúdo de um container vai para o depot, e então o objeto é apagado se não é fixo.
- **`CleanHouse(house, data)`:** leva tudo da casa para o depot do dono. Os dados vêm de `data` ou do pool (`AssignPlayerPoolSlot`, soltos no fim). Um armário de depot vai no ponto de partida de novatos, `LoadDepot`, a varredura, `SaveDepot`, e o armário sai. A varredura cobre os andares 0–15, x de `centro − MaxHouseX − 1` a `centro + MaxHouseX` (o mesmo em y). Um campo entra se é da casa, ou se tem algo pendurado na parede virado para um campo dela:
  - **`HOOKSOUTH`:** um dos três campos abaixo, (x−1, y+1), (x, y+1), (x+1, y+1);
  - **`HOOKEAST`:** um dos três à direita, (x+1, y−1), (x+1, y), (x+1, y+1).
- **`CleanHouseField(x, y, z)`:** acha a casa do campo, ou da parede (sul: (x, y+1), (x−1, y+1), (x+1, y+1); leste: (x+1, y), (x+1, y−1), (x+1, y+1)), e limpa para o depot auxiliar do dono e da cidade.
  - **Depot auxiliar:** o primeiro campo de cada dono e cidade carrega o depot num armário no ponto de partida (`THelpDepot`, 1-based).
  - **`FinishHouseCleanup`:** grava os depots auxiliares e tira os armários.
  - **`PrepareHouseCleanup`:** zera a lista.
- **`ClearHouse`:** zera o dono, o primeiro byte do nome e as contagens das listas.

### Quirks preservados
| Quirk | Onde |
|---|---|
| Um container fixo fica, mas o conteúdo vai para o depot; um container que não se leva é esvaziado e apagado | `CleanField` |
| A varredura começa um campo antes (`− max − 1`) e termina no `+ max` | `CleanHouse` |
| A ordem dos vizinhos consultados na parede difere entre `CleanHouse` e `CleanHouseField` (afeta só a ordem das consultas ao mapa) | ambas |
| Um erro do depot (`LoadDepot`/`SaveDepot` lança −1) passa direto: o armário fica no mapa e o slot do dono fica travado | `CleanHouse`, `CleanHouseField`, `FinishHouseCleanup` |
| Sem slot para um dono, `FinishHouseCleanup` para no meio sem zerar a lista | `FinishHouseCleanup` |
| Casa sem dono: `CleanHouse` registra o erro, `CleanHouseField` só volta | ambas |

### Dependências injetadas (módulos ainda não portados)
| Original | Go | No L2 |
|---|---|---|
| `TFindCreatures(rx, ry, cx, cy, PLAYERS)` + `GetPlayer` | `port.HousePlayers.PlayersAround` | stubs com a lista de IDs e os `TPlayer` montados na memória (ID, nome, guilda, título, posição, `CrObject`) |
| `CheckRight(id, ENTER_HOUSES)` | `HousePlayers.EnterHouses` | stub com o direito por jogador |
| `Move`, `GraphicalEffect` (operate.c) | `HousePlayers.Move`, `GraphicalEffect` | stubs que registram; `Move` às vezes lança |
| `UseObjects` | `port.BedUser` | stub que às vezes lança |
| `Create` (o baú do depot novo) | `player.Depots.Create` | stub |

### Não reproduzido
- **Iteração viva:** `KickGuests` percorre os jogadores enquanto os move; um jogador levado para uma saída dentro da área de busca pode ser achado de novo. O Go tira a lista antes. O L2 usa a mesma lista dos dois lados.

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| HOU-3 | **50 mundos com 40 operações** cada (2.000 no total). Casas com donos, subdonos, convidados e depots (às vezes inválidos), o centro junto de um campo da casa (às vezes na borda da varredura), `MaxHouseX/Y` pequenos. Mobília dentro e em volta: o que se leva, fixos, fixos que se levam, containers com coisas dentro, portas com texto e `Editor`, camas e quadros pendurados ao sul e a leste. Jogadores dentro e fora, alguns em camas, alguns com `ENTER_HOUSES`, ID repetido e NULL. Operações: as três expulsões (com `Move` e a cama às vezes falhando), `CleanHouse` com e sem os dados do dono, `ClearHouse`, `Prepare`/`CleanHouseField`/`Finish`. Compara a exceção, os logs, as chamadas (`Move`, `GraphicalEffect`, `TFindCreatures`, `UseObjects`, `Change`, `Create`), o mapa (hash, setores e, nas limpezas, cada objeto), as casas, os slots do pool e o `HelpDepot` | L2 | pass |
| Cobertura | O que falta são ramos inalcançáveis no L2: pool cheio ("Kann keinen Slot … zuweisen"), `SaveDepot` falhando depois de um `LoadDepot` que passou (as mesmas checagens), um erro de cama que não é `RESULT` e um armário inexistente em `CleanField` | L2 | pass |
| Mutação | 36 mutações: os efeitos, a cama (primeira, com texto, erro), o `Move`, `self`, cada recusa, os direitos em `KickGuests`, a área de busca, `ClearHouse`, o `Editor`, as flags de `CleanField`, os vizinhos das paredes, as bordas da varredura, o armário (tipo e ponto de partida), o soltar do slot, a busca e a reutilização do depot auxiliar, `Finish` e `Prepare`. **34 de 34 não equivalentes detectadas**; 13 só depois de reforçar o gerador (centro junto da casa, campo na borda, fixo que se leva, quadros em cada vizinho, mais depots inválidos e direitos) e de comparar cada objeto. Equivalentes: varrer só o andar 7 (o mapa sintético só tem ele) e parar no primeiro depot auxiliar (nunca há dois iguais) | L2 | pass |

## 4. Fatia 4: dinheiro, leilões e aluguéis

- **Destinos Go:** `housing.Money` (`DeleteCoins`, `DeleteMoney`), `housing.Rents` (`FinishAuctions`, `CollectRents`, `StartAuctions`), `housefile.InitHouses`; a porta `port.HouseAuctions` (12 métodos do QueryManager).
- **Prova:** [`test/differential/houserents_test.go`](../../test/differential/houserents_test.go).

### Dinheiro
- **`DeleteCoins(con, tipo, n)`:** tira `n` moedas do tipo de `con` e dos containers dentro dele, e devolve quanto faltou.
  - **Pilha maior que o que falta:** diminui com `Change` (operate.c, injetado).
  - **As outras pilhas:** são apagadas, e a busca recomeça do primeiro objeto.
- **`DeleteMoney(con, valor)`:** conta as moedas de cada valor e calcula quantas usar (`CalculateChange`). Tira as positivas e põe o troco das negativas (`SetObject` + `ChangeObject`), menos o de 10.000, que nunca é posto.

### `FinishAuctions`
Para cada leilão terminado (`finishAuctions`):
1. **Log:** registra o resultado e a linha de SQL "bei Reset: INSERT INTO HouseAssignments …", com o nome do mundo escapado (`AddSlashes`).
2. **Checagens:** casa inexistente ou que já tem dono é erro.
3. **Depot do vencedor:** é carregado num armário no ponto de partida de novatos.
4. **Com dinheiro para o aluguel mais o lance:**
   - paga (`DeleteMoney`) e recebe uma carta de boas-vindas;
   - o depot é gravado;
   - vira dono, com `LastTransition` = agora e `PaidUntil` = agora + 30 dias.
5. **Sem o dinheiro:** vira dono com `PaidUntil` 0, sem gravar o depot.
6. **No fim:** toda casa com dono e `PaidUntil` 0 tem o dono excluído dos leilões (`excludeFromAuctions(…, true)`) e é esvaziada (`ClearHouse`).

### `CollectRents`
1. **Transferências (`transferHouses`):**
   - **Com novo dono e preço:** o comprador paga do depot dele. Sem o dinheiro, recebe uma carta, o depot é gravado e a transferência é cancelada (`cancelHouseTransfer`). Com o dinheiro, o vendedor recebe as moedas no depot dele: as de 10.000 em pilhas de até 100, depois as de 100 e as de 1.
   - **Sem novo dono:** a casa é limpa (`CleanHouse`).
   - **Em todos os casos:** o dono sai e a casa vai para o novo dono (`LastTransition` = agora), com a linha de SQL "UPDATE HouseOwners …".
2. **Despejos:** contas que deixaram de ser pagas (`evictFreeAccounts`, só se o dono ainda é o mesmo), personagens apagados (`evictDeletedCharacters`) e ex-líderes de guilda (`evictExGuildleaders`, sobre as casas de guilda com dono). Cada despejo limpa e esvazia a casa.
3. **Saída do banco:** as casas que mudaram nas etapas 1 e 2 (`Help` 1) saem de `HouseOwners` (`deleteHouseOwner`).
4. **Aluguel:** para cada casa com dono e `PaidUntil` vencido, o prazo é `max(PaidUntil + 7 dias, PaymentExtension)`.
   - **Com o aluguel no depot:** paga, e o `PaidUntil` anda 30 dias.
   - **Sem o aluguel, dentro do prazo:** uma carta de aviso com os dias que faltam, `(prazo − agora − 3600) / 86400 + 1`, com "day" no singular para 1.
   - **Depois do prazo:** o dono é excluído dos leilões (`excludeFromAuctions(…, false)`), e a casa é limpa (com os dados já carregados) e esvaziada.

### `StartAuctions`
1. **Leilões novos:** as casas que já estão em leilão (`getAuctions`) ficam marcadas. As outras sem dono e que podem ser leiloadas entram em leilão (`startAuction`), com a linha de SQL "DELETE FROM Auctions …".
2. **Comparação com o banco:** a lista de donos do banco (`getHouseOwners`) é comparada com a do jogo.
3. **Acerto:**
   - casa sem dono que está no banco sai (`deleteHouseOwner`);
   - casa com dono que não está entra (`insertHouseOwner`);
   - casa cujo dono ou `PaidUntil` difere é atualizada (`updateHouseOwner`).

### `InitHouses`
Faz `LoadHouseAreas`, `LoadHouses`, `LoadOwners`, `FinishAuctions`, `CollectRents` e `StartAuctions`, nessa ordem. Um `RESULT` (o −1 de um depot) vira "InitHouses: Exception %d." e a exceção "Cannot initialize houses"; os erros dos arquivos passam direto.

### Quirks preservados
| Quirk | Onde |
|---|---|
| A exclusão e a limpeza do fim valem para toda casa com dono e `PaidUntil` 0, não só para as deste leilão | `FinishAuctions` |
| O vencedor sem dinheiro vira dono por um instante (com o nome) e depois sai | `FinishAuctions` |
| O troco em moedas de 10.000 não é posto | `DeleteMoney` |
| A casa transferida a outro não é limpa, e o `PaidUntil` dela não muda | `CollectRents` |
| Um erro ao consultar os ex-líderes de guilda só é registrado; os outros erros do QueryManager param tudo e apagam o armário | `CollectRents` |
| O despejo por aluguel não marca a casa para sair do banco | `CollectRents` |
| O vencimento conta como vencido em `PaidUntil` igual a agora | `CollectRents` |
| Uma casa sem dono que difere no banco é tirada e depois "atualizada" com o dono 0 | `StartAuctions` |
| O `ExcludeFromAuctions` com erro só é registrado; o `cancelHouseTransfer` nem é conferido | `FinishAuctions`, `CollectRents` |

### Emulador
- **QueryManager falso:** ganhou os 12 métodos, que devolvem as linhas de `Client.QMData` e registram cada chamada no stream `qm`.
- **`ErrDepot`:** passou a ser o `RESULT` `ERROR` (−1), que é o que `LoadDepot`/`SaveDepot` lançam (`_ZTI6RESULT`).

### Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| HOU-4 | **100 mundos** (25 de cada: `FinishAuctions`, `CollectRents`, `StartAuctions` e `InitHouses` inteiro), mais `DeleteMoney` e `DeleteCoins` direto num baú com moedas soltas e em sacolas. As casas têm donos, aluguéis, vencimentos (incluindo os limites de 1 dia e de agora), casas de guilda, casas que não vão a leilão e depots às vezes inválidos. Os depots de oito personagens têm moedas (das três, soltas e em sacolas). O QueryManager devolve leilões, transferências (preço 0, negativo e alto), despejos, leilões correntes e donos (iguais, diferentes e uma casa inexistente), com falhas aleatórias. Compara a exceção, os logs, o `Log` de casas (com as linhas de SQL), as chamadas ao QueryManager, cada objeto do mapa, as cartas (textos dinâmicos), as casas (com `Help`), o pool e os depots | L2 | pass |
| Cobertura | O que falta são ramos inalcançáveis no L2: pool cheio, `SaveDepot` falhando depois de um `LoadDepot` que passou, cartas com mais de 499 bytes e os erros de arquivo dentro do `InitHouses` (testados nas fatias 1–2) | L2 | pass |
| Mutação | 40 mutações: o `Change` da pilha maior, o recomeço da busca, as moedas de 100 e o troco, os 30 e os 7 dias, o texto e o tipo da carta, o nome do mundo no SQL, a casa com dono, o aluguel somado ao lance, `LastTransition`, o vencedor sem dinheiro, a exclusão do fim (banido ou não), a marca de saída do banco, o dono na conta não paga, as casas de guilda e o tamanho da consulta, o vencimento, o preço 0, o dinheiro exato do comprador, o `cancelHouseTransfer`, o pagamento ao vendedor (o valor, as pilhas de 100 e a moeda de 1), a limpeza sem novo dono, o prazo (o `max`, o `<`, a hora a menos e o "day"), a limpeza com os dados já carregados, o `NoAuction`, a comparação do banco, a casa sem dono que sai e a que é atualizada, e o RESULT do `InitHouses`. **39 de 39 não equivalentes detectadas**; 21 só no modo completo, 8 delas depois de reforçar o gerador (o dinheiro exato de cada depot nos preços e aluguéis, compradores com dinheiro no depot da casa, vencimentos no limite e inquilinos sem dinheiro). Equivalente: `Help == 1` e `Help != 0` na saída do banco (o `Help` só vale 0 ou 1 ali) | L2 | pass |
