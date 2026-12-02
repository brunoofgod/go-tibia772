# Módulo original: `moveuse.c` (as regras de mover e usar)

- **Status da spec:** em andamento. O módulo é o motor de regras de `moveuse.dat`: para cada evento (usar, usar em outro objeto, mover, colidir, separar), as regras "condições -> ações" que o jogo confere e executa; e as ações especiais (os depots, as cartas, as portas, a comida, os líquidos, as armas). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. A carga** | `LoadParameters`, `LoadCondition`, `LoadAction`, `LoadDataBase`, `InitMoveUse`, `ExitMoveUse` e os vetores | **feita** (2026-12-02) |
| 2. As condições | `GetEventObject`, `Compare`, `CheckCondition` | a fazer |
| 3. As ações simples | `CreateObject`, `ChangeObject`, `MoveOneObject`, `MoveAllObjects`, `DeleteAllObjects`, `ClearField`, `TextEffect` | a fazer |
| 4. Executar | `ExecuteAction`, `HandleEvent` | a fazer |
| 5. Os depots e as cartas | `LoadDepotBox`, `SaveDepotBox`, `SendMail`, `SendMails` | a fazer |
| 6. Usar | `UseContainer`, `UseChest`, `UseLiquidContainer`, `UseFood`, `UseTextObject`, `UseAnnouncer`, `UseKeyDoor`, `UseNameDoor`, `UseLevelDoor`, `UseQuestDoor`, `UseWeapon`, `UseChangeObject`, `UseObject`, `UseObjects` | a fazer |
| 7. Os eventos de movimento | `MovementEvent`, `SeparationEvent`, `CollisionEvent` | a fazer |

- **Destino Go:** [`internal/game/domain/moveuse`](../../internal/game/domain/moveuse) (o banco e as regras) e [`internal/game/interfaces/persistence/moveusefile`](../../internal/game/interfaces/persistence/moveusefile) (a leitura de `moveuse.dat`).
- **Prova:** [`test/differential/moveusedb_test.go`](../../test/differential/moveusedb_test.go) (fatia 1).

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

## 2. Dependências
- **Chama:** o léxico (`TReadScriptFile`, script.c), os nomes de flags e atributos (objects.c, map.c), os nomes de skills (crskill.c), as strings dinâmicas (strings.c), `PackAbsoluteCoordinate` e `PackRelativeCoordinate` (utils.c).
- **É chamado por:** a inicialização do jogo (`InitMoveUse`, `ExitMoveUse`).

## 3. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| MU-1 | **A carga:** 30 mundos com 40 arquivos `moveuse.dat` sorteados (1.200), em 2 pedaços. Cobertura de `moveusefile/load.go`: 98% (falta o erro de mais de 5 parâmetros, que não acontece) | L2 | pass |
| Mutação (fatia 1) | 22 mutantes de `moveusefile/load.go` e `database.go` (sem parâmetros, a vírgula, os nomes dos objetos, o vetor relativo, o direito 55, a comparação com sinal, o `N`, o próximo token, a ordem de `HasQuestValue`, o tipo de `CountObjectsOnMap`, o vetor de `ChangeRel`, a ordem de `WriteText`, o tipo da condição, os bancos zerados, o nome do bloco, a primeira condição, o `~`, a lista de condições, o texto solto, a última ação, as cartas, o reaproveitamento do vetor), no modo completo. **21 detectados.** Não detectado: zerar as cartas no `InitMoveUse` (equivalente até a fatia 5, que cria as cartas) | L2 | pass |
