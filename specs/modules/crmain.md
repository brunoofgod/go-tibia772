# Módulo original: `crmain.c` (criaturas)

- **Status da spec:** em andamento. O módulo é a criatura base (`TCreature`): o registro das criaturas no jogo (por ID e por setor), as buscas em volta, o processamento a cada rodada, o dano, o logout, as raças de monstros e as invasões. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Raças** | `TRaceData::TRaceData`, `LoadRace`, `LoadRaces`, `GetRaceName`, `GetRaceOutfit`, `GetRaceNoSummon`, `GetRaceNoConvince`, `GetRaceNoIllusion`, `GetRaceNoParalyze`, `GetRaceSummonCost`, `GetRacePoison`, `GetRaceUnpushable` | **feita** (2026-11-28) |
| 2. Registro e buscas | `GetCreature` (×2), `IsCreaturePlayer`, `TCreature::SetID`/`DelID`, `SetInCrList`/`DelInCrList`, as cadeias por setor (`InsertChainCreature`, `DeleteChainCreature`, `MoveChainCreature`), `TFindCreatures`, `ProcessCreatures`, `ProcessSkills`, `MoveCreatures`, as estatísticas de mortes | a fazer |
| 3. A criatura | construtor e destrutor de `TCreature`, `StartLogout`, `LogoutPossible`, `BlockLogout`, `GetHealth`, `GetSpeed`, `Death`, `MovePossible`, os estímulos, `Damage` | a fazer |
| 4. Invasões | `TAttackWave`, `LoadMonsterRaid`, `LoadMonsterRaids`, `ProcessMonsterRaids`, `InitCr`, `ExitCr` | a fazer |

- **Destinos Go:** [`internal/game/domain/creature`](../../internal/game/domain/creature) (`Outfit`, `Race`, `Races`) e [`internal/game/interfaces/persistence/monsterscript`](../../internal/game/interfaces/persistence/monsterscript) (a leitura dos arquivos `.mon`).
- **Prova:** [`test/differential/racefile_test.go`](../../test/differential/racefile_test.go).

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

## 2. Dependências
- **Chama:** o leitor de script (`TReadScriptFile`), `setTypeID` (objects.c), `GetSkillByName` (crskill.c), `AddDynamicString` (strings.c), `TOutfit::load` (dbfuncs.c), `opendir`/`readdir`.
- **É chamado por:** `InitCr` (a carga), os monstros e as invocações (crnonpl.c, magic.c), `TSkillBase::SetSkills` (os skills da raça).

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CRM-1 | **Raças:** 240 casos, em 3 pedaços, cada um com até 6 arquivos (às vezes não `.mon`, só `.mon` ou sem o diretório) de raças sorteadas com as chaves em ordem aleatória e maiúsculas misturadas: nomes com Latin-1, roupas e disfarces, cadáveres (às vezes tipos inválidos), cada sangue, os oito números, a estratégia, flags conhecidas e desconhecidas, skills, falas (vazias e com Latin-1), inventário e magias de cada forma e efeito; um em cada cinco com um erro (sem `RaceNumber`, número inválido, raça repetida, sangue, skill, forma ou efeito desconhecido, intervalo 0, chave desconhecida, símbolo errado). Compara a exceção, os erros, os `print`, as 512 raças inteiras (com cada skill, fala, objeto e magia) e, depois, 40 consultas de raça com números válidos e inválidos. Cobertura: 100%, menos a falha de `AddDynamicString` | L2 | pass |
| Mutação | 72 mutações: a estratégia e os cadáveres iniciais, a faixa das raças, o texto do erro e o que cada consulta devolve com um número inválido, cada campo devolvido; a extensão `.mon` e o tamanho, a parada no primeiro erro, o erro do diretório; o `print`, `RaceNumber`, a faixa, a raça repetida, a roupa inicial, o fechamento; cada chave e o campo que ela grava, a ordem dos dois cadáveres, cada sangue, a ordem da estratégia, o fim das listas, o skill desconhecido e a ordem dos seis números, a fala contada antes de lida, o objeto e a ordem do máximo e da probabilidade, a magia contada antes de lida, as flags (pares trocados, o liga-desliga), o número de parâmetros de cada forma e efeito, a seta, a roupa empacotada e o disfarce, a duração, o intervalo 0. **69 de 69 não equivalentes detectadas**, uma depois de reforçar o gerador (flags separadas por `;`). Equivalentes: a checagem de identificador (o `getIdentifier` dá o mesmo erro) e dois dos `setTypeID` repetidos (depois do primeiro o tipo já é válido) | L2 | pass |
