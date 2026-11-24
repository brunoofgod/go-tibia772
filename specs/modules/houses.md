# Módulo original: `houses.c` (casas)

- **Status da spec:** em andamento, **47 funções, 31 KB**. O módulo depende de jogadores, do QueryManager e do mapa, então é portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Modelo, arquivos e consultas** | `THouse`, `THouseArea`, os vetores, `LoadHouseAreas`, `LoadHouses` (com `insertHouses`), `GetHouseArea`, `GetHouse`, `CheckAccessRight`, `IsOwner`, `IsSubowner`, `IsGuest`, `IsInvited`, `GetHouseName`, `GetHouseOwner`, `GetExitPosition` | **feita** (2026-11-24) |
| 2. Donos, listas e portas | `LoadOwners`, `SaveOwners`, `ExitHouses`, `ShowSubownerList`/`ShowGuestList`, `ChangeSubowners`/`ChangeGuests`, `MayOpenDoor`, `ShowNameDoor`, `ChangeNameDoor` | a fazer |
| 3. Limpeza e expulsão | `KickGuest`(×2), `KickGuests`, `DeleteCoins`, `DeleteMoney`, `CleanField`, `CleanHouse`, `ClearHouse`, `CleanHouseField` (libera o `PatchSector` de `map.c`), `PrepareHouseCleanup`, `FinishHouseCleanup` | a fazer; depende do pool de jogadores e dos depots |
| 4. Leilões e aluguéis | `FinishAuctions`, `CollectRents`, `StartAuctions`, `InitHouses` | a fazer; depende do QueryManager e dos jogadores |

- **Destinos Go:**
  - [`internal/game/domain/house`](../../internal/game/domain/house): `Registry` (as áreas e as casas), `House`, `Area`, `Visitor` e as consultas;
  - [`internal/game/interfaces/persistence/housefile`](../../internal/game/interfaces/persistence/housefile): `houseareas.dat` e `houses.dat`;
  - [`internal/game/application/port`](../../internal/game/application/port): `HouseDirectory`, o banco de casas do QueryManager.
- **Prova:** [`test/differential/houses_test.go`](../../test/differential/houses_test.go).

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
