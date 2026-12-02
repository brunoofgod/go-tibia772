# Módulo original: `crnonpl.c` (os monstros e os NPCs)

- **Status da spec:** completa (2026-12-02). O módulo são as criaturas que não são jogadores (`TNonplayer`): os NPCs (`TNPC`, que conversam pelas regras do arquivo `.npc`), os monstros (`TMonster`, com a IA de andar, atacar, fugir, empurrar caixas e criaturas) e os ninhos de onde os monstros nascem (`Monsterhome`, de `monster.db`). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. O banco de comportamento** | `NewNode` (×2), `DeleteNode`, `TCondition::set`/`clear`, `TAction::set`/`clear`, `TBehaviour` (construtor, destrutor, `addCondition`, `addAction`), `TBehaviourDatabase::TBehaviourDatabase`, `readValue`, `readFactor`, `readTerm` | **feita** (2026-12-01) |
| **2. Reagir** | `TBehaviourDatabase::evaluate`, `TBehaviourDatabase::react` | **feita** (2026-12-01) |
| **3a. A conversa e o comércio** | `TNPC::TalkStimulus`, `IdleStimulus`, `CreatureMoveStimulus`, `DamageStimulus`, `MovePossible`, `GiveTo`, `GetFrom`, `GiveMoney`, `GetMoney`, `Enqueue`, `TurnToInterlocutor`, `ChangeState`, `ChangeNPCState` | **feita** (2026-12-01) |
| **3b. A carga dos NPCs** | `TNonplayer` (construtor, destrutor, `SetInList`, `DelInList`), `TNPC` (construtor, destrutor), `InitNPCs` | **feita** (2026-12-01) |
| **4a. Os monstros** | `TMonster` (construtor, destrutor, `CreatureMoveStimulus`, `DamageStimulus`, `IsPeaceful`, `CanKickBoxes`, `Convince`, `SetTarget`, `GetMaster`), `CreateMonster`, `ConvinceMonster`, `ChallengeMonster` | **feita** (2026-12-01) |
| **4b. Andar e empurrar** | `TMonster::MovePossible`, `KickBoxes`, `KickCreature` | **feita** (2026-12-01) |
| **5. A IA dos monstros** | `TMonster::IdleStimulus` | **feita** (2026-12-02) |
| **6. Os ninhos** | `StartMonsterhomeTimer`, `LoadMonsterhomes`, `ProcessMonsterhomes`, `NotifyMonsterhomeOfDeath`, `MonsterhomeInRange`, `InitNonplayer`, `ExitNonplayer` | **feita** (2026-12-02) |

- **Destino Go:** [`internal/game/domain/npc`](../../internal/game/domain/npc) (o banco de comportamento, os NPCs e a lista dos nonplayers), [`internal/game/interfaces/persistence/npcscript`](../../internal/game/interfaces/persistence/npcscript) (o arquivo `.npc` e `InitNPCs`) e [`internal/game/domain/monster`](../../internal/game/domain/monster) (os monstros e os ninhos).
- **Prova:** [`test/differential/npcbehaviour_test.go`](../../test/differential/npcbehaviour_test.go) (fatia 1), [`npcreact_test.go`](../../test/differential/npcreact_test.go) (fatia 2), [`npcconv_test.go`](../../test/differential/npcconv_test.go) (fatia 3a), [`npcload_test.go`](../../test/differential/npcload_test.go) (fatia 3b), [`monster_test.go`](../../test/differential/monster_test.go) (fatia 4a), [`monstermove_test.go`](../../test/differential/monstermove_test.go) (fatia 4b), [`monsteridle_test.go`](../../test/differential/monsteridle_test.go) (fatia 5), [`monsterhome_test.go`](../../test/differential/monsterhome_test.go) (fatia 6).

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

## 1a. Fatia 2: reagir

Em [`react.go`](../../internal/game/domain/npc/react.go). O `npc.NPC` tem a parte de `TNPC` que a conversa usa (o estado, o interlocutor, as variáveis `Topic`, `Price`, `Amount`, `Type`, `Data` e a rodada em que as falas terminam). O resto do mundo é o `npc.ReactEnv`.

| Original | Go | O que faz |
|---|---|---|
| `evaluate(npc, nó, números)` | `BehaviourDatabase.Evaluate` | calcula a expressão: as comparações dão 0 ou 1, `+ - *` em int32 (a esquerda antes da direita), `%n` é o n-ésimo número da fala (não lido: o erro e 0), as variáveis do NPC, `Level`, `MagLevel` e `HP` (`TSkill::Get`), `Poison` e `Burning` (`TimerValue`), `Count(t)` (`CountInventoryObjects` com `Data`), `CountMoney`, `SpellKnown`, `SpellLevel`, `Random`, `QuestValue`. Sem o nó, os números, o NPC ou o interlocutor (um jogador), o erro e 0 |
| `react(npc, fala, situação)` | `BehaviourDatabase.React` | entre as regras cujas condições todas valem (na ordem, parando na primeira que falha), a de mais condições (a primeira, no empate); `!` escolhe a regra na hora. Fora da situação "busy" (3), zera o `Topic`. Executa as ações; se falou, `ToDoWait` do atraso total, `ToDoStart` e, fora de "busy", o fim das falas em `RoundNr + atraso/1000` |
| (as condições) | `React`, `property` | o texto com `SearchForWord` a partir de onde o anterior parou; a propriedade (`address`: as situações 1 e 2; `busy`: 3; `vanish`: 4; o sexo; a vocação efetiva; a conta premium (direito 0); promovido: a vocação real acima de 9; `pzblock`: a rodada antes de `EarliestProtectionZoneRound`; o tipo de mundo); `%n` com `SearchForNumber`, lido com `strtol` (teto 500); a comparação diferente de 0 |
| (as ações) | `act`, `function` | a fala (`%N` o nome, `%A` a quantidade, `%P` o preço, `%T` a hora "h:mm am/pm"; outra letra some): `ToDoWait` do atraso e `ToDoTalk`, e o atraso cresce 3100 + 100·(tamanho/2) ms; as variáveis; `HP` (`TSkill::Set`; com a vida a 0, o erro e `Death`); `SetQuestValue`; `EffectMe`, `EffectOpp`, `Profession`, `TeachSpell`, `Summon` (raça de 1 a 511 com nome: `SearchFreeField` a 2 campos, `new TMonster` e o efeito 11), `Create` (`GiveTo` de `Amount`), `Delete` (com `Amount`: o `Log` "npc" e `DeleteAtCreature`, com o `RESULT` virando o erro); `CreateMoney` (`GiveTo` das moedas de 10000, 100 e 1), `DeleteMoney` (`GetMoney`), `Queue` (`Enqueue`); `Idle`; `Burning` e `Poison` (`SetTimer`, se o ciclo é 0 ou passa do atual, e a origem do dano zerada); `*` (as ações da regra anterior, no lugar das que faltam); `Teleport` (`Move`, com o `RESULT` virando o erro) e `StartPosition` (a posição de início e `SaveData`) |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| Depois de `"palavra$"`, a busca continua um caractere adiante (o `strlen` conta o `$`); depois de `%n`, continua só um caractere depois do começo do número | `React` |
| `Idle` antes de qualquer fala muda o estado na hora e conta como fala; na saudação da fila (situação 2) é o erro "reagiert nicht auf Anrede" | `act` |
| `Idle` depois de uma fala põe o estado 4 e pede `ToDoChangeState(1)` | `act` |
| Cada fala espera o atraso acumulado (1000, depois 1000 + 3100 + …), e o fim espera o total de novo | `React`, `act` |
| O `Random(a, b)` calcula `b` antes de `a` | `Evaluate` |
| `*` larga as ações que vêm depois dele | `React` |
| O resultado de `SearchFreeField` no `Summon` é ignorado | `function` |
| O texto longo (mais de 256 bytes) larga a fala e mostra só os 20 primeiros bytes no erro | `act` |

### Não reproduzido (fatia 2)
| Diferença | Por quê |
|---|---|
| Depois de `"palavra$"` no fim da fala, o original continua a busca depois do fim (na memória que vem depois); aqui, no fim | memória fora da fala |
| Uma fala `""` do NPC é o texto NULL no original (`strlen(NULL)`) | o banco do teste não tem |
| Um `RESULT` de `ToDoWait`, `ToDoTalk` ou `ToDoStart` sai de `react` | os ToDo do NPC não lançam aqui |

### Emulador (fatia 2)
- **O mundo:** o das magias, com um NPC sintético na memória do emulador (o nome, a posição, o objeto e os campos da conversa) e um banco de regras compilado nos dois lados. As condições são feitas para casar com as falas sorteadas, e o banco muda a cada 40 falas. As raças 1 a 5 têm nome.
- **Os stubs:** `ToDoWait`, `ToDoTalk`, `ToDoStart`, `ToDoChangeState`, `TNPC::GiveTo`, `GetMoney` e `Enqueue`, `LearnSpell`, `SaveData`, `CountInventoryMoney`, `DeleteAtCreature` (às vezes lançando), o construtor de `TMonster` e `GetTime`.
- **O sorteio, a cada fala:** o interlocutor (às vezes ninguém), o sexo, a rodada, a zona de proteção, a vida, o veneno e o fogo, o tipo de mundo, a conta premium, as vocações, as magias conhecidas, o inventário, as missões, o dinheiro, o `Move`, a hora e a situação.
- **O que o teste compara:** as chamadas, os erros, os `Log`, os campos do NPC, o interlocutor e os skills dele (vida, veneno, fogo).
- **Detalhe do mundo de teste:** o virtual `Death` do jogador cai no `TCreature::Death`, porque as criaturas do teste têm a vtable de `TCreature`.

## 1b. Fatia 3a: a conversa e o comércio

Em [`npc.go`](../../internal/game/domain/npc/npc.go). O `npc.NPC` ganha a fila de quem espera (`Queue`: o ID e a fala; no original, dois `vector<unsigned long>` com as strings dinâmicas) e o banco de regras. Os estados (`TNonplayer::State`): 0 dormindo, 1 parado, 3 conversando, 4 saindo (a última fala). O resto do mundo é o `npc.NPCEnv`.

| Original | Go | O que faz |
|---|---|---|
| `TalkStimulus(quem, fala)` | `NPC.TalkStimulus` | a fala do próprio NPC é ignorada; sem a fala, o erro. Quem fala com um NPC que não conversa e não tem fila começa a conversa: `ToDoClear`, conversando, o interlocutor, a rodada da última fala, `react` (saudação) e, se ainda conversa, vira para ele. A fala do interlocutor continua a conversa (a rodada e `react`); a de outro é a de quem espera (`react` "busy" com ele como interlocutor por um momento) |
| `IdleStimulus()` | `NPC.IdleStimulus` | conversando: o interlocutor calado há mais de 30 rodadas some (`react` "vanish" com a fala vazia, parado); senão espera 2 s. Parado: atende o primeiro da fila (`react` com a fala dele, ou o erro sem a criatura) até alguém ficar conversando (vira para ele); depois, com o `LockToDo` não faz nada; sem jogadores a até 10 campos dorme; senão tenta até 10 passos (`rand() % 4`: x−1, x+1, y−1, y+1), anda (`ToDoGo`, com o `RESULT` virando o erro) e espera 2 s |
| `CreatureMoveStimulus(id, tipo)` | `NPC.CreatureMoveStimulus` | quem está na fila (todos, se é o próprio NPC que anda) perde o lugar se sumiu (tipo 0) ou saiu de perto (4 campos em x, 3 em y, o mesmo andar). Conversando ou saindo, se é o interlocutor (ou o próprio NPC): sem ele, o erro, parado e `ToDoYield`; vira para ele (se não sumiu); conversando, se sumiu ou saiu de perto, `react` "vanish", parado e `ToDoYield`. Dormindo, acorda (`ToDoYield`) com quem anda |
| `DamageStimulus` | `NPC.DamageStimulus` | nada |
| `MovePossible(x, y, z, …)` | `NPC.MovePossible` | o chão (`BANK`) sem `UNPASS` nem `AVOID`, a até `Radius` da posição de início em x e y, no mesmo andar, fora das casas |
| `TurnToInterlocutor()` | `NPC.TurnToInterlocutor` | `Rotate` para o eixo em que o interlocutor está mais longe (no empate, x): 0 norte, 1 leste, 2 sul, 3 oeste |
| `GiveTo(tipo, n)` | `NPC.GiveTo` | o `Log` "npc" e `CreateAtCreature` no interlocutor: os empilháveis em pilhas de até 100, os outros um a um com o `Data` do NPC. O tipo 0 ou sem nome é o erro; um `RESULT` interrompe e vira o erro |
| `GetFrom(tipo, n)` | `NPC.GetFrom` | o `Log` e `DeleteAtCreature` com o `Data` (o `RESULT` vira o erro) |
| `GiveMoney(n)`, `GetMoney(n)` | `NPC.GiveMoney`, `NPC.GetMoney` | as moedas dos significados 3 (10000), 2 (100) e 1; `GetMoney` conta as do interlocutor, troca com `CalculateChange`, toma as positivas e devolve o troco (as negativas de 1 e de 100) |
| `Enqueue(id, fala)` | `NPC.Enqueue` | põe no fim da fila quem ainda não está nela (sem id ou sem a fala, o erro) |
| `ChangeState(estado, yield)`, `ChangeNPCState(c, …)` | `NPC.ChangeState`, `npc.ChangeNPCState` | o estado e, com yield, `ToDoYield`; `ChangeNPCState` confere a criatura (NULL ou outro tipo é o erro) |

### Quirks preservados (fatia 3a)
| Quirk | Onde |
|---|---|
| A fala vazia de quem espera fica como a string dinâmica 0 e volta como NULL (`react`: "Text existiert nicht") | `IdleStimulus` |
| Quando o próprio NPC anda, toda a fila é conferida | `CreatureMoveStimulus` |
| Os empilháveis são criados com a quantidade no lugar do `Data` | `GiveTo` |
| O troco só volta em moedas de 1 e de 100 | `GetMoney` |
| `GiveTo` e `GetFrom` com quantidade negativa seguem (o `Log`; nada criado; `DeleteAtCreature` com o negativo) | `GiveTo`, `GetFrom` |

### Não reproduzido (fatia 3a)
| Diferença | Por quê |
|---|---|
| Com o tipo 1 (andou), alguém da fila que não existe mais é lido no endereço NULL no original; aqui, perde o lugar | memória inválida |
| Um `RESULT` de `ToDoWait` ou `ToDoStart` fora do `catch` sai do estímulo | os ToDo do NPC não lançam aqui |

### Emulador (fatia 3a)
- **O mundo:** o de reagir. O NPC é um `TNPC` na memória do emulador, num campo andável fora das casas: a vtable, o ID, o tipo, o início, o raio, os vetores da fila (construídos pelo original) e o banco de regras. As moedas são os tipos empilháveis do catálogo.
- **O real e os stubs:** `react` (o da fatia 2) e o `MovePossible` do `TNPC` são os de verdade. `Rotate`, `ToDoYield`, `ToDoClear`, `ToDoGo`, a busca de jogadores, `CreateAtCreature` e `DeleteAtCreature` são stubs.
- **O sorteio, a cada operação:** os jogadores perto ou longe (às vezes em outro andar), o estado, o interlocutor, o `LockToDo`, o raio, as variáveis, a rodada, os jogadores por perto, o inventário e os `RESULT`.
- **As operações:** todos os métodos, com a fila montada pelos `Enqueue`, pelos `Queue` do `react` e pelas falas de quem espera.
- **O que o teste compara:** as chamadas, os erros, os `Log`, os campos do NPC e a fila inteira.

## 1c. Fatia 3b: a carga dos NPCs

O `npc.NPC` passa a embutir o `npc.Nonplayer` (a criatura e o estado, o que os NPCs e os monstros têm em comum). A `NonplayerList` (até `FirstFreeNonplayer`) é o `npc.Nonplayers`. A leitura do arquivo fica em [`npcscript/load.go`](../../internal/game/interfaces/persistence/npcscript/load.go); o mundo é o `npcscript.Env`.

| Original | Go | O que faz |
|---|---|---|
| `TNonplayer::TNonplayer()` | `Nonplayer.Init` | o construtor de `TCreature` e o estado 0 |
| `TNonplayer::SetInList()` | `Nonplayers.SetInList` | `SetInCrList` e o fim da lista |
| `TNonplayer::DelInList()` | `Nonplayers.DelInList` | o último vai para o lugar dele; sem ele na lista, o erro "Kreatur nicht gefunden" |
| `TNonplayer::~TNonplayer()` | `Nonplayer.Destroy` | `DelInList` e o destrutor de `TCreature` |
| `TNPC::~TNPC()` | `NPC.Destroy` | o banco de regras, a fila e o destrutor de `TNonplayer` |
| `TNPC::TNPC(arquivo)` | `npcscript.Load` | o `print` "Lade NPC-Daten"; os padrões (NPC, masculino, a roupa 0, a raça 0, o sul, `Amount` 1); as chaves `name`, `sex` (`male`/`female`, senão "unknown constant"), `race` (com `SetSkills`), `outfit`, `home` (a posição e o início), `radius`, `gostrength` (o `Act` e o `Max` da velocidade; antes da raça, a exceção) e `behaviour` (duas vezes, a exceção). Sem nome, sem `home` ou sem banco, a exceção. Fora do mapa (`IsOnMap`), só o aviso. Senão a roupa original, `SetID(0)`, as listas, `SetOnMap` (sem lugar, o aviso) e `ToDoYield` |
| `InitNPCs()` | `npcscript.InitNPCs` | os arquivos com mais de 4 letras terminados em `.npc` do diretório, na ordem do `readdir`; sem o diretório, o erro e a exceção "Cannot init NPCs"; a exceção de um NPC interrompe a carga |

### Quirks preservados (fatia 3b)
| Quirk | Onde |
|---|---|
| Uma chave desconhecida é ignorada, mas o valor dela é lido como a próxima chave ("identifier expected" se não for um identificador) | `Load` |
| Na exceção, o destrutor de `TNonplayer` procura o NPC na lista, onde ele ainda não está, e registra "Kreatur nicht gefunden" | `Load` |
| O NPC fora do mapa fica construído, fora das listas e sem ID (vaza no original) | `Load` |
| O NPC que `SetOnMap` não põe fica nas duas listas, com ID, fora do mapa | `Load` |
| `gostrength` só confere a raça 0 (a raça inválida passa) | `Load` |
| Com o tipo 0 na roupa, o objeto fica no lugar das cores (uma union no original; aqui, `ObjectType`) | `readOutfit` |

### Não reproduzido (fatia 3b)
| Diferença | Por quê |
|---|---|
| O `Interlocutor` não é inicializado no original (o lixo do `operator new`); aqui é 0 | memória não inicializada |
| Um nome com mais de 30 bytes transborda para os campos seguintes no original; aqui fica inteiro | estouro de buffer |
| Uma exceção de `SetOnMap` sairia do construtor e de `InitNPCs`; aqui `SetOnMap` não lança | o `SetOnMap` do Go trata os erros do `Create` |

### Emulador (fatia 3b)
- **O mundo:** o de reagir, com a `NonplayerList` montada como no construtor estático e os skills das raças 1 a 9 sorteados nos dois lados.
- **O real e os stubs:** `TCreature::TCreature`, `SetID`, `SetInCrList`, `IsOnMap`, `SetSkills`, `TOutfit::load`, o banco de regras e o léxico são os de verdade. `SetOnMap` (com o resultado sorteado), `ToDoYield` e o destrutor de `TCreature` são stubs.
- **Os arquivos:** sorteados, com as chaves em qualquer ordem e às vezes faltando, repetidas ou estragadas (nome vazio, sexo desconhecido, raça 0 ou inválida, roupa com objeto, fora do mapa, banco duplicado ou com erro, chaves desconhecidas).
- **As operações:** `InitNPCs` (às vezes sem o diretório, com nomes que não são `.npc`), o construtor direto (às vezes sem o arquivo), o construtor de `TNonplayer` com `SetInList`, `DelInList` (às vezes de quem não está na lista) e os destrutores.
- **O que o teste compara:** as chamadas (os NPCs que o original cria com `new` pela ordem da carga), os erros, a exceção, cada NPC novo (a criatura, os skills, o estado, os campos de `TNPC` e o banco), a `NonplayerList`, a `CreatureList` e a tabela dos IDs.

## 1d. Fatia 4a: os monstros

Em [`monster.go`](../../internal/game/domain/monster/monster.go). O `monster.Monster` embute o `npc.Nonplayer` e tem o ninho (`Home`), o mestre (`Master`) e o alvo (`Target`). Os estados: 0 dormindo, 1 parado, 2 com alvo, 6 sem alvo (atacado). O resto do mundo é o `monster.Env`.

| Original | Go | O que faz |
|---|---|---|
| `TMonster(raça, x, y, z, ninho, mestre)` | `monster.New` | monstro, parado, a raça, a posição e o início. O mestre: sem ele, o erro e volta (sem ID, fora das listas); um mestre que é um invocado passa o lugar para o mestre dele (com o erro "Kinder dürfen keine eigenen Kinder erschaffen"); o mestre ganha um invocado e passa o fim da vida. O nome (com o artigo, até 29 letras), `SetSkills`, a roupa, `SetID(0)`, as listas e `SetOnMap` (sem lugar, o erro e volta). Sem mestre, o inventário sorteado da raça. Por fim `CheckCombatValues`, o modo de ataque 2, `ToDoWait(0)` e `ToDoStart` |
| (o inventário) | `Monster.inventory` | uma mochila nova (`INVENTORY_CONTAINER`) no lugar 3 do corpo; cada objeto com `random(0, 999) <= Probability`, `random(1, Maximum)` de uma vez (empilhável) ou um a um; as armas, os escudos, os arcos, os de arremesso, as varinhas e os que se gastam ou expiram na mochila (`Create` com valor 0), o resto com `CreateAtCreature`. O que cai no mapa (o container de tipo 0) é apagado com o erro. Um `RESULT` na mochila (o erro "ggf. CarryStrength erhöhen") passa ao próximo objeto; os outros interrompem (o erro "Exception %d bei Rasse %d"). A mochila vazia é apagada |
| `~TMonster()` | `Monster.Destroy` | morto e sem mestre, `DistributeExperiencePoints` da raça; vivo, o efeito 3; o ninho (`NotifyMonsterhomeOfDeath`); o mestre perde um invocado (se tem); o destrutor de `TNonplayer` |
| `CreatureMoveStimulus(id, tipo)` | `Monster.CreatureMoveStimulus` | o próprio monstro dormindo acorda (`ToDoYield`) com um tipo diferente de 0, e só. Dormindo, quem se mexe (tipo ≠ 0) acorda o monstro, se é um jogador ou o invocado de um jogador; sem a criatura, o erro; um NPC ou outro monstro não acorda e não segue. Depois, o de `TCreature` |
| `DamageStimulus(atacante, dano, tipo)` | `Monster.DamageStimulus` | sem atacante ou sem dano, nada. Dormindo: com alvo 2, sem alvo 6, e `ToDoYield`. Parado: 2. Sem alvo, 6 |
| `IsPeaceful()`, `GetMaster()` | `Monster.IsPeaceful`, `Monster.GetMaster` | o mestre é um jogador (o ID abaixo de 0x40000000); o mestre |
| `CanKickBoxes()` | `Monster.CanKickBoxes` | a raça empurra caixas, ou o mestre é um monstro que empurra |
| `Convince(mestre)` | `Monster.Convince` | sai do ninho (`NotifyMonsterhomeOfDeath`), o mestre antigo perde um invocado, o novo ganha; `ToDoClear`, `ToDoWait(100)`, `ToDoStart` |
| `SetTarget(alvo)` | `Monster.SetTarget` | sem alvo, o erro; com mestre, nada; senão vira para ele, o alvo e `ToDoYield` |
| `CreateMonster(raça, x, y, z, ninho, mestre, efeito)` | `monster.CreateMonster` | a raça inválida ou sem nome é o erro e NULL; `SearchFreeField` (até 2), o construtor e, com efeito, o efeito 11 |
| `ConvinceMonster(mestre, escravo)`, `ChallengeMonster(desafiante, monstro)` | `monster.ConvinceMonster`, `monster.ChallengeMonster` | os erros de quem falta ou não é monstro; `Convince`; o `SetTarget` (sem o erro do alvo NULL) |

### Quirks preservados (fatia 4a)
| Quirk | Onde |
|---|---|
| Sem o mestre, o monstro fica construído, sem ID e fora das listas; `CreateMonster` o devolve mesmo assim | `New` |
| Sem lugar no mapa, o monstro fica nas listas, com ID, sem o inventário, os valores de combate e a fila de ações | `New` |
| Os objetos da mochila são criados com o valor 0 (a quantidade dos empilháveis se perde) | `inventory` |
| Um `RESULT` fora da mochila também pula a conferência da mochila vazia | `inventory` |
| O `ConvinceMonster` não confere se o monstro já tem o mesmo mestre (ele perde e ganha o invocado) | `Convince` |
| O mestre perde o invocado sem conferir se tinha algum no `Convince` (pode ficar negativo) | `Convince` |

### Emulador (fatia 4a)
- **O mundo:** o da carga dos NPCs, com nove raças (o artigo, a roupa, a experiência, empurrar caixas e o inventário: objetos comuns, empilháveis, armas e os que expiram), as criaturas monstro do mundo com o ninho e o mestre (nenhum ou um jogador) e três mochilas no mapa (uma vazia) com objetos dentro e no chão.
- **O real e os stubs:** `TCreature::TCreature`, `SetID`, `SetInCrList`, `SetSkills`, `GetCreature`, `GetSpecialObject`, `SearchFreeField`, `random` e o mapa (o container e o tipo do objeto, `GetFirstContainerObject`) são os de verdade. `Create`, `CreateAtCreature`, `Delete` (com os resultados e os `RESULT` sorteados), `GetBodyContainer`, `SetOnMap`, os ToDo, `Rotate`, os efeitos, `CheckCombatValues`, `SetAttackMode`, `DistributeExperiencePoints`, o ninho, o `CreatureMoveStimulus` de `TCreature` e o destrutor de `TCreature` são stubs.
- **As operações:** o construtor direto e `CreateMonster` (com raças inválidas, sem dados, mestres que faltam, jogadores e monstros com e sem mestre), o destrutor (morto ou não), os estímulos (com o estado e o alvo sorteados), `IsPeaceful`, `GetMaster`, `CanKickBoxes`, `ConvinceMonster`, `SetTarget` e `ChallengeMonster` (às vezes com NULL ou quem não é monstro).
- **O que o teste compara:** as chamadas, os erros, cada monstro (a criatura, os skills, o estado, o ninho, o mestre e o alvo), os mestres (os invocados e o fim da vida), a `NonplayerList`, a `CreatureList` e a tabela dos IDs.

## 1e. Fatia 4b: andar e empurrar

Em [`move.go`](../../internal/game/domain/monster/move.go); o mundo é o `monster.MoveEnv`. Os estados 5 (fugir) e 6 (atacado sem alvo) são os de fuga.

| Original | Go | O que faz |
|---|---|---|
| `MovePossible(x, y, z, executar, pular)` | `Monster.MovePossible` | outro andar é o erro e falso. Fora da fuga, só com `MonsterhomeInRange` e a até `Radius` do início (o maior dos eixos). Sem velocidade (`GoStrength` negativa), o erro. Nunca numa zona de proteção ou numa casa. Com executar, um invocado a mais de 1 passo do mestre não pisa a 1 passo dele. O campo precisa de chão (`BANK`); cada objeto: uma criatura só passa na fuga com alvo para uma raça que empurra criaturas, se não é inempurrável, um NPC, um jogador de um invocado ou com o direito 74, invisível (para quem não vê), o mestre ou o alvo; com executar, um jogador acaba o alvo e um monstro é empurrado (`KickCreature`), senão `RESULT` 49 (`EXHAUSTED`). Um `UNPASS` ou `AVOID` (menos o dano a que a raça é imune, ou qualquer dano em pânico) passa só para quem empurra caixas, se não é `UNMOVE`; com executar, `KickBoxes`. Depois de empurrar, confere tudo de novo; na volta 101, o erro e `RESULT` 49. `pular` não é usado |
| `KickBoxes(objeto)` | `Monster.KickBoxes` | sem o objeto, o erro. Para o norte, o sul, o oeste e o leste (menos a linha ou a coluna do monstro), o primeiro campo com chão e sem `UNPASS` recebe o objeto (`Move`); sem nenhum, o efeito 4 e `Delete`. Um `RESULT` é o erro com o tipo e as posições |
| `KickCreature(criatura)` | `Monster.KickCreature` | sem ela ou se não é monstro, o erro e falso. O `print` 3; nas mesmas direções, o primeiro campo onde ela pode pisar (o `MovePossible` dela, executando) e sem `AVOID` a recebe (`Move`) e volta verdadeiro. Sem lugar, o `print`, o efeito 4, o dano de toda a vida na lista de combate, a vida 0 e `Death` (falso). Um `RESULT` é o erro com as posições e os objetos do campo de destino |

### Quirks preservados (fatia 4b)
| Quirk | Onde |
|---|---|
| Só a coordenada do eixo é comparada com a do monstro que empurra (no mesmo y, o norte e o sul de qualquer x são pulados) | `KickBoxes`, `KickCreature` |
| No registro de um `RESULT` do `KickCreature`, o destino é [0,0] se ele veio antes do `Move`, e o andar é o de quem empurra | `KickCreature` |
| Um jogador no caminho, com executar, apaga o alvo do monstro | `MovePossible` |
| A criatura empurrada pode empurrar outras (o `MovePossible` dela executa), até as 100 voltas de cada uma | `KickCreature` |

### Emulador (fatia 4b)
- **O mundo:** o dos monstros, com as raças empurrando criaturas, vendo invisíveis, inempurráveis e imunes; uma área de 9 × 9 campos com caixas, paredes (quando o catálogo tem) e campos a evitar, zonas de proteção, as casas do mapa, monstros de verdade (`TMonster`, com o objeto de criatura no mapa), jogadores (alguns invisíveis e com o direito 74) e um NPC.
- **O real e os stubs:** o mapa (os objetos, as flags, o chão, `GetMapContainer`, as coordenadas, as casas), `GetCreature`, `CheckRight`, `SetSkills` e o `Set` da vida são os de verdade; o `MovePossible` virtual da criatura empurrada é o de `TMonster`. `Move` (com `RESULT` sorteados), `Delete`, `MonsterhomeInRange`, `IsProtectionZone` (do mundo de ataque), `GetCreature(Object)`, os efeitos, `AddDamageToCombatList` e `Death` são stubs; como `Move` não move, as caixas e as criaturas empurradas ficam, e o monstro chega à volta 101.
- **As operações:** `MovePossible` num campo vizinho, longe, em outro andar, no campo de uma criatura (fugindo) e ao lado do mestre, com executar ou não; `KickBoxes` (às vezes de um objeto que não existe); `KickCreature` (às vezes NULL ou não monstro). O estado, o alvo, o mestre, o ninho, o raio, o início e a velocidade de cada monstro são sorteados a cada operação.
- **O que o teste compara:** o resultado, o `RESULT` lançado, as chamadas, os erros e cada monstro.

## 1f. Fatia 5: a IA dos monstros

Em [`idle.go`](../../internal/game/domain/monster/idle.go): `Monster.IdleStimulus(IdleEnv)`, a vez do monstro na fila de ações. O `IdleEnv` (sobre o `MoveEnv`) dá os ToDo, `Talk`, a busca de criaturas, a fuga, as magias (os impactos e as formas de `magic.c`) e o combate; o RESULT que o original deixa escapar (as formas de magia e `Death`) volta.

| Passo | O que faz |
|---|---|
| Começo | com o `LockToDo` ou saindo, nada. Com o fim da vida (`LifeEndRound` alcançado pela rodada), o `print`, `StartLogout` e dormindo |
| Sem mestre | fora do ninho (`MonsterhomeInRange`), o `print` com a posição do ninho, `StartLogout` e dormindo |
| Com mestre | sem ele: o jogador, `StartLogout`; o monstro, a vida 0 e `Death` (com o `print`). Um mestre jogador sem invocados (voltou ao jogo) faz o monstro sair. Longe demais (mais de 1 andar, mais de 30 campos, ou outro andar para o mestre monstro): sair ou morrer. Senão o alvo é o do mestre (se ele não só segue), ou o próprio mestre |
| O alvo | some se está a mais de 10 campos, em outro andar, numa zona de proteção, numa casa ou invisível (para quem não vê); sem mestre, também com a chance `LoseTarget` |
| Estado e falas | o estado vira 1 (menos 2 e 6); com `rand() % 50 == 0`, uma fala da raça (as que começam com `#` são gritadas, sem os 3 primeiros caracteres); um RESULT do `Talk` é o erro |
| Sem alvo | sem mestre, a busca: a estratégia sorteada pelas porcentagens da raça (o mais perto, o mais fraco, o que mais feriu, qualquer um) entre os jogadores e os invocados de jogadores a até 10 campos no mesmo andar (fora das zonas de proteção, das casas, invisíveis e com o direito 74); no empate, o maior `random(0, 99)`. Sem alvo e sem ninguém no mesmo nível, dorme (sem mestre) ou espera 1 s |
| As magias | cada uma com `rand() % Delay == 0` (o fraco sem mestre só com 1/3 disso): o impacto (dano, campo, cura, velocidade, bebedeira, força, roupa, invocação só sem mestre, com `ComputeDamage`) e a forma (ator, vítima, origem, destino, ângulo; as que precisam da vítima viram para ela); um impacto agressivo precisa de um alvo que não é o mestre |
| O ataque | sem a criatura do alvo, o erro e passeia. O fraco sem mestre foge (`SearchFlightField`) ou passeia. O alvo que é o mestre: ao lado, passeia; a 2, espera; a 3, espera e anda; mais longe, anda. Com o skill 11 positivo o estado vira 5; em fuga (5 ou 6), `SetAttackDest` e sem perseguir. Quem luta de longe e pode atirar fica a 4 campos (foge, anda ou dá um passo ao lado); ao lado do alvo, às vezes um passo ao redor; senão anda até ele (fora da fuga). Por fim, em fuga, vira e ataca (o erro se o ataque é contra o mestre); fora dela, espera 1 s. Um RESULT perde o alvo e limpa a fila (`EXHAUSTED` espera; os outros passeiam) |
| O passeio | até 10 passos ao acaso (`rand() % 4`), com o `MovePossible` executando; anda (um RESULT é o erro) e espera 1 s |

### Quirks preservados (fatia 5)
| Quirk | Onde |
|---|---|
| O skill 11 positivo põe o monstro no estado 5, e só nos estados 5 e 6 ele ataca de fato (fora deles, só anda até o alvo e espera) | `fight`, `strike` |
| Com o alvo achado pela busca, o estado 2 volta a 1 | `IdleStimulus` |
| A cor da roupa da magia é a divisão do C por 256 (arredonda para zero) | `castSpells` |
| Um alvo sem criatura no ataque não acontece (o alvo já foi perdido antes), mas o ramo existe | `attack` |
| A estratégia desconhecida (o erro) não acontece: as porcentagens só dão 0 a 3 | `search` |

### Não reproduzido (fatia 5)
| Diferença | Por quê |
|---|---|
| Um RESULT de `ToDoWait` ou `ToDoStart` fora dos `catch` sai do estímulo no original | os ToDo de espera e de começo não lançam aqui |
| `Delay` 0 numa magia divide por zero no original | dado inválido da raça |

### Emulador (fatia 5)
- **O mundo:** o de andar e empurrar, com as raças falando (falas normais e gritadas, nas strings dinâmicas), lançando magias sorteadas (as formas e os impactos, com `Delay` 1 a 3), as estratégias, a fuga e lutar de longe; os mestres com o alvo e o seguir sorteados; as criaturas fora do mapa reposicionadas a cada operação (às vezes longe ou em outro andar); os direitos sorteados.
- **O real e os stubs:** o `MovePossible`, `GetCreature`, as casas, `CheckRight`, `ThrowPossible`, `ObjectDistance`, `GetDamageByCreature`, as strings dinâmicas, `rand` e `random` são os de verdade; os construtores dos impactos são stubs que põem a vtable de verdade (o `isAggressive` virtual é o do original). Os ToDo, `Talk`, `TFindCreatures`, `SearchFlightField`, `ComputeDamage`, as formas de magia, `SetAttackDest`, `SetChaseMode`, `StartLogout`, `Death`, `Rotate`, os ninhos e as zonas de proteção são stubs (com RESULT sorteados).
- **O que o teste compara:** o RESULT, as chamadas (os impactos com os argumentos e as formas com a classe do impacto), os erros e cada monstro (o estado, o alvo, o mestre, a vida e os skills).

## 1g. Fatia 6: os ninhos

Em [`home.go`](../../internal/game/domain/monster/home.go) (o `monster.Monsterhomes`, com o `Monsterhome[1..Monsterhomes]` do original), [`monsterscript/home.go`](../../internal/game/interfaces/persistence/monsterscript/home.go) (a carga de `monster.db` e `InitNonplayer`) e `npc.Nonplayers.Exit`. O `npc.Nonplayer` ganhou o `Self` (o `*npc.NPC` ou o `*monster.Monster` dono), o despacho dos virtuais.

| Original | Go | O que faz |
|---|---|---|
| `LoadMonsterhomes()` | `monsterscript.LoadMonsterhomes`, `Monsterhomes.SpawnAll` | o `print`; lê `<DATAPATH>/monster.db` até a raça 0 (raça, x, y, z, raio, máximo, regeneração; fora do mapa, o aviso); o `print` com o número; cria os monstros iniciais (o primeiro a até 1 campo do centro, os outros espalhados até o raio, no máximo 10, por `SearchSpawnField`, cada um com `CreateMonster` sem efeito, contando mesmo quando a raça não serve) e começa a contagem dos que não encheram (o erro se já corria) |
| `StartMonsterhomeTimer(n)` | `Monsterhomes.StartTimer` | o ninho inválido, a contagem correndo e o ninho cheio são erros; o tempo de regeneração (com mais de 800 jogadores, 2/5; com mais de 200, `200 × t / (jogadores/2 + 100)`) sorteado entre a metade e o todo |
| `ProcessMonsterhomes()` | `Monsterhomes.Process` | a cada contagem que chega a 0: a distância livre (o raio, no máximo 10) diminui com cada jogador no mesmo nível (`TFindCreatures`) pela distância fora da tela (9 × 7); sem distância livre, nada nasce; um monstro nasce (no centro se o ninho está vazio, senão longe dos jogadores) e, faltando monstros, a contagem recomeça |
| `NotifyMonsterhomeOfDeath(n)` | `Monsterhomes.NotifyDeath` | o ninho inválido ou vazio é o erro; um a menos (mais que o máximo é o erro) e, parado, a contagem recomeça |
| `MonsterhomeInRange(n, x, y, z)` | `Monsterhomes.InRange` | sem ninho (0), sempre; inválido, o erro e falso; a até 2 andares e dentro do raio em x e em y |
| `InitNonplayer()` | `monsterscript.InitNonplayer` | o `print`, a lista vazia (e `CurrentNonplayer` 0), `InitNPCs` e `LoadMonsterhomes` |
| `ExitNonplayer()` | `Nonplayers.Exit` | o destrutor virtual do primeiro da lista até ela esvaziar |

### Quirks preservados (fatia 6)
| Quirk | Onde |
|---|---|
| A raça inválida ou sem dados também conta como um monstro do ninho | `SpawnAll`, `Process` |
| Um erro no meio de `monster.db` deixa o ninho com os campos ainda não lidos da carga anterior | `LoadMonsterhomes` |
| O ninho fora do mapa só gera o aviso e fica | `LoadMonsterhomes` |

### Não reproduzido (fatia 6)
| Diferença | Por quê |
|---|---|
| A `NodeTable` (os nós do banco de regras) não existe: os nós são do Go | memória do original |
| Um NULL na `NonplayerList` faz o `ExitNonplayer` repetir para sempre | a lista do Go não tem nil |
| Os erros de "Timer läuft schon" depois de criar os monstros não acontecem (a contagem é 0 ali) | ramos mortos no original |

### Emulador (fatia 6)
- **O mundo:** o dos monstros, com o vetor `Monsterhome` montado como no construtor estático, o `DATAPATH` e um `NPCPATH` vazio; as criaturas do mundo reposicionadas a cada operação (às vezes em outro andar); `monster.db` sorteado (raças boas, inválidas e sem dados, fora do mapa, em outros andares, sem o fim ou com erro).
- **O real e os stubs:** o vetor, o construtor e o destrutor de `TMonster`, `SearchSpawnField`, `SearchFreeField`, `IsOnMap`, `IsProtectionZone` (restaurado), `random` e o léxico são os de verdade; `GetNumberOfPlayers` e a busca de jogadores são stubs, e os do construtor do monstro os da fatia 4a. O Go recebe os endereços dos monstros novos pela ordem em que o original os criou.
- **As operações:** a carga, a contagem (com as contagens e os monstros vivos sorteados), a morte, o começo da contagem e o raio (com ninhos inválidos), `InitNonplayer` e, no fim de cada mundo, `ExitNonplayer`.
- **O que o teste compara:** as chamadas, os erros, os ninhos, a `NonplayerList` e cada monstro novo.

## 2. Dependências
- **Chama:** o léxico (`TReadScriptFile`, script.c), as strings dinâmicas e `SearchForWord`/`SearchForNumber` (strings.c), os skills (crskill.c), `TPlayer` (crplayer.c), os ToDo (cract.c), o inventário (info.c), `Move` e `GraphicalEffect` (operate.c), `GetSpellLevel` (magic.c).
- **É chamado por:** a carga dos NPCs e os estímulos do NPC (`TNPC::TNPC`, `TalkStimulus`, `IdleStimulus`, `CreatureMoveStimulus`, fatia 3).

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| NPL-1 | **O banco de comportamento:** 1.500 blocos sorteados (cerca de 30% com erro), em 2 pedaços. Cobertura de `behaviour.go`: 96% no modo curto (os ramos restantes são erros raros no sorteio) | L2 | pass |
| NPL-2 | **Reagir:** 20 mundos com 200 falas (4.000), em 2 pedaços, com um banco novo a cada 40 falas. Cobertura de `react.go`: 90% (o resto são os NPC, nó e números ausentes e os erros que o compilador do banco impede) | L2 | pass |
| Mutação (fatia 2) | 25 mutantes de `react.go` (os operadores, o %n 0, o HP, o Count com Data, a ordem do Random, a busca depois do texto e do número, o teto 500, o desempate, o Topic zerado, o address, o pzblock, o promovido, o atraso, as moedas, o Idle, o SetTimer, o texto longo, a hora, o Summon, o Delete sem quantidade, o *), no modo completo. **22 detectados** (11 na primeira versão do teste, em que as regras com `!` e sem condições dominavam a escolha: o gerador foi corrigido). Equivalentes no teste: a ordem do Random (os argumentos não têm efeito) e o último argumento do SetTimer (não comparado). Não detectado (raro no sorteio): o texto de exatos 256 bytes | L2 | pass |
| NPL-3a | **A conversa e o comércio:** 20 mundos com 200 operações (4.000), em 2 pedaços, com um banco novo a cada 50. Cobertura de `npc.go`: 100%, menos o `(null)` de um tipo sem nome | L2 | pass |
| Mutação (fatia 3a) | 26 mutantes de `npc.go` (o lado do giro, o empate, o alcance, a conversa nova com fila, virar depois da saudação, o interlocutor devolvido, as 30 rodadas, parado depois de sumir, a fala vazia da fila, a rodada ao atender, o LockToDo, a direção do passo, as 10 tentativas, a fila no movimento, o índice depois de tirar, o sair e o sumir, acordar, o andar e as casas do MovePossible, as pilhas de 100, o Data, o GetFrom sem quantidade, o troco de 100, a ordem das moedas, a fila sem repetir, o tipo do ChangeNPCState), no modo completo. **26 detectados** (17 no modo curto do runner, com 2 mundos) | L2 | pass |
| NPL-3b | **A carga dos NPCs:** 16 mundos com 60 operações (960), em 2 pedaços. Cobertura de `nonplayer.go` e `npcscript/load.go`: 100% | L2 | pass |
| Mutação (fatia 3b) | 22 mutantes de `nonplayer.go` e `npcscript/load.go` (o estado 0, a troca com o último, o fim da lista, o `SetInCrList`, o `DelInList` do destrutor, os padrões do sexo e da direção, a roupa original, o `SetID(0)`, o `ToDoYield`, o aviso fora do mapa, o `home` ausente, o início, a raça 0 do `gostrength`, o `Max` da velocidade, o `female`, o `SetSkills`, o tamanho do nome do arquivo, a ordem dos destrutores, a interrupção da carga, o `close`), no modo completo. **19 de 20 detectados** (2 não compilaram). Não detectado (raro no sorteio): a ordem entre o destrutor do léxico e o do NPC numa exceção com o arquivo aberto | L2 | pass |
| NPL-4a | **Os monstros:** 16 mundos com 120 operações (1.920), em 2 pedaços. Cobertura de `monster.go`: 100% | L2 | pass |
| Mutação (fatia 4a) | 22 mutantes de `monster.go` (o estado inicial, o mestre do mestre, os invocados e o fim da vida do mestre, o tamanho do nome, a roupa original, o inventário com mestre, a probabilidade, a quantidade dos não empilháveis, o RESULT na mochila, a mochila vazia, a experiência com mestre, o invocado a menos, o próprio monstro com o tipo 0, o mestre jogador, o parado atacado, o IsPeaceful, o SetTarget com mestre, a espera do Convince, a raça 0 do CreateMonster, o efeito, o mestre que empurra), no modo completo. **19 de 21 detectados** (1 não compilou; 18 na primeira rodada: o objeto comum do teste às vezes era uma arma, e o gerador foi corrigido). Não detectados (fronteiras raras): um nome de exatamente 30 letras e o sorteio igual à `Probability` | L2 | pass |
| NPL-4b | **Andar e empurrar:** 16 mundos com 150 operações (2.400), em 2 pedaços. Cobertura de `move.go`: 96% em `MovePossible` (faltam o monstro que não vê um jogador invisível e os campos a evitar com dano, raros no catálogo do teste) e 100% em `KickBoxes` e `KickCreature` | L2 | pass |
| Mutação (fatia 4b) | 22 mutantes de `move.go` (o ninho na fuga, o raio pelo maior eixo, a velocidade 0, as casas, o lado do mestre, as 100 voltas, o chão, o alvo da fuga, o inempurrável, o jogador de um invocado, o alvo no caminho, o alvo apagado, as caixas UNMOVE, o AVOID, a imunidade ao fogo, a ordem das direções, o UNPASS do destino, o efeito, o AVOID do destino da criatura, o destino do registro, a vida 0, o tipo do KickCreature), no modo completo. **18 detectados.** Não detectados: as caixas UNMOVE, a imunidade e o AVOID no destino da criatura (o catálogo do teste não tem paredes UNPASS e UNMOVE nem campos a evitar com dano) e a distância de exatamente 1 ao mestre (rara no sorteio) | L2 | pass |
| NPL-5 | **A IA dos monstros:** 16 mundos com 200 operações (3.200), em 2 pedaços. Cobertura de `idle.go`: cerca de 95% (faltam os RESULT das formas de magia, o alvo sem criatura no ataque e a estratégia desconhecida, que não acontecem, e alguns passos raros de quem luta de longe) | L2 | pass |
| Mutação (fatia 5) | 23 mutantes de `idle.go` (o fim da vida, o estado 2, o grito, o mestre de volta, o andar do mestre monstro, o seguir, o alvo que é o próprio monstro, as casas, o LoseTarget, as porcentagens da estratégia, os andares da busca, o mais perto, o empate, a fuga das magias, a força, o impacto agressivo contra o mestre, as direções do passeio, o EXHAUSTED, o skill 11, o modo de perseguir, a distância de fuga, o lado do mestre, o melhor sorteio), no modo completo. **22 detectados.** Não detectado: o empate com o mesmo sorteio (raro) | L2 | pass |
| NPL-6 | **Os ninhos:** 16 mundos com 80 operações (1.280) e o `ExitNonplayer` no fim de cada um, em 2 pedaços. Cobertura de `home.go`: 97% (faltam os erros de "Timer läuft schon" depois de criar, que não acontecem) e de `monsterscript/home.go`: 95% (falta a exceção de `InitNPCs`) | L2 | pass |
| Mutação (fatia 6) | 22 mutantes de `home.go` e `monsterscript/home.go` (o ninho 0, o ninho cheio, as fronteiras de jogadores, os 2/5, a metade dos jogadores, o mínimo do sorteio, contar o monstro, a distância dos espalhados, o primeiro no centro, a contagem do ninho cheio, a volta da contagem, o tamanho da tela, o Kreatur existiert nicht, o nível da superfície, a vista em y, o ninho vazio, a distância livre 0, o ninho sem monstros, a contagem correndo na morte, os andares do raio, o aviso fora do mapa, os monstros iniciais), no modo completo. **19 detectados** (18 na primeira rodada; o gerador passou a sortear posições perto do ninho). Não detectados: a fronteira de 800 jogadores (equivalente: com 800, `200 × t / 500` é `2t/5`), o `break` da busca com uma criatura que não existe e o ninho no andar 8 com jogadores na superfície (raros no sorteio) | L2 | pass |
| Mutação (fatia 1) | 24 mutantes de `behaviour.go` (o fim do bloco, a regra sem condições, o número da condição, os operadores, os lados da comparação, as propriedades, a regra anterior, o NOP, passar da atribuição, as ações sem argumentos, o HP, o Burning e o Poison, o terceiro argumento, o + e o -, a ordem do *, o fator, as propriedades e as funções dos valores, o %n, o erro do especial, passar do valor). **23 detectados.** Não detectado: aceitar `%4` numa condição (o sorteio estraga com `%0` e `%7`) | L2 | pass |
