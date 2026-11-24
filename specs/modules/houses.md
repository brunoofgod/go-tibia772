# Módulo original: `houses.c` (casas)

- **Status da spec:** em andamento, **47 funções, 31 KB**. O módulo depende de jogadores, do QueryManager e do mapa, então é portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Modelo, arquivos e consultas** | `THouse`, `THouseArea`, os vetores, `LoadHouseAreas`, `LoadHouses` (com `insertHouses`), `GetHouseArea`, `GetHouse`, `CheckAccessRight`, `IsOwner`, `IsSubowner`, `IsGuest`, `IsInvited`, `GetHouseName`, `GetHouseOwner`, `GetExitPosition` | **feita** (2026-11-24) |
| **2. Donos, listas e portas** | `LoadOwners`, `SaveOwners`, `ExitHouses`, `ShowSubownerList`/`ShowGuestList`, `ChangeSubowners`/`ChangeGuests`, `MayOpenDoor`, `ShowNameDoor`, `ChangeNameDoor` | **feita** (2026-11-24) |
| 3. Limpeza e expulsão | `KickGuest`(×2), `KickGuests`, `DeleteCoins`, `DeleteMoney`, `CleanField`, `CleanHouse`, `ClearHouse`, `CleanHouseField` (libera o `PatchSector` de `map.c`), `PrepareHouseCleanup`, `FinishHouseCleanup` | a fazer; depende do pool de jogadores e dos depots |
| 4. Leilões e aluguéis | `FinishAuctions`, `CollectRents`, `StartAuctions`, `InitHouses` | a fazer; depende do QueryManager e dos jogadores |

- **Destinos Go:**
  - [`internal/game/domain/house`](../../internal/game/domain/house): `Registry` (as áreas e as casas), `House`, `Area`, `Visitor` e as consultas;
  - [`internal/game/interfaces/persistence/housefile`](../../internal/game/interfaces/persistence/housefile): `houseareas.dat` e `houses.dat`;
  - [`internal/game/application/port`](../../internal/game/application/port): `HouseDirectory` (o banco de casas do QueryManager) e `BedUser`;
  - [`internal/game/domain/result`](../../internal/game/domain/result): o enum `RESULT`, que essas funções lançam.
- **Prova:** fatia 1 em [`test/differential/houses_test.go`](../../test/differential/houses_test.go); fatia 2 em [`test/differential/houseowners_test.go`](../../test/differential/houseowners_test.go).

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
