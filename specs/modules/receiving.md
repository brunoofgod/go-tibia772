# Módulo original: `receiving.c` (os comandos do cliente)

- **Status da spec:** em andamento. O módulo lê os pacotes que o cliente manda (`ReceiveData`: o primeiro byte é o comando) e passa cada comando ao jogo (a fila de ações do jogador, os objetos, as falas, os canais, a troca, o grupo). É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. As conferências e o movimento** | `CommandAllowed`, `CheckSpecialCoordinates`, `CheckVisibility`, `CheckObjectType`, `GetObjectType`, `CGoDirection`, `CGoPath`, `CStop`, `CRotate`, `CLookAtPoint`, `CRefreshField` | **feita** (2026-12-03) |
| **2. As falas, os canais e os pedidos** | `CTalk`, `CGetChannels`, `CJoinChannel`, `CLeaveChannel`, `CPrivateChannel`, `CProcessRequest`, `CRemoveRequest`, `CCancelRequest`, `COpenChannel`, `CInviteToChannel`, `CExcludeFromChannel` | **feita** (2026-12-03) |
| **3a. Os objetos** | `CMoveObject`, `CTradeObject`, `CInspectTrade`, `CAcceptTrade`, `CRejectTrade`, `CUseObject`, `CTurnObject`, `CCloseContainer`, `CUpContainer`, `CRefreshContainer` | **feita** (2026-12-03) |
| **3b. Usar com outro** | `CUseTwoObjects`, `CUseOnCreature` | **feita** (2026-12-03) |
| 4. O jogador e o grupo | `CGetOutfit`, `CSetOutfit`, `CEditText`, `CEditList`, `CSetTactics`, `CAttack`, os do grupo, `CCancel`, `CAddBuddy`, `CRemoveBuddy`, `CQuitGame` | a fazer |
| 5. Os relatórios e o despacho | `CBugReport`, `CErrorFileEntry`, `CRuleViolation`, `ReceiveData` | a fazer |

- **Destino Go:** [`internal/game/interfaces/protocol/decode`](../../internal/game/interfaces/protocol/decode/commands.go): `decode.Commands` lê do `stream.ReadBuffer` (o `TReadBuffer`) e chama o jogo pelo `decode.Env`. A conexão é o `decode.Conn` (opaco; `nil` é o NULL). Os que lançam `RESULT` no original devolvem `error` (um `result.Result`); o erro de leitura do pacote (o `const char*` "buffer empty") sobe como `error`.
- **Prova:** [`test/differential/receiving_test.go`](../../test/differential/receiving_test.go) (fatia 1), [`receivechat_test.go`](../../test/differential/receivechat_test.go) (fatia 2), [`receiveobjects_test.go`](../../test/differential/receiveobjects_test.go) (fatia 3a), [`receiveuse_test.go`](../../test/differential/receiveuse_test.go) (fatia 3b).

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

## 1a. Fatia 2: as falas, os canais e os pedidos

Em [`chat.go`](../../internal/game/interfaces/protocol/decode/chat.go), pelo `decode.ChatEnv` (os direitos, o nível, os canais, a fila de falas, os pedidos do jogador e os `Send*`).

| Original | Go | O que faz |
|---|---|---|
| `CTalk(conn, buf)` | `Commands.CTalk` | o modo (1 a 15 menos o 12; senão o print), o destinatário (os privados 4, 7, 11, 15; até 29 bytes; vazio é o print), o canal (os de canal 5, 10, 14; o que não existe é o print; o destinatário vira o número) e o texto (até 255 bytes; vazio é o print). Sem jogador, o print; com quebra de linha, o erro. Sem o direito, os modos de gamemaster viram os comuns (7 → 4 sem `READ_GAMEMASTER_CHANNEL`; 9, 10, 11 → 1, 5, 4 sem `GAMEMASTER_BROADCAST`; 13, 14, 15 → 1, 5, 4 sem `ANONYMOUS_BROADCAST`). O nível 1 não grita (3) nem fala em canal (5). Os de canal: o dos pedidos (3) é o print; fora do canal, vira o 1 sem destinatário. No canal 7 com `HIGHLIGHT_HELP_CHANNEL`, o ponto de atividade do tutor e o modo 12. O 8 (a fala de quem pediu) vai ao gamemaster que atende (sem ele: o aviso; se sumiu, `SendCloseRequest` e o pedido apagado). O 6 abre o pedido (`AddDynamicString`, a rodada, ninguém atendendo) e o mostra a cada conexão de 3 a 6 com o jogador no canal 3. O resto: `ToDoTalk` e `ToDoStart`, com o `RESULT` ao cliente e a espera |
| `CGetChannels(conn)` | `Commands.CGetChannels` | `SendChannels` |
| `CJoinChannel(conn, buf)` | `Commands.CJoinChannel` | o canal(2) que existe: `JoinChannel` e, no dos pedidos, `SendOpenRequestQueue` e `SendExistingRequests`; no próprio, `SendOpenOwnChannel`; senão `SendOpenChannel`. O `RESULT` é o print "Spieler darf Kanal nicht hören" |
| `CLeaveChannel(conn, buf)` | `Commands.CLeaveChannel` | o canal(2) que existe: `LeaveChannel(ch, id, true)` |
| `CPrivateChannel(conn, buf)` | `Commands.CPrivateChannel` | o nome: `GetCharacterID` (0: o `RESULT` 26), consigo mesmo é o aviso, senão `SendPrivateChannel` com `GetCharacterName` |
| `CProcessRequest(conn, buf)` | `Commands.CProcessRequest` | o gamemaster (com o canal 3 disponível) e o nome: `IdentifyPlayer` (fora: o aviso); o pedido aberto e sem ninguém passa a ele e sai da fila (`DeleteGamemasterRequest`); senão o aviso |
| `CRemoveRequest(conn, buf)` | `Commands.CRemoveRequest` | como `CProcessRequest`; o pedido sem ninguém sai da fila; o dele (ou o sem ninguém) é fechado (`SendCloseRequest` à conexão de quem pediu) e apagado |
| `CCancelRequest(conn)` | `Commands.CCancelRequest` | com o canal 3 disponível e o pedido aberto: sem ninguém, sai da fila; senão `SendFinishRequest` ao gamemaster; o pedido é apagado |
| `COpenChannel(conn)`, `CInviteToChannel(conn, buf)`, `CExcludeFromChannel(conn, buf)` | idem | `OpenChannel`, `InviteToChannel` (o nome vazio é o print de nível 2) e `ExcludeFromChannel`, com o `RESULT` ao cliente |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| O nome que vai a `SendFinishRequest` é o texto "Name", não o do jogador | `CProcessRequest`, `CRemoveRequest` |
| O jogador da conexão não é conferido (o original lê do NULL); o Go não faz nada | `CPrivateChannel` |
| O erro da conexão NULL perdeu o nome ("CJoinChannel:  ist NULL.") | `CJoinChannel` |
| O texto do pedido apagado continua na tabela de textos dinâmicos (só `Request` volta a 0) | `CTalk`, `CRemoveRequest`, `CCancelRequest` |
| O jogador é procurado antes de ler o nome; sem ele, o nome fica no pacote | `CInviteToChannel`, `CExcludeFromChannel` |

### Emulador (fatia 2)
- **O mundo:** 3 conexões (os estados sorteados) e 5 jogadores com o `TPlayer` no emulador (o id, o nome, o nível, a conexão e os campos do pedido, sorteados a cada operação); os direitos, os canais assinados e disponíveis, quantos canais há, `GetCreature`, `GetPlayer`, a rodada, `IdentifyPlayer`, `GetCharacterID` e `GetCharacterName`, e os `RESULT` da fila e dos canais.
- **O real e os stubs:** os comandos e o `TReadBuffer` são os de verdade; o resto são stubs que registram (`ToDoTalk` registra o destinatário como texto).
- **O que o teste compara:** as chamadas, os erros, os prints, a exceção de leitura e os campos do pedido de cada jogador (`Request`, `RequestTimestamp`, `RequestProcessingGamemaster`, `TutorActivities`).

## 1b. Fatia 3a: os objetos

Em [`objects.go`](../../internal/game/interfaces/protocol/decode/objects.go), pelo `decode.ObjectEnv` (os flags do tipo, as ações da fila, a troca, as janelas de container e os `Send*`).

| Original | Go | O que faz |
|---|---|---|
| `CMoveObject(conn, buf)` | `Commands.CMoveObject` | x(2) y(2) z o tipo(2) rnum, x(2) y(2) z do destino e a quantidade: a origem conferida (`0x78`; as do mapa, visíveis), o destino (as especiais com y 0 valem), visível (as do mapa); o tipo 0 e o `CUMULATIVE` com quantidade 0 não fazem nada; `ToDoMove` e `ToDoStart`, com o `RESULT` (menos o 0) ao cliente e a espera |
| `CTradeObject(conn, buf)` | `Commands.CTradeObject` | x y z o tipo rnum e o parceiro(4): a origem conferida (`0x7d`); `ToDoTrade` e `ToDoStart`, como `CMoveObject` |
| `CInspectTrade(conn, buf)` | `Commands.CInspectTrade` | de quem (o byte 0 é o próprio) e a posição: `TPlayer::InspectTrade` e `Look` do objeto que existe, com o `RESULT` ao cliente |
| `CAcceptTrade(conn)`, `CRejectTrade(conn)` | idem | `TPlayer::AcceptTrade`, `TPlayer::RejectTrade` |
| `CUseObject(conn, buf)` | `Commands.CUseObject` | x y z o tipo rnum e a janela: a origem conferida (`0x82`); o tipo 0, o `MULTIUSE` e o container com janela acima de 15 não fazem nada; `ToDoWait(100)`, `ToDoUse(1, x, y, z, tipo, rnum, janela, 0, 0, 0, tipo 0, 0)` e `ToDoStart`; o `RESULT`: `ToDoClear`, ao cliente e a espera |
| `CTurnObject(conn, buf)` | `Commands.CTurnObject` | x y z o tipo rnum: a origem conferida (`0x85`); `ToDoWait(100)`, `ToDoTurn` e `ToDoStart`, como `CUseObject` |
| `CCloseContainer(conn, buf)` | `Commands.CCloseContainer` | a janela (até 15): `SetOpenContainer(NONE)` e `SendCloseContainer` |
| `CUpContainer(conn, buf)` | `Commands.CUpContainer` | a janela aberta: o container de fora; o mapa (tipo 0) ou uma posição do corpo (1 a 10) fecham a janela; senão ele passa à janela (`SendContainer`) |
| `CRefreshContainer(conn, buf)` | `Commands.CRefreshContainer` | a janela aberta: `SendContainer` |

### Quirks preservados (fatia 3a)
| Quirk | Onde |
|---|---|
| O rnum das coordenadas do mapa é sempre 1, qualquer que seja o do cliente | `CMoveObject`, `CTradeObject` |
| O `RESULT` 0 (NOERROR) lançado não volta ao cliente nem faz esperar | `CMoveObject`, `CTradeObject` |
| O byte de `CInspectTrade` é invertido: 0 é a oferta do próprio jogador | `CInspectTrade` |

### Emulador (fatia 3a)
- **O mundo:** o da fatia 1, com os flags `CUMULATIVE`, `MULTIUSE` e `CONTAINER` sorteados por tipo, as 16 janelas, o container de fora de cada um (o mapa, as posições do corpo, outros), o objeto da troca e os `RESULT` das ações.
- **O real e os stubs:** os comandos e o `TReadBuffer` são os de verdade; `ObjectType::getFlag`, as ações (`ToDoMove`, `ToDoTrade`, `ToDoWait`, `ToDoUse`, `ToDoTurn`), a troca, `GetOpenContainer`, `SetOpenContainer`, `Object::getContainer`, `Object::getObjectType` (o tipo falso é o próprio objeto) e os `Send*` são stubs.
- **O que o teste compara:** as chamadas, os erros, os prints e a exceção de leitura. O `RESULT` 0 lançado não é sorteado (os stubs usam o 0 para "não lança"), e o `ToDoClear` que lança dentro do catch termina o original.

## 1c. Fatia 3b: usar com outro

Em [`use.go`](../../internal/game/interfaces/protocol/decode/use.go), pelo `decode.UseEnv` (`GetCreature`, a janela de visão da conexão e `ToDoUse(n, Object, Object)`).

| Original | Go | O que faz |
|---|---|---|
| `CUseTwoObjects(conn, buf)` | `Commands.CUseTwoObjects` | x y z o tipo rnum do objeto e do segundo: o primeiro conferido (`0x83`), não 0 e de `MULTIUSE`; o segundo conferido (as especiais com y 0 não valem) e não 0; `ToDoWait(100)`, `ToDoUse(2, …, 0, …)` e `ToDoStart`, com o `RESULT` como em `CUseObject` |
| `CUseOnCreature(conn, buf)` | `Commands.CUseOnCreature` | x y z o tipo rnum e o id(4) da criatura: o objeto conferido (`0x84`) e não 0; a criatura que existe e se vê, não jogador; ao alcance (a distância em x e em y menor que a metade da janela de visão da conexão; senão o `RESULT` 5); o objeto e o da criatura existem (senão o `RESULT` 1); `ToDoWait(100)`, `ToDoUse(2, objeto, objeto da criatura)` e `ToDoStart`, com o `RESULT` como em `CUseObject` |

### Quirks preservados (fatia 3b)
| Quirk | Onde |
|---|---|
| Usar num jogador não faz nada (o tipo `PLAYER` é recusado em silêncio) | `CUseOnCreature` |

### Emulador (fatia 3b)
- **O mundo:** o da fatia 3a, com 4 criaturas no emulador (o id, a posição, o tipo e o objeto; às vezes `GetCreature` não as acha), a posição do jogador e a janela de visão da conexão (`+0x4864`, `+0x4868`).
- **O real e os stubs:** os comandos e o `TReadBuffer` são os de verdade; `GetCreature` e `ToDoUse(n, Object, Object)` são stubs, além dos da fatia 3a.
- **O que o teste compara:** as chamadas, os erros, os prints e a exceção de leitura.

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| RV-1 | **As conferências e o movimento:** 4 mundos com 1.500 operações (6.000), em 2 pedaços. Cobertura de `commands.go`: 100% | L2 | pass |
| Mutação (fatia 1) | 22 mutantes de `commands.go` (os comandos no jogo e morto, os estados, o y 0, os limites das especiais, a posição no print, o tipo 0, o passo jogado fora, a espera depois do `RESULT`, o passo, as direções, o 0, o número de passos, o `ToDoStop`, a direção sem sinal, o `ToDoStart` depois do erro, a visibilidade das especiais, a posição no container, o `exists`, o mapa, o z), no modo completo. **21 de 21 detectados** (1 não compilou) | L2 | pass |
| RV-2 | **As falas, os canais e os pedidos:** 4 mundos com 1.500 operações (6.000), em 2 pedaços. Cobertura de `chat.go`: 100% menos o jogador NULL de `CPrivateChannel` | L2 | pass |
| Mutação (fatia 2) | 24 mutantes de `chat.go` (o modo 12, os modos sem direito, o limite do canal, o destinatário do canal, a quebra de linha, o nível 1 ao gritar e nos canais, fora do canal, o canal 7, o ponto de atividade, o 8 sem gamemaster, o pedido apagado, a rodada, o canal 3 no pedido, o próprio canal, o flag de saída, consigo mesmo, o pedido já atendido, o de outro gamemaster, a conexão do gamemaster, o nome vazio, o "Name"), no modo completo. **23 de 23 detectados** (1 não compilou) | L2 | pass |
| RV-3a | **Os objetos:** 4 mundos com 1.500 operações (6.000), em 2 pedaços. Cobertura de `objects.go`: 100% menos o `RESULT` 0 e o `ToDoClear` que lança no catch | L2 | pass |
| Mutação (fatia 3a) | 22 mutantes de `objects.go` (a visibilidade das especiais, o `ToDoClear` do catch, a espera, o rnum 1, o y 0 do destino, a visibilidade do destino, a quantidade 0, a quantidade, o parceiro de 4 bytes, o byte invertido, aceitar e recusar, o `MULTIUSE`, a janela 15, o `ToDoWait`, a janela no `ToDoUse`, o catch de virar, a janela até 15, o `SetOpenContainer` ao fechar, a posição 10 do corpo, o container de fora, a janela vazia), no modo completo. **22 de 22 detectados** | L2 | pass |
| RV-3b | **Usar com outro:** 4 mundos com 1.500 operações (6.000), em 2 pedaços. Cobertura de `use.go`: 100% | L2 | pass |
| Mutação (fatia 3b) | 16 mutantes de `use.go` (o `MULTIUSE`, o tipo 0 do segundo, o rnum do segundo, o `ToDoClear` do catch, o tipo 0, a criatura, a visibilidade da criatura, o tipo recusado, os limites em x e em y, o `RESULT` 5, o rnum, o objeto da criatura, a quantidade, o `abs`, a espera), no modo completo. **11 de 12 detectados** (4 não compilaram); o que sobra (a criatura de id 0) é equivalente. O gerador ganhou a janela 1 e a criatura ao lado do jogador | L2 | pass |
