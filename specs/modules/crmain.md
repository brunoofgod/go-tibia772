# Módulo original: `crmain.c` (criaturas)

- **Status da spec:** em andamento. O módulo é a criatura base (`TCreature`): o registro das criaturas no jogo (por ID e por setor), as buscas em volta, o processamento a cada rodada, o dano, o logout, as raças de monstros e as invasões. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Raças** | `TRaceData::TRaceData`, `LoadRace`, `LoadRaces`, `GetRaceName`, `GetRaceOutfit`, `GetRaceNoSummon`, `GetRaceNoConvince`, `GetRaceNoIllusion`, `GetRaceNoParalyze`, `GetRaceSummonCost`, `GetRacePoison`, `GetRaceUnpushable` | **feita** (2026-11-28) |
| **2. Registro e buscas** | `GetCreature` (×2), `IsCreaturePlayer`, `TCreature::SetID`/`DelID`, `SetInCrList`/`DelInCrList`, as cadeias por bloco (`InsertChainCreature`, `DeleteChainCreature`, `MoveChainCreature`), `TFindCreatures` (os três construtores, `initSearch`, `getNext`), as estatísticas de mortes (`Init`, `Add`, `Write`, `ExitKillStatistics`) | **feita** (2026-11-28) |
| 3. A criatura | construtor e destrutor de `TCreature`, `StartLogout`, `LogoutPossible`, `BlockLogout`, `GetHealth`, `GetSpeed`, `Death`, `MovePossible`, os estímulos, `Damage`, `ProcessCreatures`, `ProcessSkills`, `MoveCreatures` | a fazer |
| 4. Invasões | `TAttackWave`, `LoadMonsterRaid`, `LoadMonsterRaids`, `ProcessMonsterRaids`, `InitCr`, `ExitCr` | a fazer |

- **Destinos Go:** [`internal/game/domain/creature`](../../internal/game/domain/creature) (`Outfit`, `Race`, `Races`, `Creature`, `Registry`, `Find`, `KillStatistics`) e [`internal/game/interfaces/persistence/monsterscript`](../../internal/game/interfaces/persistence/monsterscript) (a leitura dos arquivos `.mon`).
- **Prova:** [`test/differential/racefile_test.go`](../../test/differential/racefile_test.go) e [`test/differential/crregistry_test.go`](../../test/differential/crregistry_test.go).

## 1. Fatia 1: raças

`RaceData` são 512 `TRaceData` (336 bytes cada); as raças válidas vão de 1 a 511. `TOutfit` passa para `creature.Outfit` (`player.Outfit` vira um apelido).

| Original | Go | O que faz |
|---|---|---|
| `TRaceData::TRaceData` | `creature.NewRaces` | tudo vazio, a estratégia toda no primeiro alvo (100, 0, 0, 0) e os cadáveres do tipo 0 |
| `LoadRaces` | `monsterscript.Races.LoadAll` | cada arquivo de `MONSTERPATH` com mais de 4 caracteres terminado em `.mon`, na ordem do `readdir`; sem o diretório, o erro e a exceção "Cannot load races" |
| `LoadRace(file)` | `monsterscript.Races.Load` | `RaceNumber = n` (1–511, ainda não definida) e as chaves em qualquer ordem: `Name`, `Article`, `Outfit`, `Corpse` (os dois cadáveres), `Corpses` (homem, mulher), `Blood` (`Blood`, `Slime`, `Bones`, `Fire`, `Energy`), `Experience`, `SummonCost`, `FleeThreshold`, `Attack`, `Defend`, `Armor`, `Poison`, `LoseTarget`, `Strategy` (quatro números), `Flags` (14), `Skills` (nome e seis números), `Talk` (textos, em strings dinâmicas), `Inventory` (tipo, máximo, probabilidade) e `Spells` (`forma (…) -> efeito (…) : intervalo`); a roupa começa como a da raça (n, sem cores) |
| `GetRaceName`, `GetRaceOutfit`, `GetRaceNoSummon`, `GetRaceNoConvince`, `GetRaceNoIllusion`, `GetRaceNoParalyze`, `GetRaceUnpushable`, `GetRaceSummonCost`, `GetRacePoison` | `Races.Name`, `Outfit`, `NoSummon`, … | o campo da raça; com um número inválido, o erro e: nenhum nome, a roupa da raça 1, `true` nas proibições, 0 no custo e no veneno |

### As magias
| Forma | Parâmetros | Efeito | Parâmetros |
|---|---|---|---|
| `Actor` | 1 | `Damage` | 3 |
| `Victim` | 3 | `Field` | 1 |
| `Origin` | 2 | `Healing` | 2 |
| `Destination` | 4 | `Speed`, `Drunken` | 3 |
| `Angle` | 3 | `Strength` | 4 |
| | | `Outfit` | `((roupa), duração)`: o ID, as cores 0–1 e 2–3 empacotadas (ou o tipo do disfarce) e a duração |
| | | `Summon` | 2 |

### Quirks preservados
| Quirk | Onde |
|---|---|
| Uma chave desconhecida é ignorada sem consumir o valor, que vira a próxima "chave" | `LoadRace` |
| Uma flag desconhecida é ignorada | `LoadRace` |
| Nas listas, qualquer símbolo que não é `}` continua a lista | `LoadRace` |
| Um elemento de lista já conta (e fica com o que foi lido) quando a leitura dele falha | `LoadRace` |
| As listas de uma raça redefinida sem nome somam às de antes | `LoadRace` |
| A raça só é "definida" quando ganha um nome | `LoadRace` |
| Um tipo de objeto inválido vira o tipo 0 (com o erro de `setTypeID`) | `LoadRace` |

### Não reproduzido
- Na magia `Outfit` de um disfarce (ID 0), o terceiro parâmetro leva dois bytes de uma variável da pilha que o original não inicializa; aqui fica 0.
- Um nome com 30 bytes ou mais (ou um artigo com mais de 5) estoura o buffer do original.
- A falha de `AddDynamicString` numa fala (só com a tabela cheia).

## 2. Fatia 2: registro e buscas

As criaturas no jogo ficam em três lugares: `HashList` (1.000 listas, pelo ID módulo 1.000, ligadas por `NextHashEntry`), `CreatureList` (em ordem, até `FirstFreeCreature`) e `FirstChainCreature`, uma matriz com o ID da primeira criatura de cada bloco de 16×16 campos (dos blocos 2·`SectorXMin` a 2·`SectorXMax`+1), com as outras ligadas por `NextChainCreature`. Os IDs de monstros e NPCs vêm de `NextCreatureID`, a partir de 0x40000000; os de jogadores são o `CharacterID`. Em Go, `creature.Registry` guarda os três (e `creature.Creature` é a parte de `TCreature` que eles usam).

| Original | Go | O que faz |
|---|---|---|
| `GetCreature(id)` | `Registry.Get` | a criatura do ID na lista do hash (nenhuma com 0) |
| `GetCreature(Object)` | `Registry.GetByObject` | a do `CreatureID` do objeto |
| `IsCreaturePlayer` | `creature.IsPlayerID` | o ID é menor que 0x40000000 |
| `TCreature::SetID(id)` | `Registry.SetID` | o ID dado, ou o próximo de monstro (pulando os que existem, até 16 vezes); entra no começo da lista do hash |
| `TCreature::DelID` | `Registry.DelID` | sai da lista do hash (a primeira com o ID) |
| `SetInCrList` / `DelInCrList` | `Registry.SetInCrList` / `DelInCrList` | entra no fim de `CreatureList`; sai trocada pela última |
| `InsertChainCreature(cr, x, y)` | `Registry.InsertChain` | entra no começo da cadeia do bloco de x/y (0: o da posição) |
| `DeleteChainCreature(cr)` | `Registry.DeleteChain` | sai da cadeia do bloco da posição |
| `MoveChainCreature(cr, x, y)` | `Registry.MoveChain` | muda de cadeia se mudou de bloco |
| `TFindCreatures(rx, ry, cx, cy, mask)`, `(rx, ry, id, mask)`, `(rx, ry, obj, mask)`, `initSearch`, `getNext` | `Registry.FindAround`, `FindNear`, `FindNearObject`, `Find.InitSearch`, `Find.Next` | a busca no retângulo, bloco a bloco (só os blocos do mapa), dos tipos da máscara (1 jogadores, 2 NPCs, 4 monstros); em volta de uma criatura, sem ela |
| `InitKillStatistics`, `AddKillStatistics(atacante, vítima)`, `WriteKillStatistics`, `ExitKillStatistics` | `KillStatistics.Init`, `Add`, `Write` | por raça, as criaturas que os jogadores ("human") mataram e os jogadores que ela matou; a gravação manda (`KillStatisticsOrder`) as raças com contagem, a 0 como "(fire/poison/energy)", e zera |

### Quirks preservados
| Quirk | Onde |
|---|---|
| A busca não olha o andar: acha as criaturas de todos os andares | `getNext` |
| Um bloco fora da matriz registra o erro e usa a primeira célula | as cadeias |
| O erro de criatura NULL das três funções de cadeia é o de `DeleteChainCreature`, com "Übegebene" | as cadeias |
| Uma criatura da cadeia que não existe termina a cadeia (`getNext`: com o erro, passa ao bloco seguinte) | `getNext`, `DeleteChainCreature` |
| Com um ID de jogador repetido, ou 17 de monstro repetidos em seguida, usa o repetido mesmo | `SetID` |
| `DelInCrList` continua a busca depois da troca, mas pula a posição que recebeu a última | `DelInCrList` |
| O nome gravado nas estatísticas é "artigo nome": o `Plural` e o `Capitals` do original mexem noutro buffer | `WriteKillStatistics` |
| Os IDs saem nos erros com sinal (`%d`) | `SetID`, `DelID` |

### Não reproduzido
- Uma raça fora de 0–511 em `AddKillStatistics` (o original lê fora do vetor).
- Um artigo e um nome com 30 bytes ou mais juntos, que estouram a entrada das estatísticas.

### Emulador
- A matriz das cadeias é criada como em `InitCr` (o construtor de `matrix<unsigned long>` e o ponteiro em `FirstChainCreature`). Stub novo: `KillStatisticsOrder` (registra os nomes e as duas contagens).

## 3. Dependências
- **Chama:** o leitor de script (`TReadScriptFile`), `setTypeID` (objects.c), `GetSkillByName` (crskill.c), `AddDynamicString` (strings.c), `TOutfit::load` (dbfuncs.c), `opendir`/`readdir`.
- **É chamado por:** `InitCr` (a carga), os monstros e as invocações (crnonpl.c, magic.c), `TSkillBase::SetSkills` (os skills da raça); o registro e as buscas, por quase todo o jogo (movimento, combate, magias, envios).

## 4. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CRM-1 | **Raças:** 240 casos, em 3 pedaços, cada um com até 6 arquivos (às vezes não `.mon`, só `.mon` ou sem o diretório) de raças sorteadas com as chaves em ordem aleatória e maiúsculas misturadas: nomes com Latin-1, roupas e disfarces, cadáveres (às vezes tipos inválidos), cada sangue, os oito números, a estratégia, flags conhecidas e desconhecidas, skills, falas (vazias e com Latin-1), inventário e magias de cada forma e efeito; um em cada cinco com um erro (sem `RaceNumber`, número inválido, raça repetida, sangue, skill, forma ou efeito desconhecido, intervalo 0, chave desconhecida, símbolo errado). Compara a exceção, os erros, os `print`, as 512 raças inteiras (com cada skill, fala, objeto e magia) e, depois, 40 consultas de raça com números válidos e inválidos. Cobertura: 100%, menos a falha de `AddDynamicString` | L2 | pass |
| Mutação | 72 mutações: a estratégia e os cadáveres iniciais, a faixa das raças, o texto do erro e o que cada consulta devolve com um número inválido, cada campo devolvido; a extensão `.mon` e o tamanho, a parada no primeiro erro, o erro do diretório; o `print`, `RaceNumber`, a faixa, a raça repetida, a roupa inicial, o fechamento; cada chave e o campo que ela grava, a ordem dos dois cadáveres, cada sangue, a ordem da estratégia, o fim das listas, o skill desconhecido e a ordem dos seis números, a fala contada antes de lida, o objeto e a ordem do máximo e da probabilidade, a magia contada antes de lida, as flags (pares trocados, o liga-desliga), o número de parâmetros de cada forma e efeito, a seta, a roupa empacotada e o disfarce, a duração, o intervalo 0. **69 de 69 não equivalentes detectadas**, uma depois de reforçar o gerador (flags separadas por `;`). Equivalentes: a checagem de identificador (o `getIdentifier` dá o mesmo erro) e dois dos `setTypeID` repetidos (depois do primeiro o tipo já é válido) | L2 | pass |
| CRM-2 | **Registro e buscas:** 40 mundos com 250 operações (10.000), em 2 pedaços, com criaturas de cada tipo (e um tipo que nenhuma máscara pega) em posições dentro e fora dos setores e em (0, 0): `SetID` com IDs de jogador (repetidos), de monstro (com `NextCreatureID` em cima dos que existem) e de novo; `DelID` de quem está, de quem não está e na mesma lista do hash; `SetInCrList` e `DelInCrList` (com repetidos); `InsertChainCreature` (com 0 e com x/y), `DeleteChainCreature` e `MoveChainCreature` (inclusive NULL e para fora do mapa); uma criatura que sai do hash dentro de uma cadeia; `GetCreature` por ID (0, de jogador, de monstro, que não existem) e por objeto; `IsCreaturePlayer`; as três buscas (raios até 19, cada máscara, criatura e objeto que não existem) até o fim e de novo com `initSearch`; e as estatísticas (as quatro funções, com "human" atacando e morrendo). Compara as chamadas, os erros e, depois de cada operação, `HashList` inteira, `CreatureList`, `NextCreatureID`, `FirstChainCreature` inteira, cada criatura (ID e próxima da cadeia), as estatísticas e o mapa. Cobertura das duas fatias: 100%, menos a raça fora da faixa | L2 | pass |
| Mutação (fatia 2) | 61 mutações: o limite dos IDs de jogador, o tamanho do hash, a origem, o tamanho, os limites e a célula de erro da matriz e a ordem de linhas e colunas; o ID 0 e a busca na lista do hash; em `SetID` o erro de ID já dado, o repetido de jogador, a ordem do próximo ID, os 16 repetidos e o avanço; a entrada no hash e as duas saídas de `DelID` com os seus erros (e o ID com sinal); a entrada e a troca de `CreatureList` e a busca que continua; em `InsertChainCreature` os dois eixos 0, o encadeamento e o bloco; em `DeleteChainCreature` a cabeça, o erro de criatura que não existe, a religação e o erro final; as duas condições e a saída de `MoveChainCreature`; a máscara dos NPCs, a criatura pulada, o fim de uma busca que não começa, as coordenadas do objeto, o retângulo, o bloco inicial, o reinício, os limites dos blocos e do mapa, a criatura que não existe, os limites do retângulo e as máscaras; "human", os dois contadores, a raça sem uma das contagens, o nome da raça 0, "artigo nome", a ordem das contagens e o zerar. **59 de 59 não equivalentes detectadas**, cinco depois de reforçar o gerador (o bloco logo depois do fim da matriz, `NextCreatureID` passando de 0xffffffff, a lista do hash de 0xffffffff, a busca recomeçada em volta da criatura pulada, 17 IDs de monstro repetidos, `DeleteChainCreature` de quem não está numa cadeia, a criatura que sai do hash dentro de uma cadeia). Equivalentes: terminar a busca de uma criatura que não existe e a checagem de busca terminada (a busca de estado zerado e a terminada devolvem 0 do mesmo jeito) | L2 | pass |
