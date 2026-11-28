# Módulo original: `crmain.c` (criaturas)

- **Status da spec:** completa. O módulo é a criatura base (`TCreature`): o registro das criaturas no jogo (por ID e por setor), as buscas em volta, o processamento a cada rodada, o dano, o logout, as raças de monstros e as invasões. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. Raças** | `TRaceData::TRaceData`, `LoadRace`, `LoadRaces`, `GetRaceName`, `GetRaceOutfit`, `GetRaceNoSummon`, `GetRaceNoConvince`, `GetRaceNoIllusion`, `GetRaceNoParalyze`, `GetRaceSummonCost`, `GetRacePoison`, `GetRaceUnpushable` | **feita** (2026-11-28) |
| **2. Registro e buscas** | `GetCreature` (×2), `IsCreaturePlayer`, `TCreature::SetID`/`DelID`, `SetInCrList`/`DelInCrList`, as cadeias por bloco (`InsertChainCreature`, `DeleteChainCreature`, `MoveChainCreature`), `TFindCreatures` (os três construtores, `initSearch`, `getNext`), as estatísticas de mortes (`Init`, `Add`, `Write`, `ExitKillStatistics`) | **feita** (2026-11-28) |
| **3a. A criatura** | construtor de `TCreature`, `StartLogout`, `LogoutPossible`, `BlockLogout`, `GetHealth`, `GetSpeed`, `Death`, `MovePossible`, `IsPeaceful`, `GetMaster`, os quatro estímulos, `ProcessSkills`, `ProcessCreatures`, `MoveCreatures`, `priority_queue::deleteMin` | **feita** (2026-11-28) |
| **3b. A morte** | destrutor de `TCreature` (sangue, cadáver, inventário, campos, a saída do jogo) | **feita** (2026-11-28) |
| **3c. O dano** | `TCreature::Damage` | **feita** (2026-11-28) |
| **4. Invasões** | `TAttackWave`, `LoadMonsterRaid`, `LoadMonsterRaids`, `ProcessMonsterRaids`, `InitCr`, `ExitCr` e os `priority_queue` e `vector` do módulo | **feita** (2026-11-28) |

- **Destinos Go:** [`internal/game/domain/creature`](../../internal/game/domain/creature) (`Outfit`, `Race`, `Races`, `Creature`, `Registry`, `Find`, `Heap`/`Queue`, `KillStatistics`, `KnownCreature`, `AttackWave`, `RaidQueue`), [`internal/game/interfaces/persistence/monsterscript`](../../internal/game/interfaces/persistence/monsterscript) (a leitura dos arquivos `.mon` e `.evt`) e [`internal/game/application/creatures`](../../internal/game/application/creatures) (`Module`: `InitCr` e `ExitCr`).
- **Prova:** [`test/differential/racefile_test.go`](../../test/differential/racefile_test.go) e [`test/differential/crregistry_test.go`](../../test/differential/crregistry_test.go) e [`test/differential/crcreature_test.go`](../../test/differential/crcreature_test.go) (a morte em [`crdeath_test.go`](../../test/differential/crdeath_test.go), o dano em [`crdamage_test.go`](../../test/differential/crdamage_test.go), as invasões em [`raids_test.go`](../../test/differential/raids_test.go), `InitCr` e `ExitCr` em [`initcr_test.go`](../../test/differential/initcr_test.go)).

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

## 3. Fatia 3a: a criatura

`creature.Creature` passa a ser o `TCreature` inteiro (menos o combate e as tarefas, que vêm do `Env`), e `player.Player` o embute (os campos de `TCreature` saem de `Player`; os testes do `TPlayer` usam os mesmos nomes). Os métodos virtuais e os de `TPlayer` que crmain.c chama direto (`Death`, o `delete`, `CheckState`, `ClearPlayerkillingMarks`) vêm de `creature.Virtuals`.

| Original | Go | O que faz |
|---|---|---|
| `TCreature::TCreature` | `Creature.Init` | zera a conexão, o ID, as listas, os tempos, as posições, a direção, a morte, as tarefas, o assassino e as origens de dano; o raio máximo (`INT_MAX`), a perda de inventário 2 e os 25 skills (do dono dado) |
| `StartLogout(force, stopNow)` | `Creature.StartLogout` | marca a saída; com `force` (ou com lag), já permitida; o cliente de um jogador é avisado (`TConnection::Logout(0, true)`); o ataque para (em 60 s, ou já) |
| `LogoutPossible` | `Creature.LogoutPossible` | 0 se já permitida, no fim do jogo ou morta; 1 se lutou há pouco (sem lag); 2 num campo sem logout; senão permite e dá 0 |
| `BlockLogout(delay, pz)` | `Creature.BlockLogout` | só jogadores sem `NO_LOGOUT_BLOCK`: estende o fim da luta e (com `pz`, que num mundo sem PvP não vale) a proibição de zona de proteção para a rodada + `delay`, e atualiza o ícone (`CheckState`); um jogador sem conexão fora da proibição não é bloqueado |
| `GetHealth` | `Creature.Health` | a vida em %; 1 com alguma vida abaixo de 1%; sem vida máxima, 0 (com o erro se não está morta) |
| `GetSpeed` | `Creature.Speed` | 80 + 2 × `GoStrength` (sem o skill, o erro e 0) |
| `Death` | `Creature.Death` | morta e saindo |
| `MovePossible(x, y, z, execute, jump)` | `Creature.MovePossible` | chão sem `UNPASS` (num pulo, `JumpPossible`); sem `execute`, também sem `AVOID` |
| `IsPeaceful`, `GetMaster`, `TalkStimulus`, `DamageStimulus`, `IdleStimulus`, `AttackStimulus` | os mesmos | a base: pacífica, sem mestre, e os estímulos não fazem nada |
| `ProcessSkills` | `Registry.ProcessSkills` | os temporizadores de cada criatura que tem algum |
| `ProcessCreatures` | `Registry.ProcessCreatures` | cada criatura da lista: a cada "comida" rodadas, fora da zona de proteção e viva, 1 de vida e 4 de mana (e os dados ao jogador); de um jogador, o estado (com conexão) e o fim do bloqueio de logout (`ClearPlayerkillingMarks`); a morte de quem não tem vida; e quem sai e pode é apagado (com a vida zerada se morta) |
| `MoveCreatures(delay)` | `Registry.MoveCreatures` | avança `ServerMilliseconds` e executa as tarefas vencidas (`TCreature::Execute`), na ordem da fila |
| `priority_queue<…>::deleteMin` | `Queue.DeleteMin` | tira a primeira do heap (sem nenhuma, o erro) |

### Quirks preservados
| Quirk | Onde |
|---|---|
| O construtor não toca o nome, as roupas, o sexo, a raça, o tipo e a vocação | `TCreature` |
| Sem `pz`, a proibição de zona de proteção só é estendida, nunca criada | `BlockLogout` |
| A descida do heap usa a contagem de antes (que ainda inclui a última entrada, já no topo) | `deleteMin` |
| A regeneração usa o valor do skill de comida como intervalo em rodadas | `ProcessCreatures` |

### Emulador
- As criaturas são criadas pelo construtor do original sobre campos sorteados (o que ele não toca tem de ficar). Stubs novos: `TConnection::Logout`, `LagDetected` e `GameEnding` (o próximo de `"LagDetectedSeq"`, `"GameEndingSeq"`), `TPlayer::ClearPlayerkillingMarks`, `TCreature::Execute` e o `delete` de `TCreature`, que tira a criatura de `CreatureList` como `DelInCrList` (para `ProcessCreatures` seguir como no jogo). A fila `ToDoQueue` é montada direto na memória (o `insert` é de cract.c).

## 4. Fatia 3b: a morte

O destrutor é `Registry.Destroy(c, env, races)`, com o `DeathEnv` do que ainda vem de fora: de operate.c `CreatePool`, `Create`, `Delete`, `Change` e `Move` (os que lançam devolvem o `RESULT`), `GetBodyObject` (info.c), `random`, `Log`, `TPlayer::SaveInventory`, `TCreature::DelOnMap` (cract.c), `ToDoClear` (crmove.c) e o `Logout` da conexão. A criatura ganha `FirstKnowingConnection`, a lista das conexões que a conhecem (`KnownCreature`, de communication.c), que o construtor zera. `player.Player.Destroy` termina nele (pelo `DestroyCreature` do `Env`).

| Original | Go | O que faz |
|---|---|---|
| `TCreature::~TCreature` (×3) | `Registry.Destroy` | morta: a poça de sangue da raça (vermelho: líquido 5, gosma: 6; os outros sangues não deixam poça) no campo do objeto da criatura; o cadáver do sexo dela (num campo sem os campos mágicos, se ele é um); o `Log` da morte; o cadáver de um jogador diz "You recognize …" e quem o matou; o inventário vai para o cadáver (tudo com `LoseInventory` 2; com 1, os containers e o que sorteia 0 de 0–9; com 0, nada); um jogador que não perde tudo grava o que ficou. Depois: sai do mapa (se o objeto existe), das tarefas, da conexão (um jogador: `Logout(30, true)`), da lista, do hash, as conexões que a conheciam são soltas, e os skills são destruídos |

### Quirks preservados
| Quirk | Onde |
|---|---|
| Um `RESULT` ao pôr a poça é só registrado, e os 4 e 31 nem isso | `~TCreature` |
| Um `RESULT` ao pôr o cadáver, mudar o texto ou mover o inventário para o resto da morte (inclusive a gravação do inventário) | `~TCreature` |
| Um `RESULT` ao apagar um campo mágico é só registrado | `~TCreature` |
| A busca na lista segue depois da troca, como `DelInCrList` | `~TCreature` |
| Uma conexão da lista de outra criatura é registrada e solta do mesmo jeito | `~TCreature` |

### Emulador
- O mundo é o da CRP-3 com campos mágicos e coisas no chão, cadáveres (um container, um com texto, um que é campo mágico, e o tipo 0) e a poça (`Meaning` 31), e raças com sangue e cadáveres sorteados. Cada morte sorteia a criatura (morta ou não, raça, sexo, tipo, `LoseInventory`, o assassino, a posição, o objeto no mapa, NONE ou que não existe, a conexão), o corpo, a lista das conexões que a conhecem e os `RESULT`. Stubs novos: `CreatePool` (`"CreatePoolSeq"`), `Delete` (`"DeleteSeq"`), `GetBodyObject` (`"BodyObject": {"id:pos": objeto}`), `random` (`"RandomSeq"`), `TPlayer::SaveInventory`, `TCreature::DelOnMap`; `Change` passa a lançar o próximo de `"ChangeSeq"`.

## 5. Fatia 3c: o dano

`Registry.Damage(c, attacker, damage, kind, env, races, kills, self)` devolve o dano que ficou e o `RESULT` que o original lança. O `DamageEnv` soma ao `Env` e ao `DeathEnv` o que vem de fora: `SendMarkCreature`, os virtuais `GetMaster`, `DamageStimulus` e `Death`, de `TPlayer` `RecordAttack`, `IsAttackJustified` e `RecordMurder` (crplayer.c), do combate `GetArmorStrength`, `AddDamageToCombatList` e `GetMostDangerousAttacker` (crcombat.c), `Change` de tipo, `GraphicalEffect`, `TextualEffect`, `SendMessage`, `AnnounceChangedCreature`, `NotifyAllCreatures` e `CharacterDeathOrder` (writer.c). Os tipos de dano são `Damage*` (`DAMAGE_*`).

| Original | Go | O que faz |
|---|---|---|
| `TCreature::Damage(attacker, damage, kind)` | `Registry.Damage` | nada numa criatura morta ou num NPC; o jogador vê quem o atacou (`SendMarkCreature`) e leva a metade de outro jogador (menos os danos que ficam); quem comanda o atacante (`GetMaster`) responde junto: os dois não saem por 60 rodadas (com a zona de proteção se a vítima é um jogador), e um jogador que ataca outro tem o ataque registrado; sem dano, ou num jogador `INVULNERABLE`, o efeito de nada; a armadura do jogador (cada peça `PROTECTION` e `CLOTHES` na posição dela, do tipo de dano) tira a parte dela, gastando um uso ou virando o tipo gasto; as imunidades da raça seguram (o efeito 4); os danos que ficam ligam o temporizador (veneno, fogo /10, energia /20, e quem os causou); o dano físico perde a força da armadura; o estímulo; um monstro invisível aparece; o dreno de mana tira mana; o escudo de mana paga com mana (o que falta vai para a vida); a vida, a lista de quem lutou (metade para cada um, com quem comanda), o efeito e o número (e o sangue, no físico), as mensagens e o anúncio; quem morre: o Amulet of Loss (do formato antigo 77/12) salva o inventário e some, a morte, 900 rodadas sem sair para quem matou, as estatísticas, o assassino e, de um jogador, até duas mortes ao banco (quem comanda e quem mais feriu, dos jogadores, com a injustiça) |

### Quirks preservados
| Quirk | Onde |
|---|---|
| `GetMaster` é chamado duas vezes | `Damage` |
| Um dano de tipo inválido já tirou a vida (e entrou na lista) antes do erro, sem mensagem nem anúncio | `Damage` |
| A redução da armadura é dividida sem sinal (acima de 100% dá um dano enorme) | `Damage` |
| O erro do desgaste por troca escreve o tipo e 0 no lugar do `RESULT` e do objeto; o desgaste por usos não é pego e sobe para quem chamou | `Damage` |
| A poça de sangue que falha não é registrada | `Damage` |
| Um assassino que não é jogador, sem quem o comande, vai ao banco como 0 (com o nome dele de observação) | `Damage` |
| O dreno de mana não manda os dados do jogador | `Damage` |

### Emulador
- O mundo é o da CRP-4 com armaduras (com usos, sem `CLOTHES`, com redução de 150%), o Amulet of Loss na conversão do formato antigo (`NewType`), raças com sangue (inclusive um inválido) e imunidades sorteadas e três criaturas com ID de jogador. Cada dano sorteia a vítima e o atacante (tipo, raça, nome, quem o comanda), a vida, a mana, o escudo de mana, o veneno, a invisibilidade, o corpo, `INVULNERABLE` e os `RESULT`, o dano (de −5 a 1.000) e o tipo (inclusive inválidos). Stubs novos: `SendMarkCreature`, `GetMaster` (`"Master": {endereço: ID}`), `DamageStimulus`, `TPlayer::RecordAttack`, `IsAttackJustified` (`"Justified": ["endereço:vítima"]`) e `RecordMurder`, `TCombat::GetArmorStrength` (`"ArmorSeq"`), `AddDamageToCombatList` e `GetMostDangerousAttacker` (`"DangerousSeq"`), `Change` de tipo (`"ChangeTypeSeq"`), `TextualEffect` e `CharacterDeathOrder`.

## 6. Fatia 4: invasões e o ciclo do módulo

As duas filas de prioridade do módulo (`ToDoQueue` e `AttackWaveQueue`) são o mesmo template; em Go, `Heap[T]` (`Queue` é `Heap[uint32]`, `RaidQueue` é `Heap[*AttackWave]`). Os `vector` do módulo viram slices.

| Original | Go | O que faz |
|---|---|---|
| `TAttackWave::TAttackWave` (×2), `~TAttackWave` (×2) | `NewAttackWave`, `AttackWave.Destroy` | a onda vazia (raça −1, raio `INT_MAX`); o destrutor apaga a mensagem |
| `priority_queue<…, TAttackWave*>::insert`, `deleteMin` | `Heap.Insert`, `Heap.DeleteMin` | o heap binário de mínimo (a descida com o quirk da fatia 3a) |
| `LoadMonsterRaid(file, start, …)` | `monsterscript.Raids.Load` | `Description` (opcional), `Type` (`BigRaid`), `Date` ou `Interval`, e as ondas (`Delay` e `Position`, `Spread`, `Race`, `Count`, `Radius`, `Lifetime`, `Message`, `Inventory`, `Location`); com `start` ≥ 0 cada onda vai à fila para a rodada `start + delay`; senão, só o cabeçalho e a duração (o fim da onda que acaba por último, 3.600 sem `Lifetime`) |
| `LoadMonsterRaids` | `monsterscript.Raids.LoadAll` | de cada `.evt` do diretório, o cabeçalho; com data, a invasão cai nela se está antes do reinício (`RebootTime`); periódica, se cabe antes do reinício e o sorteio do intervalo cai antes dele, numa hora sorteada; das grandes sorteadas, só a de maior sorte, e nenhuma se uma grande tem data |
| `ProcessMonsterRaids` | `Registry.ProcessRaids` | cada onda que chegou: a mensagem a todos, de `MinCount` a `MaxCount` monstros (cada um num campo livre fora da zona de proteção perto da posição espalhada, com o tempo de vida e o raio) e os objetos sorteados (a chance em 0–999) na mochila de um deles (criada se não há): armas, escudos, arcos, arremessáveis, varinhas, os que se gastam e os que expiram na mochila, o resto na criatura; o que cai no chão é apagado, e a mochila vazia também |
| `InitCr` | `creatures.Module.Init` | o registro (as cadeias por bloco e o próximo ID), as raças, as invasões, a lista vazia, os jogadores, os NPCs e monstros e as estatísticas zeradas (`InitCrskill` é vazio) |
| `ExitCr` | `creatures.Module.Exit` | as estatísticas, os jogadores e os NPCs e monstros |

### Quirks preservados
| Quirk | Onde |
|---|---|
| A mensagem vai com o formato `"%s%"` (o `%` sobra) | `ProcessMonsterRaids` |
| A posição 0 conta como "sem posição" | `LoadMonsterRaid` |
| Uma chave desconhecida da onda é ignorada sem consumir o valor | `LoadMonsterRaid` |
| A falha ao criar na mochila para os objetos daquele tipo; a de criar na criatura, a de apagar e a de apagar a mochila não são pegas | `ProcessMonsterRaids` |
| Um erro de leitura não é pego: para o carregamento (e `InitCr`) | `LoadMonsterRaids` |

### Não reproduzido
- O nome de arquivo NULL e os ponteiros de retorno NULL de `LoadMonsterRaid` (só `LoadMonsterRaids` a chama, com eles).

### Emulador
- As invasões: o mundo da CRP-2 com chão, pedras, zonas de proteção, mochilas (com e sem coisas) e maçãs no chão; de 1 a 6 arquivos (às vezes sem `.evt`) com descrição, os tipos, datas antes e depois do reinício, intervalos, de 1 a 3 ondas com todas as chaves e um terço com um erro (o tipo, a data, o `Delay`, a posição, a raça, a contagem), o diretório às vezes ausente, a hora e o `RebootTime` sorteados; e 10 passos de `ProcessMonsterRaids` com a rodada andando. Stubs novos: `CreateMonster` (`"CreateMonsterSeq"`), `GetBodyContainer` (`"BodyContainer"`), `CreateAtCreature` (`"CreateAtSeq"`, `"CreateAtRet"`), `BroadcastMessage` (o formato e o argumento) e, para `InitCr`, `LoadRaces` e `LoadMonsterRaids` (lançam o próximo de `"…Seq"`), `InitPlayer`, `ExitPlayer`, `InitNonplayer`, `ExitNonplayer` e `WriteKillStatistics`. O `random` do stub põe o valor sorteado na faixa (`min + v % (max − min + 1)`).

## 7. Dependências
- **Chama:** o leitor de script (`TReadScriptFile`), `setTypeID` (objects.c), `GetSkillByName` (crskill.c), `AddDynamicString` (strings.c), `TOutfit::load` (dbfuncs.c), `opendir`/`readdir`.
- **É chamado por:** `InitCr` (a carga), os monstros e as invocações (crnonpl.c, magic.c), `TSkillBase::SetSkills` (os skills da raça); o registro e as buscas, por quase todo o jogo (movimento, combate, magias, envios).

## 8. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CRM-1 | **Raças:** 240 casos, em 3 pedaços, cada um com até 6 arquivos (às vezes não `.mon`, só `.mon` ou sem o diretório) de raças sorteadas com as chaves em ordem aleatória e maiúsculas misturadas: nomes com Latin-1, roupas e disfarces, cadáveres (às vezes tipos inválidos), cada sangue, os oito números, a estratégia, flags conhecidas e desconhecidas, skills, falas (vazias e com Latin-1), inventário e magias de cada forma e efeito; um em cada cinco com um erro (sem `RaceNumber`, número inválido, raça repetida, sangue, skill, forma ou efeito desconhecido, intervalo 0, chave desconhecida, símbolo errado). Compara a exceção, os erros, os `print`, as 512 raças inteiras (com cada skill, fala, objeto e magia) e, depois, 40 consultas de raça com números válidos e inválidos. Cobertura: 100%, menos a falha de `AddDynamicString` | L2 | pass |
| Mutação | 72 mutações: a estratégia e os cadáveres iniciais, a faixa das raças, o texto do erro e o que cada consulta devolve com um número inválido, cada campo devolvido; a extensão `.mon` e o tamanho, a parada no primeiro erro, o erro do diretório; o `print`, `RaceNumber`, a faixa, a raça repetida, a roupa inicial, o fechamento; cada chave e o campo que ela grava, a ordem dos dois cadáveres, cada sangue, a ordem da estratégia, o fim das listas, o skill desconhecido e a ordem dos seis números, a fala contada antes de lida, o objeto e a ordem do máximo e da probabilidade, a magia contada antes de lida, as flags (pares trocados, o liga-desliga), o número de parâmetros de cada forma e efeito, a seta, a roupa empacotada e o disfarce, a duração, o intervalo 0. **69 de 69 não equivalentes detectadas**, uma depois de reforçar o gerador (flags separadas por `;`). Equivalentes: a checagem de identificador (o `getIdentifier` dá o mesmo erro) e dois dos `setTypeID` repetidos (depois do primeiro o tipo já é válido) | L2 | pass |
| CRM-2 | **Registro e buscas:** 40 mundos com 250 operações (10.000), em 2 pedaços, com criaturas de cada tipo (e um tipo que nenhuma máscara pega) em posições dentro e fora dos setores e em (0, 0): `SetID` com IDs de jogador (repetidos), de monstro (com `NextCreatureID` em cima dos que existem) e de novo; `DelID` de quem está, de quem não está e na mesma lista do hash; `SetInCrList` e `DelInCrList` (com repetidos); `InsertChainCreature` (com 0 e com x/y), `DeleteChainCreature` e `MoveChainCreature` (inclusive NULL e para fora do mapa); uma criatura que sai do hash dentro de uma cadeia; `GetCreature` por ID (0, de jogador, de monstro, que não existem) e por objeto; `IsCreaturePlayer`; as três buscas (raios até 19, cada máscara, criatura e objeto que não existem) até o fim e de novo com `initSearch`; e as estatísticas (as quatro funções, com "human" atacando e morrendo). Compara as chamadas, os erros e, depois de cada operação, `HashList` inteira, `CreatureList`, `NextCreatureID`, `FirstChainCreature` inteira, cada criatura (ID e próxima da cadeia), as estatísticas e o mapa. Cobertura das duas fatias: 100%, menos a raça fora da faixa | L2 | pass |
| Mutação (fatia 2) | 61 mutações: o limite dos IDs de jogador, o tamanho do hash, a origem, o tamanho, os limites e a célula de erro da matriz e a ordem de linhas e colunas; o ID 0 e a busca na lista do hash; em `SetID` o erro de ID já dado, o repetido de jogador, a ordem do próximo ID, os 16 repetidos e o avanço; a entrada no hash e as duas saídas de `DelID` com os seus erros (e o ID com sinal); a entrada e a troca de `CreatureList` e a busca que continua; em `InsertChainCreature` os dois eixos 0, o encadeamento e o bloco; em `DeleteChainCreature` a cabeça, o erro de criatura que não existe, a religação e o erro final; as duas condições e a saída de `MoveChainCreature`; a máscara dos NPCs, a criatura pulada, o fim de uma busca que não começa, as coordenadas do objeto, o retângulo, o bloco inicial, o reinício, os limites dos blocos e do mapa, a criatura que não existe, os limites do retângulo e as máscaras; "human", os dois contadores, a raça sem uma das contagens, o nome da raça 0, "artigo nome", a ordem das contagens e o zerar. **59 de 59 não equivalentes detectadas**, cinco depois de reforçar o gerador (o bloco logo depois do fim da matriz, `NextCreatureID` passando de 0xffffffff, a lista do hash de 0xffffffff, a busca recomeçada em volta da criatura pulada, 17 IDs de monstro repetidos, `DeleteChainCreature` de quem não está numa cadeia, a criatura que sai do hash dentro de uma cadeia). Equivalentes: terminar a busca de uma criatura que não existe e a checagem de busca terminada (a busca de estado zerado e a terminada devolvem 0 do mesmo jeito) | L2 | pass |
| CRM-3 | **A criatura:** 40 mundos com 200 operações (8.000), em 2 pedaços, num mapa com chão, paredes, pedras, fogo, criaturas (de jogadores e de monstros), zonas de proteção e campos sem logout, e criaturas criadas pelo construtor do original sobre campos sorteados (e sorteados de novo depois), com conexão ou não, no hash e às vezes na lista (inclusive NULL): `StartLogout`, `LogoutPossible` e `BlockLogout` (com lag, fim de jogo, `NO_LOGOUT_BLOCK`, os tempos em volta da rodada e o tipo de mundo), `GetHealth` e `GetSpeed` (vida e máximo em 0, 1, negativos; sem `GoStrength`), `Death`, `MovePossible` a pé e num pulo, `IsPeaceful`, `GetMaster` e os estímulos, `SetTimer` de comida, luz e alma e `ProcessSkills`, `ProcessCreatures` com a rodada andando, `MoveCreatures` e `deleteMin` com chaves repetidas e a fila vazia. Compara as chamadas, os erros, o retorno, os campos de cada criatura, os skills e a lista de temporizadores, a fila, `ServerMilliseconds`, o registro e o mapa. Cobertura de `creature.go`: 100% | L2 | pass |
| Mutação (fatia 3a) | 87 mutações: `NO_LOGOUT_BLOCK` e o mundo sem PvP; cada campo que o construtor zera (e o raio e a perda de inventário); em `StartLogout` a marca, o `force`, o lag, o aviso ao cliente (o tipo e a conexão), os 60 s; em `LogoutPossible` cada condição, os limites da luta e do lag, o campo sem logout, a permissão e os códigos; em `BlockLogout` o mundo, o tipo, o direito, o jogador sem conexão, as duas condições da zona de proteção, o fim da luta, o `CheckState` e a rodada; a vida máxima, o erro, a porcentagem; a velocidade e o skill que falta; a morte; o pulo, o `UNPASS` e o `AVOID`; `IsPeaceful`; o heap (o topo, os limites, o desempate, a descida, o erro); em `ProcessSkills` o temporizador e o erro; em `ProcessCreatures` o intervalo, a morte, a zona de proteção, a vida e a mana, os dados do jogador, o estado, o fim do bloqueio, a morte sem vida, a saída, a vida zerada e o índice depois do `delete`; em `MoveCreatures` o relógio, a hora e quem executa. **84 de 84 não equivalentes detectadas**, quatro depois de reforçar o gerador (a conexão que o construtor zera, pedras, fogo e jogadores no chão, chaves repetidas na fila) e de espelhar no teste a vocação ativa (com `PREMIUM_ACCOUNT`). Equivalentes: a vida negativa (com o mínimo 0, `Get` nunca é negativo) e dois limites da descida do heap (a última posição é a cópia do próprio elemento que desce) | L2 | pass |
| CRM-4 | **A morte:** 40 mundos com 120 operações (4.800, um terço destrutores), em 2 pedaços, sobre o mundo da CRP-3 (as operações dela no meio): criaturas mortas ou não, das 12 raças (ou da 0), dos dois sexos, jogadores, monstros e NPCs, `LoseInventory` 0, 1 e 2, com e sem assassino, com o objeto no mapa, NONE ou que não existe, com conexão ou não, de 0 a 10 objetos no corpo, até três conexões que a conhecem (às vezes de outra criatura), e `CreatePool`, `Create`, `Delete`, `Change` e `Move` lançando (inclusive 4 e 31). Compara as chamadas, os erros, os `Log`, as conexões soltas, a lista de temporizadores, o hash, a lista, as cadeias e o mapa inteiro. Cobertura de `death.go`: 100% | L2 | pass |
| Mutação (fatia 3b) | 65 mutações: os dois líquidos, os dois `RESULT` calados, o atraso do `Logout`, as posições do corpo, o zerar de `FirstKnowingConnection` no construtor; em `~TCreature` a morte (a poça, o cadáver, o erro), o objeto no mapa (as duas condições) e `DelOnMap`, `ToDoClear`, o `Logout` (o tipo e a conexão), a lista, o ID e `DelID`, a lista das conexões (o erro e a soltura), os skills; na poça o sangue (vermelho e gosma), a poça e o campo, as três condições do erro; no cadáver o sexo (as duas formas), o campo mágico (a condição, a flag dos outros, a contagem e o erro do `Delete`), o valor e o campo do `Create` e o erro dele, o `Log`, o texto (o jogador, o nome, o assassino, "He"/"She", o `Change`, o atributo), a perda (0, a posição, o objeto vazio, cada uma das três condições, o sorteio), o `Move` (quem, a contagem, o erro) e a gravação (as duas condições). **64 de 64 não equivalentes detectadas**, cinco depois de reforçar o gerador (o lixo que o construtor zera na lista das conexões, criaturas sem ID, containers no corpo e o texto do cadáver comparado). Equivalente: o objeto NONE (`Exists` já o recusa) | L2 | pass |
| CRM-5 | **O dano:** 40 mundos com 150 operações (6.000, metade danos), em 2 pedaços, sobre o mundo da CRP-3: vítimas jogadores, monstros e NPCs, mortas ou não, conectadas ou não, invisíveis, com a vida de 1 a 500, a mana, o escudo de mana ligado ou só com valor, o veneno já ligado e de 0 a 10 peças no corpo; atacantes (ou nenhum) jogadores, monstros e NPCs das raças humana e outras, com quem os comanda (outro, um que não existe, o próprio); `INVULNERABLE`; os danos −5, 0, 1, 2, 7, 30, 99, 250 e 1.000 dos tipos físico, veneno, fogo, energia, os três que ficam, dreno de vida, dreno de mana e dois inválidos; a força da armadura, quem mais feriu (jogadores, monstros, a vítima, um que não existe, IDs fora da faixa), `IsAttackJustified` e `Change`, `Delete` e `CreatePool` lançando. Compara o dano devolvido e o `RESULT` lançado, as chamadas, os erros, os `Log`, a vítima e o atacante (campos, skills e temporizadores), as estatísticas de mortes, o hash, a lista e o mapa. Cobertura de `damage.go`: 100% | L2 | pass |
| Mutação (fatia 3c) | 175 mutações: cada tipo de dano, os skills de estado, as mensagens, os efeitos e as cores (de cada sangue e de cada tipo), os anúncios, os bloqueios de 60 e 900 rodadas, `INVULNERABLE` e o Amulet of Loss; a morta e o NPC; a marca (a conexão, o atacante, o valor); a metade entre jogadores (o tipo do atacante, os três danos que ficam, o arredondamento); quem comanda e o ID do atacante; os bloqueios (de quem, a zona); o ataque registrado (as duas condições e quem); os dois "sem dano"; os danos que ficam (as imunidades, o limite do veneno, as divisões, os ciclos, a origem); a força da armadura e o limite; cada imunidade; o estímulo; a invisibilidade (as três condições, o temporizador, a roupa, os avisos); o dreno de mana (o limite, o zero, a mana, a mensagem, o efeito); o escudo de mana (as duas condições, o limite, a mana, a mensagem e o nome, os dados, o resto); a vida, a lista de quem lutou (quem e as metades), o tipo inválido, as mensagens (o jogador, o plural, o nome, os dados), o limite da morte, o anúncio; a armadura (as posições, o fim sem dano, `PROTECTION`, `CLOTHES`, a posição, o tipo protegido, a redução sem sinal, o desgaste, os usos, o `RESULT` não pego, o tipo gasto, o erro); o sangue (o inválido, as poças, o líquido, a poça); a morte (o jogador, o corpo, `CLOTHES`, a posição, o inventário salvo, o `Delete`, o nível, a morte, os bloqueios, as estatísticas, o assassino, o comandante, a observação de cada causa, o laço, as condições do segundo assassino, a faixa de jogador, o jogador nulo, a justiça, o registro, a injustiça consigo, a observação gasta) e `GetPlayer`. **173 de 173 não equivalentes detectadas**, uma depois de reforçar o gerador (uma criatura disfarçada de objeto). Equivalentes: a zona no bloqueio de 900 rodadas (o de 60, logo antes, já a ligou) e parar no `GetPlayer` nulo (só acontece na última volta) | L2 | pass |
| CRM-6 | **Invasões:** 160 mundos, em 2 pedaços: `LoadMonsterRaids` (as duas leituras de `LoadMonsterRaid`) e 10 `ProcessMonsterRaids` cada, com `CreateMonster` falhando, corpos com e sem mochila, `Create`, `CreateAtCreature` e `Delete` lançando e objetos que caem no chão. Compara o erro, as chamadas (inclusive cada `random`), os erros, os `print`, a fila (as chaves, as ondas, as mensagens e os objetos), os monstros (o raio e o tempo de vida) e o mapa. Cobertura das funções novas: 100%, menos o ponteiro NULL, as falhas da tabela de textos e a segunda leitura de um arquivo que já passou | L2 | pass |
| CRM-7 | **`InitCr` e `ExitCr`:** 12 casos com lixo no próximo ID, na lista e nas estatísticas, às vezes com `LoadRaces` ou `LoadMonsterRaids` falhando. Compara a ordem dos passos, o erro, as cadeias (o tamanho e os blocos), o próximo ID, a lista e as estatísticas. Cobertura: 100% | L2 | pass |
| Mutação (fatia 4) | 112 mutações: a onda vazia (a raça e o raio), a mensagem apagada, a subida do heap (a comparação, o pai, a chave); em `ProcessMonsterRaids` o modo da mensagem, a mochila, a chance, a rodada, o `print`, a mensagem e o formato, a contagem (o limite e a faixa), o espalhamento, a busca e a zona de proteção, o `CreateMonster`, o tempo de vida (a condição e a soma), o raio, a lista dos monstros, o `RESULT` que sobe, a onda apagada, a chance (o limite), o monstro sorteado, a mochila (a condição, o tipo, o valor, o erro), a quantidade, o `print`, o acumulável, a repetição, as flags que vão na mochila, o valor e o erro do `Create`, o valor do `CreateAtCreature`, o objeto no chão (o container e o `Delete`) e a mochila vazia; em `LoadMonsterRaid` a duração padrão, o zerar, o `print`, a descrição, o tipo, a grande, a data e o intervalo, o `delay`, o laço das ondas, as três checagens, a rodada, a duração (cada parte e o máximo), o apagar da onda, as chaves (o fim, `location`, `spread`, a raça, a contagem, o raio, o tempo de vida, a mensagem, o inventário); em `LoadMonsterRaids` o tempo até o reinício (três formas), o `.evt`, o `print`, a janela da data (três formas), a rodada da data, a grande com data (três formas), o periódico (quatro condições), a grande e a pequena, a hora sorteada, a sorte, a melhor e a sua duração; e cada passo de `InitCr` e `ExitCr`. **107 de 107 não equivalentes detectadas**, doze depois de reforçar o gerador (a tabela de textos comparada, probabilidades e limites exatos, um objeto acumulável que vai na mochila, posições com um eixo zerado, a contagem negativa, outro identificador no lugar de `Type`, datas no limite e o reinício a uma hora exata). Equivalentes: parar e continuar sem monstros (a lista não cresce), o zerar da duração e a lista zerada em `InitCr` (em Go, a estrutura nova já vem zerada), a sorte 99 no lugar de 100 (o sorteio vai até 99) e a data negativa (o cabeçalho guarda o número sem o sinal) | L2 | pass |
