# Módulo original: `cract.c` (as ações das criaturas)

- **Status da spec:** em andamento. O módulo é o que a criatura faz: a fila de ações (`ToDo*`), executada aos poucos pela `ToDoQueue`; o caminho até um campo (`TShortway`); e as ações em si (andar, girar, mover, trocar, usar, atacar, falar) e os avisos a quem as vê (`Notify*`). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. A fila** | `ToDoClear`, `ToDoStop`, `ToDoAdd`, `ToDoStart`, `ToDoYield`, `ToDoWait`, `ToDoTalk`, `ToDoChangeState`, `ToDoRotate`, `ToDoAttack`, `CalculateDelay`, `vector<TToDoEntry>::operator()` | **feita** (2026-11-29) |
| **2. O caminho** | `TShortway` (construtores, `FillMap`, `ClearMap`, `Calculate`, `Expand`, destrutores), `matrix<TShortwayPoint>`, `ToDoGo` | **feita** (2026-11-29) |
| 3. As ações na fila | `ToDoMove` (×2), `ToDoTrade`, `ToDoUse` (×2), `ToDoTurn` | a fazer |
| 4. A execução | `Execute`, `Go`, `Rotate` (×2), `Move`, `Trade`, `Use`, `Turn`, `Attack` | a fazer |
| 5. Os avisos | `SetOnMap`, `DelOnMap`, `NotifyGo`, `NotifyTurn`, `NotifyDelete`, `NotifyCreate`, `NotifyChangeInventory`, `CreatureMoveStimulus` | a fazer |

- **Destino Go:** [`internal/game/domain/creature`](../../internal/game/domain/creature) (os métodos são do `Registry`, que tem a `ToDoQueue`; a fila fica na própria criatura, em `Creature.ToDoList`).
- **Prova:** [`test/differential/todo_test.go`](../../test/differential/todo_test.go) (fatias 1 e 2).

## 1. Fatia 1: a fila

A fila é `Creature.ToDoList` (o `vector<TToDoEntry>` em `+0x2d4`), com `NrToDo` ações, a atual em `ActToDo`, `LockToDo` enquanto é executada e `Stop` para parar depois da ação atual. Cada ação (`ToDoEntry`, 24 bytes) é o tipo e uma união de cinco palavras. Os métodos (em [`todo.go`](../../internal/game/domain/creature/todo.go)) recebem um `ToDoEnv`: a hora, o `SendSnapback` (sending.c), as strings dinâmicas (strings.c) e o `ChangeNPCState` (crnonpl.c); `ToDoAttack` pede também o `AttackEnv`.

| Tipo | Valor | A união |
|---|---|---|
| `TDWait` | 0 | a hora |
| `TDGo` | 1 | x, y, z |
| `TDRotate` | 2 | a direção |
| `TDMove`, `TDTrade`, `TDTurn` | 3, 4, 6 | (fatia 3) |
| `TDUse` | 5 | a segunda palavra diz se usa dois objetos (o atraso do multiuso) |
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

## 2. Dependências
- **Chama:** `GetFirstObject` (map.c), `TCreature::MovePossible` (virtual), `SendSnapback` (sending.c), `AddDynamicString`/`DeleteDynamicString` (strings.c), `ChangeNPCState` (crnonpl.c), `TCombat::CanToDoAttack` e `GetDistance` (crcombat.c), a `ToDoQueue` (crmain.c).
- **É chamado por:** os comandos do cliente (receiving.c), a IA dos monstros e dos NPCs, o combate, a morte e o login.

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CRA-1 | **A fila:** 30 mundos com 200 operações (6.000), em 2 pedaços, cada uma sobre uma fila sorteada. Cobertura de `todo.go`: 100%, menos o texto nulo de `ToDoTalk` | L2 | pass |
| CRA-2 | **O caminho:** no mesmo teste (agora com `ToDoGo` e o `TShortway` direto em um terço das operações). Cobertura de `shortway.go`: 100%, menos os dois erros internos de `Expand` | L2 | pass |
| Mutação (fatia 2) | 62 mutantes de `shortway.go` (os quatro limites; o construtor: o quadrado, a posição, o caminho inicial; o `FillMap`: o `BANK`, o `UNPASS`, o 0, o `MovePossible`, o menor custo, as coordenadas, cada borda; o `ClearMap`; o `Expand`: a lista, o comprimento, a poda, a diagonal, a comparação, o antecessor, a criatura, o bloqueado, a saída da lista, a heurística em três formas, a ordem; o `Calculate`: o quadrado, o próprio campo, o destino, o resultado, o máximo, o `dest`, os campos do passo; o `ToDoGo`: os dois andares, o último passo, a execução, o lado, o passo reto, o quadrado do jogador, o `ToDoClear`, o aviso e o `NOWAY`). **49 detectados.** Equivalentes no Go: o 1000 inicial (sempre há chão com custo), o caminho inicial -1 e as quatro bordas (os campos da borda têm x = y = 0 e nunca entram na lista), o antecessor do `ClearMap` (a matriz é nova a cada busca), o `>=` da poda, o -1 da heurística e o 0 do destino (deslocam tudo por uma constante), o `UNPASS` do `FillMap` (o `MovePossible` da base já o recusa) e o andar fixo do passo (o mapa do teste só tem o andar 7). Não detectado: o menor custo sem exigir `> 0` (muda só a ordem da busca, e o caminho final não muda nos mundos sorteados) | L2 | pass |
| Mutação (fatia 1) | 53 mutantes de `todo.go` (os 100 ms e o máximo da direção; em `ToDoClear` o resultado, o passo depois da ação atual, os dois textos, o NPC, o estímulo e cada campo zerado; o `ToDoStop` e o aviso; o `ToDoAdd` (o jogador, a execução, a contagem); o `ToDoStart` (a fila vazia, a ação atual, o mínimo, a chave, o `NextWakeup`); a espera do `ToDoYield` e do `ToDoWait`; a fala (o destinatário, o erro, o spam, a ordem e o modo); o tipo da mudança de estado; o giro; o `ToDoAttack` (o `RESULT`, a distância, o tipo); e cada caso do `CalculateDelay`). **52 detectados**, os dois do `DeleteDynamicString` depois de comparar a tabela de strings limpa (apagar só marca a entrada). Equivalente: `<=` no passo (com a hora igual, os dois dão 0) | L2 | pass |
