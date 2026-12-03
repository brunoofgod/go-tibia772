# Módulo original: `receiving.c` (os comandos do cliente)

- **Status da spec:** em andamento. O módulo lê os pacotes que o cliente manda (`ReceiveData`: o primeiro byte é o comando) e passa cada comando ao jogo (a fila de ações do jogador, os objetos, as falas, os canais, a troca, o grupo). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. As conferências e o movimento** | `CommandAllowed`, `CheckSpecialCoordinates`, `CheckVisibility`, `CheckObjectType`, `GetObjectType`, `CGoDirection`, `CGoPath`, `CStop`, `CRotate`, `CLookAtPoint`, `CRefreshField` | **feita** (2026-12-03) |
| 2. As falas, os canais e os pedidos | `CTalk`, `CGetChannels`, `CJoinChannel`, `CLeaveChannel`, `CPrivateChannel`, `CProcessRequest`, `CRemoveRequest`, `CCancelRequest`, `COpenChannel`, `CInviteToChannel`, `CExcludeFromChannel` | a fazer |
| 3. Os objetos | `CMoveObject`, `CTradeObject`, `CInspectTrade`, `CAcceptTrade`, `CRejectTrade`, `CUseObject`, `CUseTwoObjects`, `CUseOnCreature`, `CTurnObject`, `CCloseContainer`, `CUpContainer`, `CRefreshContainer` | a fazer |
| 4. O jogador e o grupo | `CGetOutfit`, `CSetOutfit`, `CEditText`, `CEditList`, `CSetTactics`, `CAttack`, os do grupo, `CCancel`, `CAddBuddy`, `CRemoveBuddy`, `CQuitGame` | a fazer |
| 5. Os relatórios e o despacho | `CBugReport`, `CErrorFileEntry`, `CRuleViolation`, `ReceiveData` | a fazer |

- **Destino Go:** [`internal/game/interfaces/protocol/decode`](../../internal/game/interfaces/protocol/decode/commands.go): `decode.Commands` lê do `stream.ReadBuffer` (o `TReadBuffer`) e chama o jogo pelo `decode.Env`. A conexão é o `decode.Conn` (opaco; `nil` é o NULL). Os que lançam `RESULT` no original devolvem `error` (um `result.Result`); o erro de leitura do pacote (o `const char*` "buffer empty") sobe como `error`.
- **Prova:** [`test/differential/receiving_test.go`](../../test/differential/receiving_test.go) (fatia 1).

## 1. Fatia 1: as conferências e o movimento

| Original | Go | O que faz |
|---|---|---|
| `CommandAllowed(conn, cmd)` | `Commands.CommandAllowed` | no jogo (estado 4), todos menos os de login (10 e 11); morrendo ou morto (5, 6), só sair (`0x14`), o ping (`0x1e`), o relatório de erro (`0xe6`) e a entrada no arquivo de erros (`0xe8`); os outros estados são o erro |
| `CheckSpecialCoordinates(cmd, x, y, z, flag)` | `Commands.CheckSpecialCoordinates` | as do mapa: `IsOnMap`; as especiais (x `0xffff`): y 0 vale o flag, y de 11 a 63 e acima de 79 são o print de nível 3 |
| `CheckVisibility(cmd, conn, x, y, z)` | `Commands.CheckVisibility` | `IsVisible`; senão o print com a posição do jogador |
| `CheckObjectType(cmd, t)`, `GetObjectType(t)` | idem | `ObjectTypeExists`; senão o print (e o tipo 0) |
| `CGoDirection(conn, dx, dy)` | `Commands.CGoDirection` | `ToDoClear` (o passo jogado fora: `SendSnapback`), `ToDoAdd` do passo `TDGo` e `ToDoStart`; o `RESULT` vai ao cliente (`SendResult`) e o jogador espera (`ToDoYield`) |
| `CGoPath(conn, buf)` | `Commands.CGoPath` | quantos passos (1 byte) e a direção de cada um (1 leste, 2 nordeste, 3 norte, 4 noroeste, 5 oeste, 6 sudoeste, 7 sul, 8 sudeste; o 0 e acima de 8 não andam), como `CGoDirection` |
| `CStop(conn)` | `Commands.CStop` | `ToDoStop` |
| `CRotate(conn, dir)` | `Commands.CRotate` | `ToDoRotate` e `ToDoStart` (só as direções 0 a 3), com o `RESULT` como em `CGoDirection` |
| `CLookAtPoint(conn, buf)` | `Commands.CLookAtPoint` | x(2) y(2) z: as coordenadas conferidas (`0x8c`), a visibilidade (só as do mapa), `GetObject` (o z é a posição no container das especiais; nas do mapa, −1) e `Look`; o `RESULT` vai ao cliente |
| `CRefreshField(conn, buf)` | `Commands.CRefreshField` | x(2) y(2) z: no mapa e visível (`0xc9`), `SendFieldData` |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| O comando do log de `GetObjectType` é sempre 120, qualquer que seja o comando | `GetObjectType` |
| As coordenadas especiais com y 0 valem o flag (as outras, de 1 a 10 e de 64 a 79) | `CheckSpecialCoordinates` |
| O erro de leitura (o pacote curto) não é pego pelos comandos: sobe (o `RESULT` é pego, o resto não) | todos os que leem |
| `CGoPath` lê o número de passos antes de conferir o jogador | `CGoPath` |

### Emulador (fatia 1)
- **O mundo:** uma conexão (às vezes NULL) com o estado na memória, um jogador (às vezes nenhum), a posição, o limite do mapa, quantos tipos existem e o que a fila e `Look` lançam (`RESULT` sorteados) ou devolvem; o pacote num `TReadBuffer` de verdade (às vezes cortado).
- **O real e os stubs:** os comandos e o `TReadBuffer` são os de verdade; `GetPlayer`, `GetPosition`, `IsVisible`, `IsOnMap`, `ObjectTypeExists`, `ObjectType::setTypeID`, `GetObject`, `Object::exists`, `Look`, a fila (`ToDoClear`, `ToDoAdd`, `ToDoStart`, `ToDoYield`, `ToDoStop`, `ToDoRotate`) e os `Send*` são stubs que registram.
- **O que o teste compara:** as chamadas, os erros, os prints, o retorno e a exceção de leitura.

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| RV-1 | **As conferências e o movimento:** 4 mundos com 1.500 operações (6.000), em 2 pedaços. Cobertura de `commands.go`: 100% | L2 | pass |
| Mutação (fatia 1) | 22 mutantes de `commands.go` (os comandos no jogo e morto, os estados, o y 0, os limites das especiais, a posição no print, o tipo 0, o passo jogado fora, a espera depois do `RESULT`, o passo, as direções, o 0, o número de passos, o `ToDoStop`, a direção sem sinal, o `ToDoStart` depois do erro, a visibilidade das especiais, a posição no container, o `exists`, o mapa, o z), no modo completo. **21 de 21 detectados** (1 não compilou) | L2 | pass |
