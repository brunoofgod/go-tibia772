# Módulo original: `dbfuncs.c` (arquivos de personagem)

- **Status da spec:** **feito** (2026-11-24). 9 funções, 7,8 KB: **9 de 9 `verified`**.
- **Destinos Go:**
  - [`internal/game/domain/player`](../../internal/game/domain/player): `Data` (`TPlayerData`), `Skill`, `Outfit`;
  - [`internal/game/interfaces/persistence/characterfile`](../../internal/game/interfaces/persistence/characterfile): o arquivo `.usr` (`Load`, `Save`, `Exists`, `Unlink`, `Path`);
  - [`internal/game/interfaces/persistence/objectscript`](../../internal/game/interfaces/persistence/objectscript): as listas de objetos em texto e binário, que antes ficavam em `sectorfile` e agora são usadas também pelo inventário e pelos depots.
- **Prova:** [`test/differential/characterfile_test.go`](../../test/differential/characterfile_test.go).

## 1. Responsabilidade
Lê e grava os dados persistentes de um personagem: nome, raça, vocação, aparências, posições, habilidades, feitiços, quests, mortes injustificadas, inventário e depots. Os arquivos ficam em `USERPATH/<id % 100>/<id>.usr`.

## 2. `TPlayerData` (7.628 bytes)
Os deslocamentos vêm do DWARF; o `dwarf_dump` agora decodifica o uleb128 dos membros.

- **Arquivo `.usr`:** raça, aparências, datas, posições, vocação, fim da marca de assassino, as 25 habilidades (14 arrays de 25 `int`), 256 feitiços, 500 valores de quest, 20 mortes, o inventário e os 9 depots. O inventário e os depots ficam no formato binário de `world.Store.LoadObjects`.
- **Só em memória:** conta, sexo, direitos, guilda, VIPs e os controles de chat e muting, usados pelo pool de jogadores de `crplayer.c`. Estão em `player.Data`, mas ainda sem uso.

## 3. O arquivo `.usr`
```
ID              = 123
Name            = "Bubble"
Race            = 1
Profession      = 0
OriginalOutfit  = (128,78-69-58-76)
CurrentOutfit   = (0,3031)
LastLogin       = 1147950000
LastLogout      = 1147951000
StartPosition   = [32097,32219,7]
CurrentPosition = [32097,32219,7]
PlayerkillerEnd = 0

Skill = (0,8,8,1,0,0,0,0,0,0,0,4200,100,100,0)

Spells      = {1,2}
QuestValues = {(1,5),(3,7)}
Murders     = {}

Inventory   = {1 Content={3355},
               3 Content={1987 Content={3031 Amount=100}}}

Depots      = {0 Content={2594}, 
               2 Content={…}}
```
- **Ordem dos campos:** só ela é conferida, não os nomes.
- **`Outfit`:** `(id, cabeça-corpo-pernas-pés)`; com id 0, `(0, tipo de objeto)`, que é um disfarce.
- **`Skill`:** o número e os 14 valores, na ordem de `player.Skill`. Uma habilidade sem linha fica com `Minimum = INT_MIN` e não é gravada.
- **Limites:** habilidade de 0 a 24, feitiço de 0 a 255 e quest de 0 a 499, senão é erro. Um elemento de `QuestValues` que não começa com `(` dá "'(' expected".
- **`Murders`:** uma janela das últimas 20 mortes; cada valor lido empurra os outros. Ao gravar, só saem as mortes dos últimos 30 dias (`time()` − 2.592.000).
- **Fim do arquivo:** qualquer coisa depois dos depots dá "end of file expected".
- **Personagem sem arquivo:** recebe os valores de personagem novo (raça 1, tudo zerado, habilidades sem valor).

## 4. Quirks preservados
| Quirk | Onde |
|---|---|
| Um erro no arquivo registra "Kann Gegenstände des Spielers … nicht laden", descarta inventário e depots e **devolve sucesso**: o que foi lido antes do erro fica | `LoadPlayerData` |
| O destrutor do leitor roda antes do `catch`: "Datei ist noch offen" sai antes da mensagem de erro | `LoadPlayerData` |
| Os valores de habilidade, quest e mortes que não estão no arquivo ficam como estavam na `TPlayerData`, exceto o `Minimum` | `LoadPlayerData` |
| Uma morte é empurrada antes de o número ser conferido | `LoadPlayerData` |
| No inventário os itens são separados por `,` e, nos depots, por `, ` (com espaço), antes da quebra de linha | `SavePlayerData` |
| Uma falha ao gravar registra o erro e apaga o arquivo | `SavePlayerData` |

## 5. Não reproduzido
- **Estouro de nome:** um nome com 30 bytes ou mais estoura `TPlayerData::Name`.
- **Depot fora de 0..8:** escreve fora de `TPlayerData`; o Go ignora esse depot.
- **Slot NULL:** não existe em Go.

## 6. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| DBF-1 | **1.000 arquivos `.usr` aleatórios**, carregados numa `TPlayerData` já preenchida, e depois gravados. Incluem nomes de campo trocados, sequências de cor curtas, disfarces, habilidades repetidas, mortes no limite exato de 30 dias e fora dele, inventário e depots com objetos aninhados, cada erro (habilidade 25, feitiço 256, quest 500, `(` faltando, sobra no fim, tipo ou atributo de objeto inválido), arquivo ausente, slot sem personagem, falha ao criar o arquivo e inventário truncado ("buffer empty" ao gravar). Compara o retorno, os logs, todos os campos da `TPlayerData` (com os bytes do inventário e dos depots) e o `.usr` gravado byte a byte. `PlayerDataExists` e `UnlinkPlayerData` também são conferidos | L2 | pass |
| Cobertura | 100% de `characterfile` sob o L2, a não ser um ramo impossível (erro de leitura do binário no meio de um objeto) | L2 | pass |
| Mutação | 18 mutações: valores de personagem novo, a janela de 30 dias e o limite dela, o empurrão das mortes, os limites de feitiço, quest e habilidade, habilidade sem valor, quest 0, o descarte do inventário, a ordem do destrutor, o arquivo apagado, o separador dos depots, o fim do inventário, o disfarce, o nome, o fim do arquivo e a posição. **18 de 18 detectadas**; 2 só depois de reforçar o gerador | L2 | pass |
