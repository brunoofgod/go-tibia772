# Módulo original: `crnonpl.c` (os monstros e os NPCs)

- **Status da spec:** em andamento. O módulo são as criaturas que não são jogadores (`TNonplayer`): os NPCs (`TNPC`, que conversam pelas regras do arquivo `.npc`), os monstros (`TMonster`, com a IA de andar, atacar, fugir, empurrar caixas e criaturas) e os ninhos de onde os monstros nascem (`Monsterhome`, de `monster.db`). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. O banco de comportamento** | `NewNode` (×2), `DeleteNode`, `TCondition::set`/`clear`, `TAction::set`/`clear`, `TBehaviour` (construtor, destrutor, `addCondition`, `addAction`), `TBehaviourDatabase::TBehaviourDatabase`, `readValue`, `readFactor`, `readTerm` | **feita** (2026-12-01) |
| 2. Reagir | `TBehaviourDatabase::evaluate`, `TBehaviourDatabase::react` | a fazer |
| 3. Os NPCs | `TNonplayer`, `TNPC` (construtor, destrutor, `TalkStimulus`, `IdleStimulus`, `CreatureMoveStimulus`, `DamageStimulus`, `MovePossible`, `GiveTo`, `GetFrom`, `GiveMoney`, `GetMoney`, `Enqueue`, `TurnToInterlocutor`, `ChangeState`), `ChangeNPCState`, `InitNPCs` | a fazer |
| 4. Os monstros | `TMonster` (construtor, destrutor, `CreatureMoveStimulus`, `DamageStimulus`, `MovePossible`, `IsPeaceful`, `CanKickBoxes`, `KickBoxes`, `KickCreature`, `Convince`, `SetTarget`, `GetMaster`), `CreateMonster`, `ConvinceMonster`, `ChallengeMonster` | a fazer |
| 5. A IA dos monstros | `TMonster::IdleStimulus` | a fazer |
| 6. Os ninhos | `StartMonsterhomeTimer`, `LoadMonsterhomes`, `ProcessMonsterhomes`, `NotifyMonsterhomeOfDeath`, `MonsterhomeInRange`, `InitNonplayer`, `ExitNonplayer` | a fazer |

- **Destino Go:** [`internal/game/domain/npc`](../../internal/game/domain/npc) (o banco de comportamento e os NPCs) e [`internal/game/domain/monster`](../../internal/game/domain/monster) (os monstros e os ninhos).
- **Prova:** [`test/differential/npcbehaviour_test.go`](../../test/differential/npcbehaviour_test.go) (fatia 1).

## 1. Fatia 1: o banco de comportamento

Em [`behaviour.go`](../../internal/game/domain/npc/behaviour.go). O bloco `Behaviour = { … }` de um `.npc` é uma lista de regras `condições -> ações`, compilada uma vez na carga do NPC. As expressões viram árvores de `Node`. No original os nós saem de um `store<TNode,256>` (`NodeTable`) e os textos da tabela de strings dinâmicas; aqui são ponteiros e strings do Go. O coletor faz o papel de `DeleteNode`, `TCondition::clear`, `TAction::clear` e `~TBehaviour`, e os `vector` do original viram fatias.

| Original | Go | O que faz |
|---|---|---|
| `TBehaviourDatabase(script)` | `npc.NewBehaviourDatabase` | lê `{`, e cada regra até o `}`: as condições separadas por vírgula, `->`, e as ações separadas por vírgula. Uma regra que começa por `->` não tem condições |
| (as condições) | `readConditions` | `"texto"` (1); uma propriedade (2: `address` 1, `busy` 2, `vanish` 3, `male` 4, `female` 5, `knight` 6, `paladin` 7, `sorcerer` 8, `druid` 9, `premium` 10, `promoted` 11, `pzblock` 12, `nonpvp` 13, `pvpenforced` 14); `%n` com n de 1 a 3 (3; senão "illegal ordinal number"); `!` (5); senão uma comparação `termo op termo` (4: `<` 1, `>` 2, `=` 3, `<>` 4, `<=` 5, `>=` 6; sem o operador, "relational operator expected"); depois, `,` ou `->` (senão "'->' expected") |
| (as ações) | `readActions`, `readAction` | `"texto"` (1); `Topic`, `Price`, `Amount`, `Type`, `Data` `= termo` (2, com 1, 2, 3, 4, 6); `HP = termo` (3, 2); `SetQuestValue(a, b)` (4, 3); `EffectMe`, `EffectOpp`, `Profession`, `TeachSpell`, `Summon`, `Create`, `Delete` `(a)` (5, 1 a 7); `CreateMoney`, `DeleteMoney`, `Queue` (6, 1 a 3); `Idle` (7, 1); `Burning`, `Poison` `(a, b)` (8, 18 e 17); `*` (9: sem regra anterior, "no previous pattern"); `Teleport`, `StartPosition` `(x, y, z)` (10, 1 e 2); `NOP` (nada); outro nome, "unknown identifier"; outro token, "illegal action" |
| `readTerm`, `readFactor` | `readTerm`, `readFactor` | a soma de fatores com `+` (7) e `-` (8), e o produto de valores com `*` (9), associando à esquerda |
| `readValue` | `readValue` | um número (11), `%n` (10), `Topic` (12), `Price` (13), `Amount` (14), `Level`, `MagLevel`, `HP`, `Burning`, `Poison` (15, com 0, 1, 2, 18, 17), `Count(t)` (16), `CountMoney` (17), `Type` (18), `Data` (19), `SpellKnown(t)` (20), `SpellLevel(t)` (21), `Random(a, b)` (22), `QuestValue(t)` (23); outro nome, "unknown value"; outro especial, "illegal character"; outro token, "illegal value". Passa do valor (e do `)`) |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| Um identificador de condição que não é uma propriedade é lido como o começo de uma comparação (`Topic=1`, `CountMoney>=Price`) | `readConditions` |
| `%n` no começo de uma condição é sempre a condição do número: `%1 < 5` dá "'->' expected" | `readConditions` |
| As atribuições (`Topic=…`) não passam do último token; as outras ações passam | `readAction` |
| Os nomes são comparados sem distinção de maiúsculas (o léxico põe os identificadores em minúsculas) | todo o banco |

### Não reproduzido (fatia 1)
| Diferença | Por quê |
|---|---|
| A tabela de strings dinâmicas cheia (`AddDynamicString` falha) | os textos são strings do Go |
| Os nós não usados de um banco que falhou ficam no `NodeTable` (vazamento) | o coletor |
| Os erros de `TCondition::set` e `TAction::set` (tipo inválido, dado NULL) | o construtor nunca os causa |

### Emulador (fatia 1)
- **O que o teste monta:** o `NodeTable` vazio, como em `InitNonplayer`, e os blocos sorteados no sistema de arquivos falso.
- **O que os blocos sorteiam:**
  - de 0 a 11 regras, às vezes sem condições;
  - todas as condições, ações, variáveis e funções, com as maiúsculas misturadas e as expressões aninhadas;
  - às vezes um token inserido, apagado ou trocado (parênteses, vírgulas, setas, coordenadas, sequências de bytes, `%`, `%0`, `%7`, nomes desconhecidos).
- **O que o teste compara:** a exceção do léxico, ou as regras inteiras: as condições, as ações com os textos (lidos com `GetDynamicString`), os números e as árvores das expressões.

## 2. Dependências
- **Chama:** o léxico (`TReadScriptFile`, script.c), as strings dinâmicas (strings.c).
- **É chamado por:** a carga dos NPCs (`TNPC::TNPC`, fatia 3).

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| NPL-1 | **O banco de comportamento:** 1.500 blocos sorteados (cerca de 30% com erro), em 2 pedaços. Cobertura de `behaviour.go`: 96% no modo curto (os ramos restantes são erros raros no sorteio) | L2 | pass |
| Mutação (fatia 1) | 24 mutantes de `behaviour.go` (o fim do bloco, a regra sem condições, o número da condição, os operadores, os lados da comparação, as propriedades, a regra anterior, o NOP, passar da atribuição, as ações sem argumentos, o HP, o Burning e o Poison, o terceiro argumento, o + e o -, a ordem do *, o fator, as propriedades e as funções dos valores, o %n, o erro do especial, passar do valor). **23 detectados.** Não detectado: aceitar `%4` numa condição (o sorteio estraga com `%0` e `%7`) | L2 | pass |
