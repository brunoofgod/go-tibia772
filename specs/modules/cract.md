# Módulo original: `cract.c` (as ações das criaturas)

- **Status da spec:** **completo** (2026-11-30). O módulo é o que a criatura faz: a fila de ações (`ToDo*`), executada aos poucos pela `ToDoQueue`; o caminho até um campo (`TShortway`); e as ações em si (andar, girar, mover, trocar, usar, atacar, falar) e os avisos a quem as vê (`Notify*`). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. A fila** | `ToDoClear`, `ToDoStop`, `ToDoAdd`, `ToDoStart`, `ToDoYield`, `ToDoWait`, `ToDoTalk`, `ToDoChangeState`, `ToDoRotate`, `ToDoAttack`, `CalculateDelay`, `vector<TToDoEntry>::operator()` | **feita** (2026-11-29) |
| **2. O caminho** | `TShortway` (construtores, `FillMap`, `ClearMap`, `Calculate`, `Expand`, destrutores), `matrix<TShortwayPoint>`, `ToDoGo` | **feita** (2026-11-29) |
| **3. As ações na fila** | `ToDoMove` (×2), `ToDoTrade`, `ToDoUse` (×2), `ToDoTurn` | **feita** (2026-11-30) |
| **4. A execução** | `Execute`, `Go`, `Rotate` (×2), `Use`, `Turn`, `Attack` | **feita** (2026-11-30) |
| **5. Mover e trocar** | `Move`, `Trade` (que lê o `TPlayer`) | **feita** (2026-11-30) |
| **6. Os avisos** | `SetOnMap`, `DelOnMap`, `NotifyGo`, `NotifyTurn`, `NotifyDelete`, `NotifyCreate`, `NotifyChangeInventory`, `CreatureMoveStimulus`, `priority_queue<unsigned long, unsigned long>::insert` | **feita** (2026-11-30) |

- **Destino Go:** [`internal/game/domain/creature`](../../internal/game/domain/creature) (os métodos são do `Registry`, que tem a `ToDoQueue`; a fila fica na própria criatura, em `Creature.ToDoList`).
- **Prova:** [`test/differential/todo_test.go`](../../test/differential/todo_test.go) (fatias 1 a 6).

## 1. Fatia 1: a fila

A fila é `Creature.ToDoList` (o `vector<TToDoEntry>` em `+0x2d4`), com `NrToDo` ações, a atual em `ActToDo`, `LockToDo` enquanto é executada e `Stop` para parar depois da ação atual. Cada ação (`ToDoEntry`, 24 bytes) é o tipo e uma união de cinco palavras. Os métodos (em [`todo.go`](../../internal/game/domain/creature/todo.go)) recebem um `ToDoEnv`: a hora, o `SendSnapback` (sending.c), as strings dinâmicas (strings.c) e o `ChangeNPCState` (crnonpl.c); `ToDoAttack` pede também o `AttackEnv`.

| Tipo | Valor | A união |
|---|---|---|
| `TDWait` | 0 | a hora |
| `TDGo` | 1 | x, y, z |
| `TDRotate` | 2 | a direção |
| `TDMove` | 3 | o objeto, x, y, z do destino, a quantidade |
| `TDTrade` | 4 | o objeto, o parceiro |
| `TDUse` | 5 | o objeto, o segundo objeto (ou NONE; não NONE dá o atraso do multiuso), um byte do cliente |
| `TDTurn` | 6 | o objeto |
| `TDAttack` | 7 | nada |
| `TDTalk` | 8 | o texto (string dinâmica), o modo, o destinatário (string dinâmica ou 0), o teste de spam (um byte) |
| `TDChangeState` | 9 | o estado |

| Original | Go | O que faz |
|---|---|---|
| `ToDoClear()` | `Registry.ToDoClear` | esvazia a fila: os textos das falas voltam à tabela; os NPCs mudam já para o estado das mudanças ainda não feitas (sem estímulo); diz se ficou um passo por dar |
| `ToDoStop()` | `Registry.ToDoStop` | durante a execução, para depois da ação atual; fora dela, o jogador recebe o `SendSnapback` |
| `ToDoAdd(e)` | `Registry.ToDoAdd` | põe no fim; uma fila em execução é esvaziada antes (o jogador recebe o aviso se tinha um passo) |
| `ToDoStart()` | `Registry.ToDoStart` | começa a fila (se tem algo): entra na `ToDoQueue` depois do atraso da primeira ação, pelo menos 1 ms, e guarda a hora em `NextWakeup` |
| `ToDoYield()` | `Registry.ToDoYield` | fora da execução, uma espera de agora e começa |
| `ToDoWait(ms)` | `Registry.ToDoWait` | uma espera até agora + ms |
| `ToDoTalk(modo, para, texto, spam)` | `Registry.ToDoTalk` | uma fala, com o texto e o destinatário na tabela de strings |
| `ToDoChangeState(s)` | `Registry.ToDoChangeState` | a mudança de estado (dos NPCs) |
| `ToDoRotate(d)` | `Registry.ToDoRotate` | o giro; acima de 3, lança -1 |
| `ToDoAttack()` | `Registry.ToDoAttack` | `CanToDoAttack` (que pode andar até o alvo e lançar); de longe, uma espera de 100 ms antes; o ataque |
| `CalculateDelay()` | `Registry.CalculateDelay` | o atraso da ação atual: andar espera o passo; esperar, a hora dela e o passo; usar dois objetos, o multiuso; atacar, o ataque e a magia (o maior); o resto, 0 |
| `vector<TToDoEntry>::operator()(i)` | `Creature.toDo` | a posição i, crescendo o vector |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| `ToDoClear` só diz que ficou um passo por dar para os passos depois da ação atual, e só esses NPCs mudam de estado | `ToDoClear` |
| A fila em execução é esvaziada por qualquer ação nova (o jogador recebe o aviso só se tinha um passo) | `ToDoAdd` e quem o usa |
| `ToDoYield` não faz nada durante a execução; `ToDoWait` sim (esvazia e põe) | `ToDoYield`, `ToDoWait` |
| `ToDoRotate` só confere o máximo: direções negativas entram | `ToDoRotate` |
| O atraso do ataque é o maior dos dois tempos, mesmo que um já tenha passado (fica negativo e perde) | `CalculateDelay` |

### Não reproduzido
| Diferença | Por quê |
|---|---|
| `ToDoTalk` sem texto: o original morre (`strlen(NULL)` em `AddDynamicString`) depois do erro; aqui, os dois erros e um texto vazio | não dá para comparar um crash |
| Os campos da união que `ToDoYield`, `ToDoWait`, `ToDoChangeState`, `ToDoRotate` e `ToDoAttack` não usam ficam com o lixo da pilha do original; aqui, zero | ninguém os lê |
| As posições novas do vector (sem valor inicial) ficam com o que estava na memória; aqui, zero | ninguém as lê antes de escrever |

### Emulador (fatia 1)
- O mundo do ataque (`atWorld`, com o `ToDoGo` e o resto como stubs), mais `SendSnapback` e `ChangeNPCState` como stubs; a tabela de strings dinâmicas e a `ToDoQueue` são as de verdade. Sorteia a fila (até o último índice tocado do vector, às vezes cheia, para ele crescer), as ações (com as falas na tabela), a atual, `LockToDo`, `Stop`, os tempos (passo, multiuso, magia, ataque) e o estado do ataque. Compara o resultado, o `RESULT` lançado, as chamadas, os erros, a criatura, o que cada tipo usa das ações, a `ToDoQueue` e, de vez em quando, a tabela de strings (limpa nos dois lados, o número do próximo texto).

## 1a. Fatia 2: o caminho

O caminho é uma busca A* ao contrário: do destino até a criatura, num quadrado de 7 campos para cada lado (jogadores) ou 10 (as outras criaturas), em [`shortway.go`](../../internal/game/domain/creature/shortway.go). O `GoEnv` estende o `ToDoEnv` com o virtual `MovePossible`.

| Original | Go | O que faz |
|---|---|---|
| `TShortway(cr, vx, vy)` | `Registry.NewShortway` | a matriz do quadrado com uma borda (`matrix<TShortwayPoint>`, com caminho e heurística -1); sem criatura, ou com o quadrado fora de 1 a 100, o erro e nenhuma matriz; depois `FillMap` |
| `FillMap()` | (no construtor) | o custo de cada campo: o `WAYPOINTS` do primeiro objeto, se é chão (`BANK`) sem `UNPASS` e a criatura pode ir para lá (`MovePossible` sem executar nem pular); senão -1; um chão com 0 é erro (e -1, mas ainda pergunta o `MovePossible`); a borda é -1; o menor custo positivo (começa em 1000) |
| `ClearMap()` | (no `Calculate`) | os campos de dentro sem caminho (`MaxInt32`), sem heurística, sem antecessor; a lista vazia |
| `Expand(p)` | (no `Calculate`) | tira p da lista; se o caminho por ele não é mais curto que o da criatura, para; senão cada vizinho com caminho mais curto (o chão de p; na diagonal, três vezes) ganha p como antecessor e, se não é a criatura nem bloqueado, entra (ou muda de lugar) na lista, ordenada pela heurística: (\|x\|+\|y\|−1)·menor custo + chão + caminho |
| `Calculate(x, y, dest, max)` | `Shortway.Calculate` | fora do quadrado, falso; no próprio campo, verdadeiro; senão busca do destino; sem caminho, falso; com caminho, põe até max passos na fila (sem dest, para ao lado do destino) |
| `~TShortway()` | (o coletor) | apaga a matriz |
| `ToDoGo(x, y, z, dest, max)` | `Registry.ToDoGo` | outro andar lança `UPSTAIRS`/`DOWNSTAIRS`; o mesmo destino que o último passo de uma fila em execução lança `NOERROR`; o próprio campo (ou, sem dest, o lado) não faz nada; um passo reto vai direto para a fila; o resto pelo `TShortway`, que sem caminho esvazia a fila, avisa o jogador e lança `NOWAY` |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| O custo de um passo é o chão de onde se sai (a busca anda do destino para a criatura); o destino bloqueado ainda é expandido (com custo -1, e os vizinhos ficam com caminho negativo) | `Expand` |
| A diagonal custa três vezes o chão, e só a diagonal: `ToDoGo` põe direto só o passo reto, a diagonal vizinha vai pela busca | `Expand`, `ToDoGo` |
| Um chão com `WAYPOINTS` 0 dá erro e vira -1, mas o `MovePossible` ainda é perguntado | `FillMap` |
| A heurística usa \|x\|+\|y\| (não o máximo), com o menor custo do quadrado | `Expand` |
| O destino igual ao último passo da fila em execução lança `NOERROR` (quem chama vê uma exceção) | `ToDoGo` |
| Sem caminho, a fila é esvaziada e o jogador sempre recebe o `SendSnapback` (mesmo sem passo pendente) | `ToDoGo` |

### Não reproduzido (fatia 2)
| Diferença | Por quê |
|---|---|
| Com a fila em execução e vazia, o original lê a posição -1 do vector (que cresce para baixo) para comparar com o último passo; aqui, não lê | a posição nova não tem valor inicial (lixo) |
| Os erros de índice da `matrix` | os índices ficam sempre dentro do quadrado com a borda |
| O erro de nó fora da lista e o de nó NULL em `Expand` | o original não chega a eles pela busca |
| `x`/`y` dos campos da borda, que o original deixa com lixo; aqui, 0 | a borda é -1 e nunca entra na lista |

### Emulador (fatia 2)
- O mesmo mundo da fatia 1, com o `ToDoGo` de verdade dos dois lados (e por isso o `CanToDoAttack` do `ToDoAttack` também anda de verdade) e o `MovePossible` da base. O setor tem chãos com `WAYPOINTS` 100 (estrada) e 250 (pântano), estradas bloqueadas (`UNPASS`) e em chamas (`AVOID`: o `MovePossible` recusa), a grama sem `WAYPOINTS` (o erro), campos só com uma espada (sem chão) e campos vazios, além das colunas e das peças do mundo do ataque; o quadrado dos monstros passa da borda do setor. Sorteia a posição, o destino (longe, perto, na beira do quadrado, em outro andar, o do último passo), `dest` e o máximo; e chama o `TShortway` direto (os dois construtores e os dois destrutores), com quadrados inválidos e a criatura NULL.

## 1b. Fatia 3: as ações na fila

As ações com objetos (em [`todoactions.go`](../../internal/game/domain/creature/todoactions.go)) recebem um `ActionEnv`, que estende o `GoEnv` com `GetObject`, `ObjectInRange` e `GetObjectCoordinates` (info.c). Todas acham o objeto (senão `NOTACCESSIBLE`), andam até ele se está a mais de um campo (`ToDoGo` sem dest, sem limite; no corpo, x = 0xffff, não; outro andar lança `UPSTAIRS`/`DOWNSTAIRS`) e põem a ação na fila.

| Original | Go | O que faz |
|---|---|---|
| `ToDoMove(x, y, z, tipo, rnum, dx, dy, dz, n)` | `Registry.ToDoMove` | uma criatura (tipo 99) só vai para um campo com chão (`BANK`), senão `NOTACCESSIBLE`; sem a criatura no registro, o erro e -1; espera o próximo passo dela mais 1 s; os outros objetos, 100 ms |
| `ToDoMove(obj, dx, dy, dz, n)` | `Registry.ToDoMoveObject` | o mesmo com o objeto já achado: anda pelas coordenadas dele; a espera de uma criatura é sempre 1 s, e o destino não é conferido |
| `ToDoTrade(x, y, z, tipo, rnum, parceiro)` | `Registry.ToDoTrade` | o objeto se move (`UNMOVE`: `NOTMOVABLE`; sem `TAKE`: `NOTTAKABLE`) e não é criatura; o parceiro não é 0 (erro e -1), existe (`PLAYERNOTONLINE`) e é jogador (erro e -1); sem espera |
| `ToDoUse(n, x, y, z, tipo, rnum, b, x2, y2, z2, tipo2, rnum2)` | `Registry.ToDoUse` | com n > 1, o segundo objeto também (senão NONE); espera 100 ms; a ação guarda o byte b |
| `ToDoUse(n, obj, obj2)` | `Registry.ToDoUseObjects` | o mesmo com os objetos achados; a ação guarda n |
| `ToDoTurn(x, y, z, tipo, rnum)` | `Registry.ToDoTurn` | espera 100 ms e gira |

### Quirks preservados (fatia 3)
| Quirk | Onde |
|---|---|
| As duas formas de mover esperam diferente pela criatura: com o código do cliente, o próximo passo dela + 1 s; com o objeto, 1 s | `ToDoMove`, `ToDoMoveObject` |
| Só a forma com o código do cliente confere o andar e o chão do destino da criatura (e lê o `WAYPOINTS` dele sem usar) | `ToDoMove` |
| A troca não espera; as outras ações esperam 100 ms antes (o `ToDoWait` esvazia uma fila em execução) | todas |
| A terceira palavra do uso é o byte do cliente numa forma e a quantidade na outra | `ToDoUse`, `ToDoUseObjects` |

### Emulador (fatia 3)
- O mesmo mundo, com `GetObject`, `ObjectInRange` e `GetObjectCoordinates` de verdade (no corpo, `GetObject` usa o stub `GetBodyObject` do mundo do combate, e o Go o mesmo) e objetos de criatura com os IDs das criaturas do hash (no stub `GetCreature(Object)`). Sorteia o código do cliente (o campo de cima, um tipo na pilha, o corpo, uma janela de quem não é jogador, um código inválido, um campo com criatura), a criatura em outro andar, o destino (às vezes num andar sem setor), objetos que não existem, os parceiros e as quantidades.

## 1c. Fatia 4: a execução

A execução (em [`execute.go`](../../internal/game/domain/creature/execute.go)) recebe um `ExecEnv`, que junta o `ActionEnv` e o `AttackEnv` com `GetHeight` e `GetObjectCreatureID` (info.c), `AnnounceChangedObject`, `Use`, `Turn` e `Talk` (operate.c), `GetDynamicString`, `SendResult` e o virtual `IdleStimulus` (a fatia 5 juntou o que `Move` e `Trade` pedem). As exceções `RESULT` do original são o resultado das funções.

| Original | Go | O que faz |
|---|---|---|
| `Execute()` | `Registry.Execute` | enquanto a fila está em execução, a criatura vive e `NextWakeup` chegou: a fila acabada esvazia e chama o `IdleStimulus`; uma ação que ainda espera põe a criatura na `ToDoQueue` (parada: esvazia e avisa o jogador); senão faz a ação e passa à próxima (parada depois dela: o mesmo). Um erro esvazia a fila, põe uma espera (1 s com `EXHAUSTED`, senão nenhuma) e recomeça; o jogador recebe o `SendResult` e, se um passo foi jogado fora, o `SendSnapback` (menos com `ENTERPROTECTIONZONE`, `NOTINVITED` e `MOVENOTPOSSIBLE`) |
| `Go(x, y, z)` | `Registry.Go` | só um campo vizinho no mesmo andar (senão `NOTACCESSIBLE`); bêbada (skill 20 com temporizador e valor 0), com chance 1/(7 − temporizador), tropeça para um lado sorteado, esvazia a fila (o aviso ao jogador com passo) e diz "Hicks!" (monstros no modo 0x10, os outros 1); sem poder andar, um jogador tenta subir (do campo atual com altura > 23, sem chão nem `UNPASS` em cima) e descer (para um campo com altura > 23 embaixo, sem chão nem `UNPASS` no destino), só sem diagonal; sem mudar de andar, `MOVENOTPOSSIBLE`; anda com o `Move` de operate.c |
| `Rotate(d)` | `Registry.Rotate` | a direção e o anúncio (2) |
| `Rotate(alvo)` | `Registry.RotateTo` | para o eixo mais longe (no empate, o x); sem alvo, o erro |
| `Use(obj, obj2, b)` | `Registry.Use` | os objetos existem (senão `DESTROYED`); longe do segundo (a mais de 1) e sem `DISTUSE`: esvazia a fila (o aviso com passo), pega o primeiro se não é a criatura, anda até o segundo, põe o uso de novo e começa; com `DISTUSE`, o segundo a até 7 campos (senão `OUTOFRANGE`); com dois objetos, o próximo multiuso em 1 s; o `Use` de operate.c |
| `Turn(obj)` | `Registry.Turn` | o objeto existe (senão `DESTROYED`) e o `Turn` de operate.c |
| `Attack()` | `Registry.CreatureAttack` | o `TCombat::Attack` |

### Quirks preservados (fatia 4)
| Quirk | Onde |
|---|---|
| A bebedeira só vale com o valor do skill 0 (só o temporizador conta); com o temporizador 7, o original divide por zero | `Go` |
| O tropeço muda só o destino: o andar e o resto do passo seguem como antes | `Go` |
| Ao subir, a altura é a do campo atual e o teste do chão é sobre ele; ao descer, a altura é a do campo de baixo do destino. As duas tentativas rodam em sequência (depois de subir, ainda tenta descer) | `Go` |
| O giro da fila não chama o `Rotate`: faz o mesmo direto (e o do `Turn` também) | `Execute` |
| A fala com texto 0 dá um erro, e com um número que não está na tabela outro; as duas seguem com o texto NULL | `Execute` |
| A espera depois do erro é de agora (o `ToDoYield` sem conferir a execução), ou de 1 s com `EXHAUSTED`; o teste de execução antes dela é morto (a `ToDoClear` acabou de destravar) | `Execute` |

### Não reproduzido (fatia 4)
| Diferença | Por quê |
|---|---|
| Os campos da espera depois do erro que o original deixa com o lixo da pilha; aqui, zero | ninguém os lê |
| A divisão por zero da bebedeira com o temporizador 7: o Go entra em pânico, o original morre com SIGFPE | não dá para comparar um crash |

### Emulador (fatia 4)
- O mesmo mundo, com o `Execute`, o `Go`, os `Rotate`, o `Use`, o `Turn` e o `TCombat::Attack` de verdade, `GetHeight` e `GetObjectCreatureID` de verdade, e `AnnounceChangedObject`, `Use`, `Turn` e `Talk` de operate.c, `SendResult` e `IdleStimulus` como stubs (que lançam um `RESULT` sorteado); na fatia 4, o `Move` e o `Trade` da criatura também eram stubs. O mapa tem caixas com `HEIGHT` (elevação 24) e runas com `DISTUSE`. Sorteia a fila para o `Execute` (passos perto e longe, giros, objetos perto, longe, de criatura, NONE e que não existem, falas com texto 0 e fora da tabela, mudanças de estado), `LockToDo`, a morte, o `NextWakeup`, a bebedeira e os erros das operações; e chama o `Go`, os `Rotate` (com o alvo NULL), o `Use` e o `Turn` direto.

## 1d. Fatia 5: mover e trocar

Em [`move.go`](../../internal/game/domain/creature/move.go). O `ExecEnv` ganhou `GetBodyContainer`, `GetBodyObject`, `ObjectAccessible` e `CountObjects` (info.c), `CheckInventoryDestination`, `CheckContainerDestination` e `Merge` (operate.c), `GetPlayer` (crplayer.c), a troca do `TPlayer` (`TradeObject`, `TradePartner`; escrever zera `TradeAccepted`) e `SendTradeOffer` (sending.c).

| Original | Go | O que faz |
|---|---|---|
| `Move(obj, x, y, z, n)` | `Registry.Move` | o objeto existe (senão `NOTACCESSIBLE`); o próprio corpo é um passo (`Go`); uma criatura atrasa o ataque em 2 s; cumulativo, n até a quantidade. **No mapa:** sem o campo, -1; um objeto `HANG` para um campo com gancho (`HOOKSOUTH`/`HOOKEAST`) a mais de 1 campo esvazia a fila (o aviso com passo), pega o objeto se não é a criatura, anda e põe a ação de pendurar uma unidade; senão o `Move` de operate.c. **No inventário** (x = 0xffff): a posição y (0: a primeira do corpo cujo `CheckInventoryDestination` aceita, as mãos e a munição só se nada depois aceita; senão a última com um container cujo `CheckContainerDestination` aceita; senão `NOROOM`); códigos fora de 1–10 e 64–79 dão o erro e -1; no corpo o destino é o objeto da posição, num container aberto o da posição z (254: o container de cima, 255: nenhum); um container no destino vira o container; uma pilha igual junta até 100 com o `Merge` (o `TOOHEAVY` passa, os outros erros ficam no `Move`); sem container, `OUTOFRANGE`; o `Move`, ignorando o destino; se ele falha com `NOROOM`, `HANDSNOTFREE`, `HANDBLOCKED` ou `ONEWEAPONONLY` numa posição do corpo ocupada, o que a ocupa vai para onde o objeto estava e o objeto entra |
| `Trade(obj, parceiro)` | `Registry.Trade` | só jogadores (senão o erro e -1); o objeto acessível (`NOTACCESSIBLE`); o parceiro não é a criatura (`CROSSREFERENCE`), é um jogador (`PLAYERNOTONLINE`); sem troca própria (`ALREADYTRADING`); até 100 objetos (`TOOMANYOBJECTS`); a até 2 campos (`OUTOFRANGE`) e à vista (`CANNOTTHROW`); o parceiro sem outra troca (`PARTNERTRADING`); um objeto não está dentro do outro (`NOTACCESSIBLE`). Guarda a troca; sem a oferta do parceiro, ele recebe o convite e a criatura a própria oferta; com ela, os dois veem as duas |

### Quirks preservados (fatia 5)
| Quirk | Onde |
|---|---|
| Pendurar num gancho de longe põe na fila uma unidade só, não n | `Move` |
| Na escolha da posição, os erros do `CheckInventoryDestination` e do `CheckContainerDestination` são engolidos; a busca nos containers fica com o último que aceita | `Move` |
| O `Merge` que falha (menos `TOOHEAVY`) não muda n: o `Move` leva tudo | `Move` |
| A quantidade de um cumulativo é cortada antes de saber o destino, e o `Move` do mapa leva n (não a quantidade toda) | `Move` |
| O objeto dentro da oferta do parceiro (ou o contrário) dá `NOTACCESSIBLE`, não um erro próprio | `Trade` |

### Emulador (fatia 5)
- O mesmo mundo, com o `Move` e o `Trade` da criatura de verdade, `ObjectAccessible` e `CountObjects` de verdade, e `CheckInventoryDestination`, `CheckContainerDestination`, `Merge` (que lançam um `RESULT` sorteado, em sequência), `GetBodyContainer`, `GetPlayer` e `SendTradeOffer` como stubs. O mapa tem paredes com gancho, quadros, moedas (com quantidade) e bolsas (algumas com moedas). Sorteia o corpo (os containers de cada posição e dos containers abertos, o que está em cada posição: nada, uma bolsa, uma moeda, outro objeto), os resultados das verificações e do `Move`, o destino (perto, longe, num gancho, de perto ou de longe; o inventário com posições válidas, 0, códigos inválidos e os modos do container), a troca de cada criatura na memória do `TPlayer` (com `TradeAccepted` 1, que a oferta nova zera) e quem é jogador; e chama o `Move` e o `Trade` direto, este quase sempre entre jogadores perto do objeto.

## 1e. Fatia 6: no mapa e os avisos

Em [`notify.go`](../../internal/game/domain/creature/notify.go), com um `NotifyEnv` que estende o `ExecEnv` com o campo de login (`SearchLoginField`, info.c), as casas (`IsHouse`, `GetHouseID`, map.c; `GetExitPosition`, houses.c), o `Create` (operate.c), o `Beat`, as janelas e a troca do `TPlayer` (`GetOpenContainer`, `SetOpenContainer`, `RejectTrade`, `CheckState`), o `Logout` da conexão, o `AnnounceChangedCreature` e o que vai ao cliente (`SendRow`, `SendFloors`, `SendFullScreen`, `SendCloseContainer`, `SendCloseTrade`, `SendPlayerSkills`, `SendPlayerData`). A cadeia dos campos é a do registro (`MoveChain`, `InsertChain`, `DeleteChain`).

| Original | Go | O que faz |
|---|---|---|
| `SetOnMap()` | `Registry.SetOnMap` | o campo de login a até 1 (jogadores evitam os sem logout); sem ele, numa casa, perto da saída; senão o início. Sem o container do campo, o erro e falso; cria o objeto da criatura (tipo 99); um erro é registrado, o objeto fica NONE, o jogador recebe o erro, e falso |
| `DelOnMap()` | `Registry.DelOnMap` | sem objeto, verdadeiro; senão o objeto fica NONE e é apagado; um erro é registrado e dá falso |
| `NotifyGo()` | `Registry.NotifyGo` | a posição vai para a do objeto (a cadeia muda de bloco); o jogador conectado recebe as linhas do passo (um andar acima ou abaixo antes, com a tela deslocada na diagonal) ou, mais longe, a tela toda; o jogador fecha os containers abertos que sumiram (o erro) ou ficaram fora de alcance, e perde a troca se o objeto sumiu (os erros), ficou fora de alcance, ou o parceiro saiu, ficou a mais de 2 campos ou fora da vista ("Trade cancelled."); o próximo passo espera o `WAYPOINTS` do chão (três vezes na diagonal) × 1000 / velocidade, arredondado para cima em Beats. Sem chão, o erro |
| `NotifyTurn(obj)` | `Registry.NotifyTurn` | vira para o objeto: leste/oeste pelo x, senão norte/sul; no mesmo campo, não muda |
| `NotifyDelete()` | `Registry.NotifyDelete` | o jogador conectado sai em 30 s (e fica saindo); o jogador perde a troca; sai da cadeia |
| `NotifyCreate()` | `Registry.NotifyCreate` | entra na cadeia |
| `NotifyChangeInventory()` | `Registry.NotifyChangeInventory` | sem objeto, nada; com o objeto sumido, os erros; refaz as armas; num jogador, soma os bônus (`SKILLMODIFICATION`, 16 bits com sinal) das roupas (`SKILLBOOST` com `CLOTHES`, senão o erro) na posição certa (`BODYPOSITION`), em skills válidos (até 24, senão o erro), e muda o `DAct` de cada skill que mudou: a velocidade é anunciada; a ilusão some com bônus (o temporizador dela para, se a roupa não era já vazia) e volta à original sem bônus (se não há ilusão), anunciada; com mudança, os skills e o estado; sempre os dados |
| `CreatureMoveStimulus(id, kind)` | `Registry.CreatureMoveStimulus` | quando o alvo do ataque anda (kind 2), a criatura que persegue (`ChaseMode` 1) no meio de um ataque (a ação atual) que ainda espera mais de 200 ms, com o alvo a mais de 1 campo: esvazia a fila (o aviso com passo), espera 200 ms e refaz o ataque (`ToDoAttack`); um erro esvazia, o jogador o recebe, e espera o próximo ataque; começa a fila |
| `priority_queue<unsigned long, unsigned long>::insert` | `Heap.Insert` | a mesma do `TAttackWave*` (crmain.c), para a `ToDoQueue` |

### Quirks preservados (fatia 6)
| Quirk | Onde |
|---|---|
| O objeto criado não é guardado aqui: quem o põe na criatura é o `Create` (pelo aviso); só o erro zera o objeto | `SetOnMap` |
| Um passo com andar desloca a tela na diagonal antes das linhas (uma linha a mais em cada eixo) | `NotifyGo` |
| A busca do chão pede o tipo do objeto antes de ver se ele é NONE (o erro do `AccessObject` quando o campo acaba) | `NotifyGo` |
| A troca com o objeto sumido registra os erros e ainda confere o resto (e cancela pelo acesso) | `NotifyGo` |
| A roupa da ilusão só zera e confere o ID e as duas primeiras cores | `NotifyChangeInventory` |
| O bônus da ilusão some a roupa mesmo que ela já esteja vazia (e anuncia) | `NotifyChangeInventory` |
| O refazer do ataque é o `ToDoAttack` inteiro depois de uma espera de 200 ms; o erro espera até `EarliestAttackTime` | `CreatureMoveStimulus` |

### Emulador (fatia 6)
- O mesmo mundo, com as oito funções de verdade, o `SearchLoginField`, o `GetHouseID`, o `IsHouse`, o `GetObjectCoordinates`, a cadeia (`MoveChainCreature`, `InsertChainCreature`, `DeleteChainCreature`), o `CheckCombatValues`, o `TSkillBase::SetTimer` e o `GetSpeed` de verdade; `Create`, `Delete`, `GetExitPosition`, as janelas e a troca do `TPlayer`, o `Logout`, os anúncios e os envios como stubs. O mapa ganhou roupas com `SKILLBOOST` (velocidade, ilusão, um bônus negativo, sem `CLOTHES`, um skill inválido). Antes de mexer na cadeia, o teste a refaz dos dois lados (as outras operações mudam a posição das criaturas sem ela). Sorteia a posição antes do passo (perto, longe, outro andar), o início, a saída da casa, o resultado do `Create` e do `Delete`, os containers abertos (que existem, que não), a troca em curso, o Beat, as roupas no corpo, o `DAct` de cada skill, a roupa e a ilusão, o objeto sumido, e o ataque em curso (o alvo, o modo, a espera, a ação atual).

### Não coberto (fatia 6)
| O quê | Por quê |
|---|---|
| A saída da casa no `SetOnMap` | o mundo do teste não tem casas, e o `IsHouse` é usado por dentro do `SearchLoginField` (um stub dele mudaria a busca de um lado só) |

## 2. Dependências
- **Chama:** `SearchLoginField`, `IsHouse`, `GetHouseID`, `GetExitPosition`, `Create`, `TPlayer::GetOpenContainer`/`SetOpenContainer`/`RejectTrade`/`CheckState`, `TConnection::Logout`, `AnnounceChangedCreature`, `MoveChainCreature`/`InsertChainCreature`/`DeleteChainCreature`, `TCombat::CheckCombatValues`, `TSkillBase::SetTimer`, `SendRow`, `SendFloors`, `SendFullScreen`, `SendCloseContainer`, `SendCloseTrade`, `SendPlayerSkills`, `SendPlayerData`, `GetObject`, `ObjectInRange`, `GetObjectCoordinates`, `GetHeight`, `GetObjectCreatureID` (info.c), `Move`, `Use`, `Turn`, `Talk`, `AnnounceChangedObject` (operate.c), `GetMapContainer` (map.c), `GetDynamicString` (strings.c), `SendResult`, `SendTradeOffer`, `SendMessage` (sending.c), `GetBodyContainer`, `GetBodyObject`, `ObjectAccessible`, `CountObjects`, `ObjectDistance`, `ThrowPossible` (info.c), `CheckInventoryDestination`, `CheckContainerDestination`, `Merge` (operate.c), `GetPlayer` (crplayer.c), `TCombat::DelayAttack`, `TCombat::Attack` (crcombat.c), `GetCreature` (crmain.c), `GetFirstObject` (map.c), `TCreature::MovePossible` (virtual), `SendSnapback` (sending.c), `AddDynamicString`/`DeleteDynamicString` (strings.c), `ChangeNPCState` (crnonpl.c), `TCombat::CanToDoAttack` e `GetDistance` (crcombat.c), a `ToDoQueue` (crmain.c).
- **É chamado por:** os comandos do cliente (receiving.c), a IA dos monstros e dos NPCs, o combate, a morte e o login.

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CRA-1 | **A fila:** 30 mundos com 200 operações (6.000), em 2 pedaços, cada uma sobre uma fila sorteada. Cobertura de `todo.go`: 100%, menos o texto nulo de `ToDoTalk` | L2 | pass |
| CRA-2 | **O caminho:** no mesmo teste (agora com `ToDoGo` e o `TShortway` direto em um terço das operações). Cobertura de `shortway.go`: 100%, menos os dois erros internos de `Expand` | L2 | pass |
| CRA-3 | **As ações na fila:** no mesmo teste (agora seis operações em 22 são as ações com objetos). Cobertura de `todoactions.go`: 100%, menos a troca de um objeto de criatura (o tipo 99 não tem `TAKE` e para antes) | L2 | pass |
| CRA-4 | **A execução:** no mesmo teste (agora 30 operações, cinco delas o `Execute` e três o `Go`, os giros, o `Use` e o `Turn` direto). Cobertura de `execute.go`: `Execute`, os giros, `Turn` e `Attack` 100%; `Go` 89,7% (subir e descer de fato: o mundo do teste só carrega o andar 7, e o aviso ao jogador bêbado com passo pendente); `Use` 85,7% (o aviso com passo, a falha do `ToDoUse` e o `OUTOFRANGE` do `DISTUSE`) | L2 | pass |
| CRA-5 | **Mover e trocar:** no mesmo teste (agora 33 operações; duas o `Move` direto, uma o `Trade`, e as filas do `Execute` também os chamam). Cobertura de `move.go`: `Move` e a escolha da posição 100%, o inventário 97,7%, o mapa 94,1% (a falha do pendurar na fila), `Trade` 89,5% (os objetos um dentro do outro e as ofertas grandes demais) | L2 | pass |
| CRA-6 | **No mapa e os avisos:** no mesmo teste (agora 41 operações; oito são as funções desta fatia). Cobertura de `notify.go`: 100% em `DelOnMap`, `NotifyGo` (a tela, os containers, a troca), `NotifyTurn`, `NotifyDelete`, `NotifyCreate`; `NotifyChangeInventory` 97,7%, a ilusão 88,9%, `CreatureMoveStimulus` 94,7%, `SetOnMap` 90% (a saída da casa) | L2 | pass |
| Mutação (fatia 6) | 24 mutantes de `notify.go` (o início, o container, o objeto no erro do `Create` e no `DelOnMap`; o `NotifyGo`: a diagonal, a conexão, o fator, o arredondamento, a tela toda, o andar, as linhas, o acesso aos containers, a distância da troca; o giro; a saída; a cadeia; as roupas: a posição, o sinal, a mudança, a ilusão nos dois sentidos; o estímulo: o modo, a espera, o erro). **18 de 21 válidos detectados** (3 mutantes não compilaram: variáveis sem uso). Equivalente: o `>` no sinal do bônus (nenhuma roupa tem exatamente 32768). Não detectados (combinações raras): a distância exatamente 3 da troca e a ilusão com a roupa já vazia e o temporizador ativo | L2 | pass |
| Mutação (fatia 5) | 23 mutantes de `move.go` (o próprio corpo, o atraso do ataque, o corte do cumulativo; o mapa: o container, os dois ganchos, a unidade pendurada, a quantidade; o inventário: os códigos válidos, o destino do corpo, o container de cima, o container no destino, o limite da pilha, o `TOOHEAVY`, o resto depois de juntar, o `OUTOFRANGE`, a troca de lugar; a escolha da posição: as mãos e a munição, o último container; a troca: o próprio parceiro, a distância, o parceiro ocupado, as ofertas mostradas). **18 detectados.** Equivalentes: o `>=` no limite de 100 (com a soma 100, o n cortado é o mesmo) e tirar a munição da exceção das mãos (é a última posição: dá na mesma). Não detectados (combinações raras): o corte do cumulativo com n exatamente a quantidade + 1, a posição 10 tratada como container (o `GetObject` do corpo dá o mesmo objeto) e o parceiro ocupado com outro | L2 | pass |
| Mutação (fatia 4) | 22 mutantes de `execute.go` (o laço: a hora, a morte; a fila acabada; o atraso, o `NextWakeup`, a parada e o aviso; o passo, a fala, o NPC; o erro: o `EXHAUSTED` e os erros sem aviso; o `Go`: o vizinho, a bebedeira, o lado, o modo, o `MovePossible` e o andar; o giro para o alvo; o `Use`: o `DISTUSE`, o dono, o multiuso). **18 detectados.** Equivalente: o byte do teste de spam da fala (o `ToDoTalk` só grava 0 ou 1). Não detectados (combinações raras nos mundos sorteados, pela política de custo): o `NOTINVITED` sem aviso (jogador com passo pendente e esse erro), o `DISTUSE` no caminho até o segundo objeto e o dono do primeiro objeto (usar o próprio objeto de criatura) | L2 | pass |
| Mutação (fatia 3) | 39 mutantes de `todoactions.go` (as esperas, o alcance, o tipo 99; o `goNear`: o corpo, os dois andares, o `ToDoGo` e seus argumentos; o `goNearObject`; o `ToDoMove`: o `RESULT` do caminho, o chão, o andar do destino, a criatura sem registro, o passo dela, a espera, os campos da ação; o `ToDoMoveObject`: o caminho, a espera, a quantidade; a troca: cada `RESULT`, o parceiro, o tipo dele, a ação; os usos: o segundo objeto, o rnum, a existência, a terceira palavra, o NONE; o giro: a espera e o tipo). **36 detectados**, um depois de sortear o primeiro objeto de criatura de um campo. Equivalentes: o `DOWNSTAIRS` do `goNear` (o `ToDoGo` lança o mesmo), o `ObjectInRange` do `goNearObject` (perto, o `ToDoGo` não faz nada) e `> ms` contra `>= ms+1` | L2 | pass |
| Mutação (fatia 2) | 62 mutantes de `shortway.go` (os quatro limites; o construtor: o quadrado, a posição, o caminho inicial; o `FillMap`: o `BANK`, o `UNPASS`, o 0, o `MovePossible`, o menor custo, as coordenadas, cada borda; o `ClearMap`; o `Expand`: a lista, o comprimento, a poda, a diagonal, a comparação, o antecessor, a criatura, o bloqueado, a saída da lista, a heurística em três formas, a ordem; o `Calculate`: o quadrado, o próprio campo, o destino, o resultado, o máximo, o `dest`, os campos do passo; o `ToDoGo`: os dois andares, o último passo, a execução, o lado, o passo reto, o quadrado do jogador, o `ToDoClear`, o aviso e o `NOWAY`). **49 detectados.** Equivalentes no Go: o 1000 inicial (sempre há chão com custo), o caminho inicial -1 e as quatro bordas (os campos da borda têm x = y = 0 e nunca entram na lista), o antecessor do `ClearMap` (a matriz é nova a cada busca), o `>=` da poda, o -1 da heurística e o 0 do destino (deslocam tudo por uma constante), o `UNPASS` do `FillMap` (o `MovePossible` da base já o recusa) e o andar fixo do passo (o mapa do teste só tem o andar 7). Não detectado: o menor custo sem exigir `> 0` (muda só a ordem da busca, e o caminho final não muda nos mundos sorteados) | L2 | pass |
| Mutação (fatia 1) | 53 mutantes de `todo.go` (os 100 ms e o máximo da direção; em `ToDoClear` o resultado, o passo depois da ação atual, os dois textos, o NPC, o estímulo e cada campo zerado; o `ToDoStop` e o aviso; o `ToDoAdd` (o jogador, a execução, a contagem); o `ToDoStart` (a fila vazia, a ação atual, o mínimo, a chave, o `NextWakeup`); a espera do `ToDoYield` e do `ToDoWait`; a fala (o destinatário, o erro, o spam, a ordem e o modo); o tipo da mudança de estado; o giro; o `ToDoAttack` (o `RESULT`, a distância, o tipo); e cada caso do `CalculateDelay`). **52 detectados**, os dois do `DeleteDynamicString` depois de comparar a tabela de strings limpa (apagar só marca a entrada). Equivalente: `<=` no passo (com a hora igual, os dois dão 0) | L2 | pass |
