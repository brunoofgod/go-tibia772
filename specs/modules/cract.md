# Módulo original: `cract.c` (as ações das criaturas)

- **Status da spec:** em andamento. O módulo é o que a criatura faz: a fila de ações (`ToDo*`), executada aos poucos pela `ToDoQueue`; o caminho até um campo (`TShortway`); e as ações em si (andar, girar, mover, trocar, usar, atacar, falar) e os avisos a quem as vê (`Notify*`). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. A fila** | `ToDoClear`, `ToDoStop`, `ToDoAdd`, `ToDoStart`, `ToDoYield`, `ToDoWait`, `ToDoTalk`, `ToDoChangeState`, `ToDoRotate`, `ToDoAttack`, `CalculateDelay`, `vector<TToDoEntry>::operator()` | **feita** (2026-11-29) |
| 2. O caminho | `TShortway` (construtores, `FillMap`, `ClearMap`, `Calculate`, `Expand`), `ToDoGo` | a fazer |
| 3. As ações na fila | `ToDoMove` (×2), `ToDoTrade`, `ToDoUse` (×2), `ToDoTurn` | a fazer |
| 4. A execução | `Execute`, `Go`, `Rotate` (×2), `Move`, `Trade`, `Use`, `Turn`, `Attack` | a fazer |
| 5. Os avisos | `SetOnMap`, `DelOnMap`, `NotifyGo`, `NotifyTurn`, `NotifyDelete`, `NotifyCreate`, `NotifyChangeInventory`, `CreatureMoveStimulus` | a fazer |

- **Destino Go:** [`internal/game/domain/creature`](../../internal/game/domain/creature) (os métodos são do `Registry`, que tem a `ToDoQueue`; a fila fica na própria criatura, em `Creature.ToDoList`).
- **Prova:** [`test/differential/todo_test.go`](../../test/differential/todo_test.go) (fatia 1).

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

## 2. Dependências
- **Chama:** `SendSnapback` (sending.c), `AddDynamicString`/`DeleteDynamicString` (strings.c), `ChangeNPCState` (crnonpl.c), `TCombat::CanToDoAttack` e `GetDistance` (crcombat.c), a `ToDoQueue` (crmain.c).
- **É chamado por:** os comandos do cliente (receiving.c), a IA dos monstros e dos NPCs, o combate, a morte e o login.

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CRA-1 | **A fila:** 30 mundos com 200 operações (6.000), em 2 pedaços, cada uma sobre uma fila sorteada. Cobertura de `todo.go`: 100%, menos o texto nulo de `ToDoTalk` | L2 | pass |
| Mutação (fatia 1) | 53 mutantes de `todo.go` (os 100 ms e o máximo da direção; em `ToDoClear` o resultado, o passo depois da ação atual, os dois textos, o NPC, o estímulo e cada campo zerado; o `ToDoStop` e o aviso; o `ToDoAdd` (o jogador, a execução, a contagem); o `ToDoStart` (a fila vazia, a ação atual, o mínimo, a chave, o `NextWakeup`); a espera do `ToDoYield` e do `ToDoWait`; a fala (o destinatário, o erro, o spam, a ordem e o modo); o tipo da mudança de estado; o giro; o `ToDoAttack` (o `RESULT`, a distância, o tipo); e cada caso do `CalculateDelay`). **52 detectados**, os dois do `DeleteDynamicString` depois de comparar a tabela de strings limpa (apagar só marca a entrada). Equivalente: `<=` no passo (com a hora igual, os dois dão 0) | L2 | pass |
