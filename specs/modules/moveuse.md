# Módulo original: `moveuse.c` (as regras de mover e usar)

- **Status da spec:** completa (2026-12-03). O módulo é o motor de regras de `moveuse.dat`: para cada evento (usar, usar em outro objeto, mover, colidir, separar), as regras "condições -> ações" que o jogo confere e executa; e as ações especiais (os depots, as cartas, as portas, a comida, os líquidos, as armas). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. A carga** | `LoadParameters`, `LoadCondition`, `LoadAction`, `LoadDataBase`, `InitMoveUse`, `ExitMoveUse` e os vetores | **feita** (2026-12-02) |
| **2. As condições** | `GetEventObject`, `Compare`, `CheckCondition` | **feita** (2026-12-02) |
| **3. As ações simples** | `CreateObject`, `ChangeObject`, `MoveOneObject`, `MoveAllObjects`, `DeleteAllObjects`, `ClearField`, `TextEffect` | **feita** (2026-12-02) |
| **4. Executar** | `ExecuteAction`, `HandleEvent` | **feita** (2026-12-02) |
| **5. Os depots e as cartas** | `LoadDepotBox`, `SaveDepotBox`, `SendMail`, `SendMails` | **feita** (2026-12-02) |
| **6a. Usar (containers, baús, líquidos, comida, textos, informação)** | `UseContainer`, `UseChest`, `UseLiquidContainer`, `UseFood`, `UseTextObject`, `UseAnnouncer` | **feita** (2026-12-02) |
| **6b. Usar (portas, armas, trocas e a escolha)** | `UseKeyDoor`, `UseNameDoor`, `UseLevelDoor`, `UseQuestDoor`, `UseWeapon`, `UseChangeObject`, `UseObject`, `UseObjects` | **feita** (2026-12-02) |
| **7. Os eventos de movimento** | `MovementEvent`, `SeparationEvent`, `CollisionEvent` | **feita** (2026-12-03) |

- **Destino Go:** [`internal/game/domain/moveuse`](../../internal/game/domain/moveuse) (o banco e as regras) e [`internal/game/interfaces/persistence/moveusefile`](../../internal/game/interfaces/persistence/moveusefile) (a leitura de `moveuse.dat`).
- **Prova:** [`test/differential/moveusedb_test.go`](../../test/differential/moveusedb_test.go) (fatia 1), [`moveusecond_test.go`](../../test/differential/moveusecond_test.go) (fatia 2), [`moveusesimple_test.go`](../../test/differential/moveusesimple_test.go) (fatia 3), [`moveuseexec_test.go`](../../test/differential/moveuseexec_test.go) (fatia 4), [`moveusemail_test.go`](../../test/differential/moveusemail_test.go) (fatia 5), [`moveuseuse_test.go`](../../test/differential/moveuseuse_test.go) (fatia 6a), [`moveuseuse2_test.go`](../../test/differential/moveuseuse2_test.go) (fatia 6b), [`moveuseevents_test.go`](../../test/differential/moveuseevents_test.go) (fatia 7).

## 1. Fatia 1: a carga

O `moveuse.Database` guarda `MoveUseConditions` (`Conditions`), `MoveUseActions` (`Actions`), `MoveUseDatabases[evento]` (`Rules`, os índices a partir de 1 das condições e das ações de cada regra) e `DelayedMail` (`DelayedMails`). Os vetores do original guardam o que havia de uma carga a outra; os slices do Go também (`grow` reaproveita a capacidade).

| Original | Go | O que faz |
|---|---|---|
| `LoadDataBase()` | `moveusefile.LoadDataBase` | o `print`; lê `<DATAPATH>/moveuse.dat`: `BEGIN "nome"` e `END` são ignorados; cada regra é `evento, condição, condição… -> ação, ação…` (os eventos `use`, `multiuse`, `movement`, `collision`, `separation`; outro é "Unknown event type"); uma condição pode começar com `!` (1) ou `~` (2); sem `->`, o erro; o `print` com o número de regras de cada evento |
| `LoadCondition(arquivo, condição)` | `loadCondition` | o nome (26 condições: `IsPosition` a `Random`) dá o tipo e os parâmetros |
| `LoadAction(arquivo, ação)` | `loadAction` | o nome (38 ações: `CreateOnMap` a `NOP`) dá o tipo e os parâmetros |
| `LoadParameters(arquivo, parâmetros, n, tipos…)` | `loadParameters` | com o token atual no `(`, lê os n parâmetros separados por vírgula e o `)`, e passa ao próximo token; sem parâmetros, não lê nada. Os tipos: objeto (`null`, `obj1`, `obj2`, `user`, `temp`), tipo de objeto (que exista), flag, atributo de tipo, atributo de instância, coordenada (empacotada), vetor (empacotado relativo), direito (`premium_account` 0, `special_moveuse` 55), skill, número, texto (uma string dinâmica) e comparação (`<`, `L`, `=`, `G`, `>`, `N`); um nome ruim é o erro do script. Mais de 5 parâmetros é o erro (não acontece) |
| `InitMoveUse()` | `moveusefile.InitMoveUse` | as condições e as ações do zero, a carga e as cartas do zero (uma exceção da carga sai antes) |
| `ExitMoveUse()` | `Database.Exit` | o erro de cada carta não entregue |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| Uma condição ou ação de nome desconhecido não é erro: fica com o tipo e os parâmetros que o vetor já tinha (de uma carga anterior, ou 0) | `loadCondition`, `loadAction` |
| Depois das ações, um texto solto é pulado | `LoadDataBase` |
| Uma ação sem parâmetros não lê parênteses: `NOP()` deixa o `(` como o começo da próxima regra (o erro de identificador) | `loadParameters` |
| Um erro no meio deixa as regras, as condições e as ações já lidas (e os números) | `LoadDataBase` |

### Emulador (fatia 1)
- **O mundo:** o do mapa (o catálogo de objetos nos dois lados e as strings dinâmicas), com os vetores montados pelo construtor estático do original.
- **Os arquivos:** sorteados, com blocos `BEGIN`/`END` (às vezes sem o `END`), regras dos cinco eventos (às vezes um evento desconhecido), as condições e as ações com os parâmetros de cada tipo (às vezes um valor ruim: um objeto, um tipo fora do catálogo, uma flag, um atributo, um direito, uma skill ou uma comparação desconhecidos), `!` e `~`, nomes desconhecidos, textos soltos e tokens estragados.
- **O que o teste compara:** a exceção, os `print`, os erros, os números e cada condição, ação e regra dos cinco eventos; a cada mundo, 40 cargas seguidas (os vetores guardam o que havia) e o `ExitMoveUse`.

## 1a. Fatia 2: as condições

Em [`condition.go`](../../internal/game/domain/moveuse/condition.go); o mundo é o `moveuse.CondEnv`. Os objetos de um evento são o usuário, `obj1`, `obj2` e o temporário (`temp`, que algumas condições guardam para as ações).

| Original | Go | O que faz |
|---|---|---|
| `GetEventObject(n, usuário, obj1, obj2, temp)` | `GetEventObject` | `null` é nenhum; `obj1`, `obj2`, `user`, `temp`; outro número é o erro e nenhum |
| `Compare(a, op, b)` | `Compare` | `<`, `=`, `>`, `G` (≥), `L` (≤), `N` (≠); outro operador é o erro e falso |
| `CheckCondition(evento, condição, usuário, obj1, obj2, temp)` | `CheckCondition` | o teste do tipo (abaixo); `!` o inverte; `~` dá sempre verdadeiro (o teste acontece, com os efeitos); outro modificador é falso; um tipo desconhecido é o erro e falso |

| Condição | Teste |
|---|---|
| `IsPosition(o, [x,y,z])`, `IsType(o, t)`, `IsCreature(o)`, `HasFlag(o, f)` | a posição, o tipo (99 para criatura), a flag do tipo |
| `IsPlayer(o)`, `MayLogout(o)`, `HasProfession(o, p)`, `HasRight(o, r)`, `HasQuestValue(o, n, op, v)` | o objeto de um jogador: ele mesmo, `LogoutPossible` 0, a profissão efetiva, o direito, o valor de missão |
| `HasTypeAttribute(o, a, op, v)`, `HasInstanceAttribute(o, a, op, v)`, `HasText(o, texto)` | o atributo do tipo ou do objeto comparado; o texto do objeto igual |
| `IsPeaceful(o)`, `HasLevel(o, op, v)`, `TestSkill(o, skill, v, chance)` | de qualquer criatura: o virtual `IsPeaceful`, o nível, o `Probe` do skill (aprendendo; um skill fora de 0–24 é o erro) |
| `CountObjects(o, op, n)`, `CountObjectsOnMap([x,y,z], op, n)` | os objetos do campo do objeto ou da coordenada |
| `IsObjectThere([x,y,z], t)`, `IsCreatureThere([x,y,z])`, `IsPlayerThere([x,y,z])` | o primeiro do tipo (ou criatura) no campo vai para `temp`; existe (e é de um jogador) |
| `IsObjectInInventory(o, t, valor)` | o objeto do tipo no inventário da criatura vai para `temp` |
| `IsProtectionZone(o)`, `IsHouse(o)`, `IsHouseOwner(o, jogador)` | o campo do objeto; a casa dele é do jogador |
| `IsDressed(o)` | uma roupa (`CLOTHES`, senão o erro) no lugar do corpo dela (`BODYPOSITION`) |
| `Random(n)` | `random(1, 100) <= n` |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| `~` torna a condição sempre verdadeira, mas o teste roda (o `temp`, o `Probe` que aprende, o `random`) | `CheckCondition` |
| `HasLevel`, `IsPeaceful` e `TestSkill` valem para qualquer criatura; as outras só para jogadores | `CheckCondition` |
| `TestSkill` registra o erro do skill inválido só depois de conferir que o objeto é uma criatura | `CheckCondition` |
| `CountObjects` conta o campo inteiro onde o objeto está (não o conteúdo dele) | `CheckCondition` |

### Não reproduzido (fatia 2)
| Diferença | Por quê |
|---|---|
| `HasText` com o texto vazio (a string dinâmica 0, NULL) faz `strcmp` com NULL no original; aqui é a string vazia | ponteiro nulo |

### Emulador (fatia 2)
- **O mundo:** o de reagir (os jogadores e as criaturas com os objetos no mapa, o inventário, as casas), com strings dinâmicas e objetos de texto.
- **O real e os stubs:** o mapa, os objetos, `CountObjectsInContainer`, `GetInventoryObject`, `GetObjectBodyPosition`, `LogoutPossible`, o `Probe` dos skills e `random` são os de verdade; `GetCreature(Object)`, `IsPeaceful`, a profissão efetiva, `GetQuestValue`, `CheckRight`, `IsProtectionZone` e `IsOwner` são stubs.
- **O sorteio:** cada condição com o tipo (às vezes desconhecido), o modificador (às vezes inválido) e os parâmetros (os objetos, às vezes um número ruim; coordenadas dos objetos ou de campos; tipos, flags, atributos, operadores, às vezes ruins; skills, às vezes inválidos), sobre quatro objetos sorteados (criaturas, coisas, textos, nenhum).
- **O que o teste compara:** o resultado, o `temp`, as chamadas e os erros.

## 1b. Fatia 3: as ações simples

Em [`simple.go`](../../internal/game/domain/moveuse/simple.go); o mundo é o `moveuse.ObjectEnv`.

| Original | Go | O que faz |
|---|---|---|
| `CreateObject(con, tipo, valor)` | `CreateObject` | num container do corpo, `CreateAtCreature` no dono; senão `Create`. `CONTAINERFULL`, `TOOHEAVY` e `NOTTAKABLE` tentam de novo no campo de `con`; outro RESULT é o erro e nenhum |
| `ChangeObject(obj, tipo, valor)` | `ChangeObject` | uma pilha de mais de um é separada antes (o resto fica em `con`); `CONTAINERFULL` troca `con` pelo campo; `TOOHEAVY` leva o objeto ao campo; `NOROOM` numa pilha leva o resto ao campo de `con`; outro RESULT volta. O objeto que some no meio é o erro (1, 2, 3) |
| `MoveOneObject(obj, con)` | `MoveOneObject` | uma criatura só vai a um campo; poças e campos mágicos somem; o RESULT é o erro (menos `DESTROYED`), e com `CONTAINERFULL` o objeto some |
| `MoveAllObjects(obj, dest, exceto, imóveis)` | `MoveAllObjects` | do último ao primeiro, recursivo; `dest` tem de ser um campo; poças e campos somem; os `UNMOVE` ficam sem o flag |
| `DeleteAllObjects(obj, exceto, imóveis)` | `DeleteAllObjects` | do último ao primeiro; uma criatura é o erro; os `UNMOVE` ficam sem o flag (menos poças e campos) |
| `ClearField(obj, exceto)` | `ClearField` | os objetos depois de `obj` vão ao primeiro vizinho (leste, sul, oeste, norte) com chão e sem `UNPASS`; sem nenhum, ao primeiro onde se pode pular |
| `TextEffect(texto, x, y, z, raio)` | `TextEffect` | o texto (modo `0x10`) aos jogadores conectados no raio: até 7, no mesmo andar; até 30, no mesmo andar ou ambos na superfície; além, todos |

### Quirks preservados (fatia 3)
| Quirk | Onde |
|---|---|
| `GetObjectCoordinates(dest)` roda no `catch` mesmo com `DESTROYED` (o erro de `dest` inexistente aparece sem a mensagem da exceção) | `MoveAllObjects` |
| `NOROOM` numa pilha move o resto para o campo de `con` (o container original), não do objeto | `ChangeObject` |
| Na recursão, `except` só é testado depois de mover os seguintes | `MoveAllObjects`, `DeleteAllObjects` |

### Emulador (fatia 3)
- **O mundo:** o de reagir (os campos com objetos, containers, criaturas e pilhas cumulativas), com jogadores de teste (um `TPlayer` falso com a conexão em `+0x318`).
- **O real e os stubs:** o mapa, os objetos, `JumpPossible` e `GetObjectCreatureID` são os de verdade; `Create`, `CreateAtCreature`, `Change`, `Move` e `Delete` são stubs com a sequência sorteada de RESULTs (`NOTTAKABLE`, `NOROOM`, `TOOHEAVY`, `CONTAINERFULL`, `DESTROYED`, outro); `TFindCreatures`, `GetPlayer`, `TConnection::GetPosition` e `SendTalk` também.
- **O que o teste compara:** o objeto criado, o RESULT que escapa, as chamadas (com os argumentos) e os erros.
- **Sem cobertura:** o container do corpo em `CreateObject` (os jogadores do mundo não têm inventário no mapa) e `NOROOM` numa pilha em `ChangeObject` (raro).

## 1c. Fatia 4: executar

Em [`execute.go`](../../internal/game/domain/moveuse/execute.go); o mundo é o `moveuse.ActionEnv` (o das ações simples e o resto) e, no evento, o `moveuse.EventEnv` (as condições e as ações).

| Original | Go | O que faz |
|---|---|---|
| `ExecuteAction(evento, ação, usuário, obj1, obj2, temp)` | `ExecuteAction` | a ação do tipo (abaixo); um tipo desconhecido é o erro; um `RESULT` das ações é o erro "Exception %d (Aktion %d)" (os `throw -1` das ações, `-1`) |
| `HandleEvent(evento, usuário, obj1, obj2)` | `Database.HandleEvent` | com mais de 10 eventos um dentro do outro, o erro e falso; senão, as regras do evento em ordem, cada uma com o `temp` do zero: a primeira cujas condições valem (sem condições, vale) executa as ações e dá verdadeiro |

| Ações | O que fazem |
|---|---|
| `CreateOnMap`, `Create` | `CreateObject` na coordenada ou no container do objeto; o objeto criado vai para `temp` |
| `MonsterOnMap`, `Monster` | `CreateMonster(raça, x, y, z, 0, 0, true)` na coordenada ou na do objeto |
| `EffectOnMap`, `Effect`, `TextOnMap`, `Text` | `GraphicalEffect` no campo; `TextEffect` com a string dinâmica e o raio |
| `ChangeOnMap`, `Change`, `ChangeRel` | o primeiro do tipo no campo (vai para `temp`; sem ele, o erro) ou o objeto, `ChangeObject` |
| `SetAttribute`, `ChangeAttribute` | `Change` do atributo: o valor, ou o atual mais o número |
| `SetQuestValue`, `Damage`, `SetStart`, `Logout` | do jogador (ou da criatura): o valor de missão, o dano (o atacante é a criatura do objeto ou o dono de um campo mágico recente), a nova posição de partida (o `Log` e `SaveData`), o logout forçado |
| `WriteName`, `WriteText` | o texto (com `%N` trocado pelo nome; mais de 200 é o throw) num objeto `TEXT`; o autor fica 0 |
| `MoveAllOnMap`, `MoveAll`, `MoveAllRel`, `MoveTopOnMap`, `MoveTop`, `MoveTopRel`, `Move`, `MoveRel`, `Retrieve` | `MoveAllObjects` e `MoveOneObject` para a coordenada (absoluta ou relativa); `Retrieve` traz o objeto de cima de um campo vizinho, se não for `UNMOVE` |
| `DeleteAllOnMap`, `DeleteTopOnMap`, `DeleteOnMap`, `Delete`, `DeleteInInventory` | `DeleteAllObjects`, `Delete` (um nos usos, tudo nos movimentos), `DeleteAtCreature` (um) |
| `Description` | `GetInfo` do objeto ao jogador (`SendMessage` modo `0x16`, com ponto) |
| `LoadDepot`, `SaveDepot`, `SendMail` | `LoadDepotBox`, `SaveDepotBox` e `SendMail` (fatia 5) |

### Quirks preservados (fatia 4)
| Quirk | Onde |
|---|---|
| `MoveAll` e `MoveAllRel` tiram do movimento o primeiro objeto do container (não o objeto do evento); `MoveAllRel` usa a coordenada desse primeiro | `ExecuteAction` |
| `DeleteAllOnMap` não apaga o primeiro objeto do campo (é o `except`) | `ExecuteAction` |
| `MoveTop`, `MoveTopRel` e `MoveTopOnMap` movem os objetos depois do objeto, não ele | `ExecuteAction` |
| `ChangeAttribute` com o resultado ≤ 0 dá 1 se o atributo era diferente de 0 (e 0 se era 0) | `ExecuteAction` |
| O atacante de `Damage` é o dono (`RESPONSIBLE`) de um campo mágico quando `CronInfo + 5 > TOTALEXPIRETIME` (sem sinal) | `ExecuteAction` |
| `SetQuestValue` e `Damage` leem o tipo de novo para a mensagem de erro | `ExecuteAction` |
| `Description` sem descrição manda "(null)." | `ExecuteAction` |
| A profundidade de `HandleEvent` é conferida antes de subir (11 eventos rodam) | `HandleEvent` |

### Não reproduzido (fatia 4)
| Diferença | Por quê |
|---|---|
| `WriteName` e `WriteText` com a string dinâmica NULL fazem `strlen(NULL)` no original; aqui é o texto vazio | ponteiro nulo |

### Emulador (fatia 4)
- **O mundo:** o das ações simples, com as criaturas (os jogadores com a conexão em `+0x318`), objetos de texto e strings dinâmicas.
- **O real e os stubs:** o mapa, os objetos, `GetInfo`, `CronInfo`, `GetTopObject`, `GetFirstSpecObject`, `GetFirstContainerObject`, `GetCreature(id)` e as ações simples são os de verdade; `CreateMonster`, `GraphicalEffect`, `Change` do atributo, `TCreature::Damage`, `SetQuestValue`, `SaveData`, `StartLogout`, `DeleteAtCreature`, `SendMessage`, `Get/Add/DeleteDynamicString`, `LoadDepotBox`, `SaveDepotBox` e `SendMail` são stubs (os que lançam, com a sequência sorteada de RESULTs).
- **O sorteio:** a ação de cada tipo (às vezes desconhecido) com os parâmetros da carga (os objetos, às vezes um número ruim; coordenadas de objetos ou de campos; os tipos do campo; vetores; textos com `%N`, alguns longos demais) sobre quatro objetos (criaturas, coisas, textos, nenhum); no evento, de 1 a 4 regras com até 2 condições e 3 ações escritas nos vetores do original, e a profundidade (0, 3, 10, 11).
- **O que o teste compara:** o `temp`, o resultado e a profundidade do evento, as posições de partida, o `Log`, as chamadas e os erros.

## 1d. Fatia 5: os depots e as cartas

Em [`mail.go`](../../internal/game/domain/moveuse/mail.go); o mundo é o `moveuse.MailEnv`. O `TPlayer` ganhou `DepotNr` (`+0x3a0`) e a carta guardada (`TDelayedMail`) ganhou o depot e os dados.

| Original | Go | O que faz |
|---|---|---|
| `LoadDepotBox(id, nr, con)` | `LoadDepotBox` | confere a criatura, o container e o jogador; `LoadDepot` em `con`; o depot aberto (`Depot`, `DepotNr`) e o espaço livre (`GetDepotSize` com o premium menos os objetos); o print e as mensagens ("Your depot contains…", e "Your depot is full…" com o espaço negativo) |
| `SaveDepotBox(id, nr, con)` | `SaveDepotBox` | as mesmas conferências; o `Log` e o print; `SaveDepot`; fecha o depot e apaga tudo de `con` |
| `SendMail(obj)` | `Database.SendMail` | só a carta nova ou o pacote novo (a etiqueta é o primeiro objeto `PARCEL_LABEL` dentro); o nome (até 29 letras) e a cidade nas duas primeiras linhas do texto, com `Trim`; a cidade dá o depot; o destinatário com `IdentifyPlayer` (exato) ou `GetCharacterID`. Com o depot certo aberto: `Move` para ele, carimba (`Change`), o espaço livre e "New mail has arrived." (um RESULT é o erro, menos `CONTAINERFULL`, e o print). Senão: carimba, grava (`SaveObjects`), apaga e põe na fila; entrega na hora se o destinatário está no jogo (`SendMails`), senão pede o personagem (`LoadCharacterOrder`) |
| `SendMails(pd)` | `Database.SendMails` | as cartas do personagem vão para a frente do depot delas (um depot nunca gravado ganha o baú vazio depois); `Dirty`; a carta sai da fila (a última toma o lugar) |

### Quirks preservados (fatia 5)
| Quirk | Onde |
|---|---|
| A segunda linha começa depois do caractere que encerrou a primeira, mesmo que seja o 257º de um nome comprido | `SendMail` |
| Uma cidade de 256 letras ou mais estoura o buffer e apaga o nome (a carta não vai) | `SendMail` |
| Um número de depot inválido na fila vira o depot 0 | `SendMails` |
| `LoadDepotBox`, `SaveDepotBox` e `SendMail` têm `throw(RESULT)`: o RESULT de `LoadDepot`, de `SaveDepot`, do `Delete` de `SaveDepotBox` e do carimbo da carta guardada sobe (depois do que já foi feito: o `Log` e o print, o depot fechado, os objetos já apagados); outra exceção derrubaria o servidor (aqui, o `panic`) | as três |
| "Your depot contains 1 item." sem o "s" só com exatamente um | `LoadDepotBox` |

### Não reproduzido (fatia 5)
| Diferença | Por quê |
|---|---|
| Um texto sem a segunda linha faz o original ler além do fim da string (a cidade é o que vier depois na memória); aqui é vazia | memória fora do texto |

### Emulador (fatia 5)
- **O mundo:** o mapa das caixas, com as cartas, os pacotes e a etiqueta (os tipos especiais 22 a 26), quatro criaturas (três jogadores) com o `TPlayer` e a `TPlayerData` no emulador, depots gravados ou não, e cartas já na fila (algumas com depot inválido, uma sem dados).
- **O real e os stubs:** o mapa, os objetos, as strings dinâmicas, `CountObjects`, `SaveObjects`, o buffer, a fila e `SendMails` são os de verdade; `GetCreature(id)`, `LoadDepot`, `SaveDepot`, `GetDepotNumber`, `GetDepotSize`, `CheckRight`, `IdentifyPlayer`, `GetCharacterID`, `LoadCharacterOrder`, `Move`, `Change`, `Delete`, `SendMessage` e `print` são stubs (os que lançam, com a sequência sorteada de RESULTs). Em `SaveDepotBox`, `GetFirstContainerObject` também é stub, com os objetos de verdade em sequência (o `Delete` do stub não apaga).
- **O sorteio:** abrir e fechar depots de containers, de coisas e de objetos que não existem; cartas e pacotes (a etiqueta às vezes depois de outros objetos, às vezes sem) com o nome e a cidade às vezes estragados (sem a segunda linha, espaços, nomes de 29 e 30 letras, linhas de 255 a 258); jogadores com o depot aberto ou não; `SendMails` com a `TPlayerData` vazia, travada por outro ou NULL. - **O que o teste compara:** o RESULT que sobe, as chamadas, o `Log`, os erros, o depot aberto e o espaço de cada jogador, os depots gravados e o `Dirty`, e a fila de cartas (o personagem, o depot e os bytes).

## 1e. Fatia 6a: usar

Em [`use.go`](../../internal/game/domain/moveuse/use.go); o mundo é o `moveuse.UseEnv`. Cada função devolve o RESULT que o original lança: `ERROR` depois do erro registrado (objeto que não existe, do tipo errado, jogador que não está no jogo).

| Original | Go | O que faz |
|---|---|---|
| `UseContainer(cr, obj, janela)` | `UseContainer` | o container aberto numa janela fecha (`SendCloseContainer`); senão abre na janela pedida (`SendContainer`). Janela acima de 15 é o erro; o container de uma criatura é `NOTUSABLE` |
| `UseChest(cr, obj)` | `UseChest` | o baú de missão (número de 1 a 499, exatamente um objeto, que se pode pegar): missão já feita, "The %s is empty."; sem `UNLIMITED_CAPACITY`, pesado demais (ou `ZERO_CAPACITY`) é a mensagem com o peso; senão `Copy` do tesouro e `Move` para o corpo em duas passadas pelas 10 posições (os containers e as posições vazias; um `TOOHEAVY` é o erro e segue), a mensagem e a missão marcada; sem lugar, a cópia é apagada |
| `UseLiquidContainer(cr, obj, dest)` | `UseLiquidContainer` | enche numa fonte, despeja num recipiente vazio, bebe (dest é o jogador, ou o jogador está no campo de dest) ou derrama: a poça de sangue (`BLOOD_POOL`) com o líquido, num campo com `BANK` e sem `UNLAY` (senão `NOROOM`); vazio é `NOTUSABLE`. Beber: a cerveja e o vinho (2 e 3) embebedam até 5, o 6 envenena (200 de dano), 10 e 11 são poções (`DrinkPotion`), e o jogador fala ("Aah...", "Urgh!", "Gulp."…) |
| `UseFood(cr, obj)` | `UseFood` | o skill FED sobe 12 por ponto de nutrição; cheio é `FEDUP`; a comida é apagada (um) |
| `UseTextObject(cr, obj)` | `UseTextObject` | `SendEditText` |
| `UseAnnouncer(cr, obj)` | `UseAnnouncer` | pelo tipo de informação: a data e a hora, a hora, as bênçãos (missões 101 a 105) ou o texto; outro tipo é o erro |

### Quirks preservados (fatia 6a)
| Quirk | Onde |
|---|---|
| O erro "Schatz … ist nicht nehmbar" não recebe as coordenadas: o primeiro número é o último flag conferido (33 `UNMOVE` ou 40 `TAKE`) e os outros dois são endereços da pilha | `UseChest` |
| O tesouro com o flag `MOVEMENTEVENT` procura primeiro os containers do corpo; os outros, primeiro as posições vazias | `UseChest` |
| Um `TOOHEAVY` no `Move` registra "doch zu schwer" e tenta a próxima posição | `UseChest` |
| "You have found %s.\n" e "…no room to take %s.\n" vão com o `\n` | `UseChest` |
| O líquido 0 no gole não faz nada (nem fala) | `UseLiquidContainer` |
| O retorno de `TCreature::Damage` no veneno é ignorado (só a exceção sobe) | `UseLiquidContainer` |

### Não reproduzido (fatia 6a)
| Diferença | Por quê |
|---|---|
| Os dois últimos números de "nicht nehmbar" (endereços da pilha) saem 0 | memória da pilha |

### Emulador (fatia 6a)
- **O mundo:** o das cartas, com um objects.srv próprio (o baú, a caneca, a fonte, o peixe, os cinco objetos de informação, a estátua, a mochila com `MOVEMENTEVENT`, a poça de sangue, a mesa, a armadura pesada), grama e mesas nos campos, os objetos de criatura dos jogadores e os skills de carga, de comida e de bebedeira no emulador.
- **O real e os stubs:** o mapa, os objetos, `GetName`, `GetCompleteWeight`, `CountObjectsInContainer`, `CoordinateFlag` e `getCreatureID` são os de verdade; `GetPlayer`, as janelas, as missões, `TSkill::Get`, `TimerValue`, `SetTimer`, `Copy`, `GetInventoryWeight`, o corpo, `Move`, `Delete`, `Change`, `Damage`, `DrinkPotion`, `Talk`, `CreatePool`, `CheckRight`, a data, a hora, `SendMessage`, `SendEditText` e `print` são stubs (os que lançam, com a sequência sorteada de RESULTs).
- **O sorteio:** cada função com o objeto certo ou um qualquer (às vezes que não existe); baús com números válidos e inválidos e com 0, 1 ou 2 objetos; os líquidos de 0 a 13 e os destinos (a fonte, outra caneca, o jogador, o campo dele, o chão); o corpo com containers, coisas e posições vazias; às vezes nenhum `Move` dá certo; o peso, a carga e os direitos de capacidade.
- **O que o teste compara:** o RESULT, as chamadas, o `Log`, os erros (com os dois endereços de "nicht nehmbar" mascarados).

## 1f. Fatia 6b: as portas, as armas, as trocas e a escolha

Em [`use2.go`](../../internal/game/domain/moveuse/use2.go), com o mesmo `moveuse.UseEnv`.

| Original | Go | O que faz |
|---|---|---|
| `UseKeyDoor(cr, chave, porta)` | `UseKeyDoor` | a porta que não é de chave é `NOTUSABLE`; a fechadura e a chave com número e iguais (senão `NOKEYMATCH`); a porta vira `KEYDOORTARGET` (sem ele, o erro); a que fecha (`UNPASS`) limpa o campo antes |
| `UseNameDoor(cr, porta)` | `UseNameDoor` | a porta de casa com texto; a coordenada de uma casa (senão o erro); o dono, o direito 60 ou quem a porta deixa (`MayOpenDoor`), senão `NOTACCESSIBLE`; depois, como a de chave (`NAMEDOORTARGET`) |
| `UseLevelDoor(cr, porta)`, `UseQuestDoor(cr, porta)` | `UseLevelDoor`, `UseQuestDoor` | a porta num campo do mapa; aberta é `NOTUSABLE`; sem o nível (ou o valor da missão) o jogador recebe a descrição da porta ("%s."); senão ela vira o alvo (que tem de existir e deixar passar) e o jogador vai para o campo dela (`Move`) |
| `UseWeapon(cr, arma, alvo)` | `UseWeapon` | a arma de tipo 1 a 3 e o alvo destrutível num campo do mapa (senão `NOTACCESSIBLE`); o efeito 3 e, com `random(1,3) == 1`, o alvo vira `DESTROYTARGET` (o container esvazia antes, até a capacidade do novo tipo) |
| `UseChangeObject(cr, obj)` | `UseChangeObject` | obj vira `CHANGETARGET`; se o novo tipo passa a bloquear, o campo é limpo (menos obj); se passa a não deixar pôr (`UNLAY`), o que está em cima vai para o primeiro vizinho (leste, sul, oeste, norte) com chão e sem `UNLAY` |
| `UseObject(cr, obj)`, `UseObjects(cr, obj1, obj2)` | `UseObject`, `UseObjects` | `HandleEvent` de `USE` ou de `MULTIUSE` com a criatura (sem ela, `NONE`); sem regra que valha, `NOTUSABLE` |

### Quirks preservados (fatia 6b)
| Quirk | Onde |
|---|---|
| Os erros de `UseObject` começam com "UseObjects:" | `UseObject` |
| A porta de nível e a de missão sem descrição mandam "(null)." | `UseLevelDoor`, `UseQuestDoor` |
| O tipo de `DESTROYTARGET` que não é container esvazia o container todo (capacidade 0) | `UseWeapon` |

### Emulador (fatia 6b)
- **O mundo:** o de usar, com as chaves, as portas (abertas, fechadas, quebradas, sem texto, presas), as armas (uma de tipo inválido), os alvos (um container com e sem alvo container, uma cerca), as alavancas, alçapões e escotilhas e um sino; coisas em cima das portas e dos objetos.
- **O real e os stubs:** `ClearField`, `MoveAllObjects`, `JumpPossible`, `GetInfo` e `GetMapContainer` são os de verdade; `GetHouseID`, `IsOwner`, `MayOpenDoor`, `Empty`, `random`, `GraphicalEffect`, `HandleEvent`, `GetCreature(id)`, o skill de nível e os de antes são stubs.
- **O que o teste compara:** o RESULT, as chamadas, o `Log` e os erros.

## 1g. Fatia 7: os eventos de movimento

Em [`events.go`](../../internal/game/domain/moveuse/events.go); o mundo é o `moveuse.MoveEnv`. Cada um devolve o RESULT que o original lança: `ERROR` depois do erro, `DESTROYED` se o objeto sumiu numa regra.

| Original | Go | O que faz |
|---|---|---|
| `MovementEvent(obj, start, dest)` | `MovementEvent` | start e dest são containers ou baús (senão o erro); obj com `MOVEMENTEVENT` dispara as regras de `MOVEMENT` |
| `SeparationEvent(obj, start)` | `SeparationEvent` | só num campo do mapa: obj com `SEPARATIONEVENT` dispara as regras com cada objeto do campo; depois, cada objeto com `SEPARATIONEVENT` dispara as regras com obj. A criatura que sai de uma porta de nível ou de missão aberta a fecha (o alvo tem de existir e bloquear; o campo é limpo, menos ela) e acaba aí |
| `CollisionEvent(obj, dest)` | `CollisionEvent` | só num campo do mapa: um teletransporte posto leva o que já estava no campo (`MoveAllObjects`) com o efeito; senão, as regras de `COLLISION` de obj e as dos objetos com obj, e os teletransportes do campo levam obj (`MoveOneObject`) |

O teletransporte absoluto vai para `ABSTELEPORTDESTINATION` do objeto (o efeito `ABSTELEPORTEFFECT`); o relativo, para a posição dele mais `RELTELEPORTDISPLACEMENT` do tipo (`RELTELEPORTEFFECT`). Os laços pelo campo leem o próximo antes do evento, pulam obj e param no primeiro objeto que deixou de existir.

### Quirks preservados (fatia 7)
| Quirk | Onde |
|---|---|
| Depois que um teletransporte do campo leva obj, o laço segue pelos outros objetos do campo antigo (outro teletransporte o leva de novo) | `CollisionEvent` |
| A porta que fecha acaba o evento: os objetos depois dela não disparam as regras | `SeparationEvent` |

### Emulador (fatia 7)
- **O mundo:** o de usar, com placas de pressão (`COLLISIONEVENT` e `SEPARATIONEVENT`), uma bola com `MOVEMENTEVENT`, uma armadilha, uma pedra, os teletransportes absoluto e relativo, e portas de nível e de missão abertas (uma com o alvo que não bloqueia, outra sem alvo).
- **O real e os stubs:** o mapa, `ClearField`, `MoveAllObjects` e `MoveOneObject` são os de verdade; `HandleEvent`, `Move`, `Delete`, `Change` e `GraphicalEffect` são stubs.
- **Não coberto:** `DESTROYED` (os stubs de `HandleEvent`, `Move` e `Delete` não apagam o objeto).
- **O que o teste compara:** o RESULT, as chamadas, o `Log` e os erros.

## 2. Dependências
- **Chama:** o léxico (`TReadScriptFile`, script.c), os nomes de flags e atributos (objects.c, map.c), os nomes de skills (crskill.c), as strings dinâmicas (strings.c), `PackAbsoluteCoordinate` e `PackRelativeCoordinate` (utils.c).
- **É chamado por:** a inicialização do jogo (`InitMoveUse`, `ExitMoveUse`).

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MU-7 | **Os eventos de movimento:** 12 mundos com 300 operações (3.600), em 2 pedaços. Cobertura de `events.go`: 100% menos os `DESTROYED` (os stubs não apagam) | L2 | pass |
| Mutação (fatia 7) | 22 mutantes de `events.go` (pular obj, pular obj como próximo, o baú, o destino, o flag de movimento, o usuário do evento, o campo do mapa, o flag de separação, a ordem dos objetos do evento, a criatura da porta, o alvo que bloqueia, o `except` da porta, o fim depois da porta, o evento dos outros, os dois efeitos, o deslocamento, o teletransporte relativo, o campo da colisão, mover os imóveis, a ordem da colisão, quem o teletransporte leva, o flag de colisão), no modo completo. **20 de 22 detectados** (o gerador ganhou o baú sem `CONTAINER`). Não detectados: pular obj como próximo (equivalente: o passo seguinte o pula) e o `except` de `ClearField` na porta (só muda com a criatura depois da porta no campo) | L2 | pass |
| MU-6b | **As portas, as armas, as trocas e a escolha:** 12 mundos com 300 operações (3.600), em 2 pedaços. Cobertura de `use2.go`: 100% | L2 | pass |
| Mutação (fatia 6b) | 24 mutantes de `use2.go` (limpar só a porta que fecha, o `except` da porta, a porta que não é de chave, o número zero, a casa, o direito 60, o `NOTACCESSIBLE`, o campo do mapa, a porta aberta, o "(null)", o alvo que bloqueia, o `noMerge` do `Move`, o nível, o valor da missão, o tipo da arma, o alvo fora do mapa, o terço, a capacidade, o que passa a bloquear, o `except` da troca, a ordem dos vizinhos, o `UNLAY` do vizinho, a criatura 0, o `MULTIUSE`), no modo completo. **20 de 24 detectados** (o gerador ganhou um objeto que bloqueia e vira outro que bloqueia). Não detectados: os dois `except` de `ClearField` e a criatura 0 (equivalentes: o `except` nunca está entre os objetos movidos, e a criatura 0 não existe), e o `noMerge` do `Move` (o stub de `Move` não registra o flag) | L2 | pass |
| MU-6a | **Usar:** 12 mundos com 300 operações (3.600), em 2 pedaços. Cobertura de `use.go`: 100% menos o gole (94%: o jogador que some entre o campo e o gole, e a poção que lança, rara) | L2 | pass |
| Mutação (fatia 6a) | 23 mutantes de `use.go` (a janela 16, o container de criatura, a janela que fecha, o número 0 do baú, o baú com mais de um, a missão feita, o `ZERO_CAPACITY`, os centésimos do peso, o flag que escolhe a passada, a 10ª posição, o recomeço da segunda passada, a missão marcada, encher só vazio, esvaziar ao despejar, o `break` do jogador no campo, o `UNLAY`, o vinho, o limite da bebedeira, o limite da comida, apagar uma comida, a ordem da data, nenhuma bênção, o texto do anúncio), no modo completo. **22 de 23 detectados** (o gerador ganhou um peso que não é múltiplo de 10, um container sem `MOVEMENTEVENT` e o limite exato da comida). Não detectado: o `break` do jogador no campo (equivalente: só há um objeto de cada jogador no campo) | L2 | pass |
| MU-5 | **Os depots e as cartas:** 12 mundos com 300 operações (3.600), em 2 pedaços. Cobertura de `mail.go`: `SendMails`, `mailAddress` e `deliverMail` 100%, `SendMail` 90% (faltam o texto NULL e o erro de `SaveObjects`), `LoadDepotBox` e `SaveDepotBox` 100%; os stubs de `LoadDepot`, `SaveDepot`, `Delete` e `Change` lançam RESULTs sorteados, e o teste compara o que sobe | L2 | pass |
| Mutação (fatia 5) | 25 mutantes de `mail.go` (o jogador, o número do depot, o "-1" da contagem, o premium, o plural, o depot cheio, fechar o depot, a contagem do `Delete`, o estouro da cidade, o começo da segunda linha, as 256 letras, as 29 letras, o depot -1, o `ignoreGM`, o depot aberto certo, o carimbo do pacote, gravar só o objeto, o erro do `Delete`, entregar na hora, o espaço livre, o `CONTAINERFULL`, o depot inválido, a ordem do baú vazio, tirar da fila, o índice depois de tirar), no modo completo. **24 de 25 detectados**. Não detectado: `depot < 0` no lugar de `depot == -1` (equivalente: `GetDepotNumber` só devolve -1 como negativo) | L2 | pass |
| MU-4 | **Executar:** 16 mundos com 500 operações (8.000; um sexto são eventos), em 2 pedaços. Cobertura de `execute.go`: `ExecuteAction` 98% (faltam o campo mágico com dono, `ChangeAttribute` até 1 e o texto NULL), `HandleEvent` e `writeText` 100% | L2 | pass |
| Mutação (fatia 4) | 25 mutantes de `execute.go` (o `temp` do `CreateOnMap`, o container do `Create`, o efeito do monstro, o campo do efeito, o raio do texto, o erro do `CHANGEONMAP`, o tipo do `CHANGEREL`, o ≤ 0 do `ChangeAttribute`, o jogador da missão, o atacante, a ordem do dano, a partida, o `%N`, o limite de 200, o logout, o `except` do `MoveAll`, o `Next` do `MoveTopOnMap`, o `UNMOVE` do `Retrieve`, o flag do `DeleteTopOnMap`, a contagem do `Delete`, o `DeleteAtCreature`, o "(null)", a profundidade, o `temp` da regra, o verdadeiro do evento), no modo completo. **24 de 25 detectados** (o gerador ganhou textos com `%` sem `N` e de 200 e 201 letras). Não detectado: o limite de 200 com exatamente 200 (raro no sorteio) | L2 | pass |
| MU-3 | **As ações simples:** 16 mundos com 500 operações (8.000), em 2 pedaços. Cobertura de `simple.go`: 100% menos `CreateObject` (92%) e `ChangeObject` (76%) | L2 | pass |
| Mutação (fatia 3) | 23 mutantes de `simple.go` (o `NOTTAKABLE`, tentar no campo, a mensagem, a pilha de mais de um, a quantidade separada, a troca depois do `DESTROYED`, o `CONTAINERFULL`, o `TOOHEAVY`, o RESULT do `NOROOM`, o campo mágico, a criatura num container, o erro do `DESTROYED`, o apagar do cheio, a ordem da recursão, os imóveis, as coordenadas do destino, as poças imóveis, a criatura apagada, a ordem das direções, o `UNPASS`, os imóveis no `ClearField`, o raio de 7, a superfície), no modo completo. **22 de 23 detectados**. Não detectado: a poça ou campo mágico `UNMOVE` em `DeleteAllObjects` (raro no mundo) | L2 | pass |
| MU-2 | **As condições:** 16 mundos com 600 condições (9.600), em 2 pedaços. Cobertura de `condition.go`: 100% | L2 | pass |
| Mutação (fatia 2) | 22 mutantes de `condition.go` (obj1 e obj2, o `G`, o `N`, o `<`, o andar da posição, o jogador, o atributo do tipo, o texto, o logout, o nível, a missão, o skill 24, a ordem do `Probe`, o campo do `CountObjects`, o `temp` do `IsObjectThere`, o jogador no campo, o valor do inventário, a casa, o dono, a roupa, o `Random`, o `~`), no modo completo. **17 de 21 detectados** (1 não compilou). Não detectados (limites do mundo de teste): o `LogoutPossible` 2 (não há campos sem logout), o nível trocado pelo nível mágico (iguais nas criaturas do mundo), o valor do inventário e a roupa vestida (raros) | L2 | pass |
| MU-1 | **A carga:** 30 mundos com 40 arquivos `moveuse.dat` sorteados (1.200), em 2 pedaços. Cobertura de `moveusefile/load.go`: 98% (falta o erro de mais de 5 parâmetros, que não acontece) | L2 | pass |
| Mutação (fatia 1) | 22 mutantes de `moveusefile/load.go` e `database.go` (sem parâmetros, a vírgula, os nomes dos objetos, o vetor relativo, o direito 55, a comparação com sinal, o `N`, o próximo token, a ordem de `HasQuestValue`, o tipo de `CountObjectsOnMap`, o vetor de `ChangeRel`, a ordem de `WriteText`, o tipo da condição, os bancos zerados, o nome do bloco, a primeira condição, o `~`, a lista de condições, o texto solto, a última ação, as cartas, o reaproveitamento do vetor), no modo completo. **21 detectados.** Não detectado: zerar as cartas no `InitMoveUse` (equivalente até a fatia 5, que cria as cartas) | L2 | pass |
