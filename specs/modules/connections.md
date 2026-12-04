# Módulo original: `connections.c` (as conexões dos clientes)

- **Status da spec:** completa (2026-12-04): as 2 fatias feitas e verificadas. O módulo guarda as 1.100 conexões (`Connections[1100]`, 0x51f8 bytes cada): o estado de cada uma, o pacote que chegou, o anel de saída (o de `sending.c`), o terminal do cliente, a janela de visão, o personagem e a tabela das criaturas que o cliente conhece. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. O ciclo de vida, as consultas e as criaturas conhecidas** | o construtor, `ResetTimer`, `EmergencyPing`, `GetPID`, `GetSocket`, `GetIPAddress`, `Free`, `Assign`, `Connect`, `Login`, `EnterGame`, `Die`, `Logout`, `Close`, `Disconnect`, `GetPlayer`, `GetName`, `GetPosition`, `IsVisible`, `KnownCreature`, `NewKnownCreature`, `ClearKnownCreatureTable`, `UnchainKnownCreature`, `AssignFreeConnection`, `GetFirstConnection`, `GetNextConnection`, `InitConnections`, `ExitConnections` | **feita** (2026-12-04) |
| **2. O processamento e o login** | `Process`, `JoinGame`, `ProcessConnections` e as geradas pelo compilador | **feita** (2026-12-04) |

- **Destino Go:** [`internal/network/domain/connection`](../../internal/network/domain/connection/conn.go): o `Conn` (que embute o `OutBuffer` de `sending.c`), a `KnownCreature`, a `Table` (o vetor, o iterador e o semáforo, este pela interface `Locker`). O lado de fora (o relógio, o personagem, o sistema operacional) é o `connection.Env`; o lado da criatura (se existe, a posição e a cabeça da lista de quem a conhece, `TCreature::FirstKnowingConnection`) é o `connection.Links`.
- **Prova:** [`test/differential/connections_test.go`](../../test/differential/connections_test.go) (as duas fatias).

## 1. Fatia 1

### Os estados
0 livre, 1 com thread (`Assign`), 2 conectada (`Connect`), 3 no login (`Login`), 4 no jogo (`EnterGame`), 5 morto (`Die`), 6 saindo (`Logout`), 7 desconectada (`Close`, `Disconnect`).

### Os campos (os deslocamentos do `TConnection`)
`+0x2` o pacote, `+0x800` o tamanho, `+0x805` o pendente, `+0x806`–`+0x4828` o `OutBuffer`, `+0x481c` o número aleatório do login, `+0x482c` o IP (texto), `+0x483c` a chave XTEA, `+0x4850` `ConnectionIsOk`, `+0x4851` `ClosingIsDelayed`, `+0x4854` a hora do último pacote, `+0x4858` a da última ação, `+0x485c` e `+0x4860` o tipo e a versão do terminal, `+0x4864`–`+0x4870` a janela (o canto e o tamanho), `+0x4874` o personagem, `+0x4878` o nome, `+0x4898` a tabela (150 entradas de 16 bytes: o estado, a criatura, a próxima da lista da criatura e a conexão).

| Original | Go | O que faz |
|---|---|---|
| `ResetTimer(cmd)` | `Conn.ResetTimer` | no jogo (4, 5): a hora do último pacote e, se não é parar, cancelar, pedir o campo ou o container de novo nem o ping, a da última ação |
| `EmergencyPing()` | `Conn.EmergencyPing` | no jogo: se o último pacote foi há 79 segundos ou menos, finge que foi há 100; manda o ping |
| `GetPID`, `GetSocket`, `GetIPAddress` | idem | a thread (0 na livre), o socket (−1 sem conexão), o IP ("Unknown" sem conexão), com os erros |
| `Free`, `Assign`, `Connect(socket)`, `Login`, `EnterGame`, `Die` | idem | os estados (com os erros dos estados errados); `Assign` guarda o `getpid`; `Connect` guarda o socket, o IP do `getpeername` e o `rand` do login |
| `Logout(delay, flag)` | `Conn.Logout` | o estado 6; o personagem (se existe) perde a conexão (`ClearConnection`) e começa a sair (`StartLogout(false, flag)`); a conexão fecha `delay` segundos depois |
| `Close(delayed)` | `Conn.Close` | `ConnectionIsOk` falso, `ClosingIsDelayed`; a do estado 2 vai ao 7 |
| `Disconnect()` | `Conn.Disconnect` | esvazia a tabela (desligando as entradas), o estado 7 e `kill(pid, SIGHUP)` |
| `GetPlayer`, `GetName`, `GetPosition` | idem | nos estados 3 a 6: o personagem (`GetPlayer(id)`), o nome, a posição (0, 0, 0 sem personagem) |
| `IsVisible(x, y, z)` | `Conn.IsVisible` | na superfície, só os andares da superfície; embaixo, até 2 andares de diferença; o campo deslocado (a diferença de andar na diagonal) dentro da janela |
| `KnownCreature(id, update)` | `Conn.KnownCreature` | o estado da entrada da criatura (0: nenhuma); com `update`, a velha (2) vira conhecida (1), devolvendo ainda o 2 |
| `NewKnownCreature(id)` | `Conn.NewKnownCreature` | a entrada da criatura, uma livre ou a primeira cuja criatura não existe ou o cliente não vê (desligada); a criatura entra na cabeça da lista dela; devolve a que estava na entrada (para o cliente esquecer); cheia de visíveis, o print e 0 |
| `ClearKnownCreatureTable(unchain)`, `UnchainKnownCreature(id)` | idem | esvazia a tabela (com `unchain`, desligando as entradas usadas; a dona de cada entrada passa a ser esta conexão); tira a entrada desta conexão da lista da criatura |
| `AssignFreeConnection`, `GetFirstConnection`, `GetNextConnection`, `InitConnections`, `ExitConnections` | `Table.*` | a primeira livre (com o semáforo), o percurso pelas que não estão livres, todas livres e a fila de envio vazia, nada |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| O erro do estado diz "TConnection::Connect" | `Login` |
| O erro do estado diz "TConnection::Close" | `Disconnect` |
| O erro do estado é o de `GetPlayer` | `GetPosition` |
| `IsVisible` de uma criatura que o cliente pode ver é testado duas vezes ao procurar a entrada a substituir | `NewKnownCreature` |
| `NewKnownCreature` não preenche a dona da entrada: ela vem de `ClearKnownCreatureTable` (o login); antes disso, `Unchain` não acha a entrada | `NewKnownCreature` |

### As pré-condições (como no original)
- `NewKnownCreature` só para a criatura que a conexão ainda não conhece (`KnownCreature` deu 0): senão a entrada é religada e a lista vira um ciclo.
- `ClearKnownCreatureTable(false)` só para a tabela que não está em nenhuma lista (a da conexão nova, no login).
- A criatura que some precisa ser desligada antes: senão a entrada fica em duas listas.

### Emulador (fatia 1)
- **O mundo:** as 8 primeiras conexões do vetor `Connections` de verdade, com os campos sorteados (a tabela começa como o login a deixa); 6 criaturas no emulador (o id, a posição e a cabeça da lista) e às vezes o jogador que não existe; a rodada, o `rand` (o mesmo `glibcrand` dos dois lados) e os IPs do `getpeername`.
- **O real e os stubs:** as funções de `connections.c` são as de verdade; `GetPlayer`, `GetCreature`, `ClearConnection`, `StartLogout`, `SendPing`, o semáforo e, no emulador, `getpeername` e `inet_ntoa` são stubs.
- **O que o teste compara:** o retorno, as chamadas, os erros, os prints, os campos e a tabela das conexões (os ponteiros como endereços) e a cabeça da lista de cada criatura.

## 1a. Fatia 2: o processamento e o login

Em [`process.go`](../../internal/network/domain/connection/process.go), pelo `connection.GameEnv` (se o jogo roda, o direito 70, o ping, a mensagem, o `Log`, o personagem e o que se faz com ele no login).

| Original | Go | O que faz |
|---|---|---|
| `Process()` | `Conn.Process` | no login (3), sem o jogo ou sem a conexão: `Disconnect`. No jogo (4, 5): o ping aos 30 e aos 60 segundos sem pacote; aos 900 sem ação, o aviso dos 15 minutos (modo `0x12`, menos com o direito 70); sem o jogo ou mais de 959 segundos sem ação (menos com o direito 70), o `Logout` com o flag; sem a conexão ou mais de 89 segundos sem pacote, o `Logout` sem ele. Saindo (6): sem o jogo, sem a conexão ou com o prazo vencido, `Disconnect` |
| `ProcessConnections()` | `Table.ProcessConnections` | `Process` de cada conexão que não está livre |
| `JoinGame(buf)` | `Conn.JoinGame` | a tabela esvaziada (sem desligar), o tipo(2) e a versão(2) do terminal (o tipo acima de 2 é o erro e falso), a janela padrão (8, 6, 18, 14) e o personagem(4). O que está no jogo: morrendo, o log "ist gerade am Sterben" e `DecreasePlayerPoolSlotSticky`; saindo e com `LogoutPossible` 0, o log "loggt gerade aus" e o mesmo; senão perde a conexão antiga (que sai), `DecrementIsOnlineOrder` e `TakeOver`. O que não está: `new TPlayer` (o que não carrega é apagado, e falso). O nome e os dois relógios; verdadeiro. O erro de leitura é o erro "Fehler beim Auslesen des Puffers" e falso |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| A conexão antiga perde o personagem (`CharacterID` 0) antes do `Logout` dela, que então não o tira do jogo | `JoinGame` |
| O pacote cortado no personagem deixa o `CharacterID` que estava | `JoinGame` |

### Emulador (fatia 2)
- **O mundo:** o da fatia 1, com os personagens no emulador (o nome, se estão morrendo ou saindo e a conexão deles), o jogo rodando ou não, o direito 70, `LogoutPossible`, os relógios nas fronteiras (29–31, 59–61, 88–91, 899–901 e 958–961 segundos) e o estado e a conexão sorteados; o pacote de entrada num `TReadBuffer` de verdade (às vezes cortado; os tipos 0 a 3 e 0xffff).
- **O real e os stubs:** as funções de `connections.c` são as de verdade; `GameRunning`, `CheckRight`, `SendMessage`, `LogoutPossible`, `DecreasePlayerPoolSlotSticky`, `DecrementIsOnlineOrder`, `TakeOver`, o construtor de `TPlayer` (que grava a vtable de verdade, o nome e o erro de carga) e o destrutor virtual são stubs.
- **O que o teste compara:** o retorno, as chamadas, os erros, os logs e a memória das conexões e das criaturas.

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CN-1 | **O ciclo de vida, as consultas e as criaturas conhecidas:** 4 mundos com 2.000 operações (8.000), em 2 pedaços, com a tabela às vezes cheia. Cobertura: 100% de `conn.go`, `known.go` e `table.go` menos o slot não livre de `NewKnownCreature` (excluído pela pré-condição) e o vetor sem conexão livre | L2 | pass |
| Mutação (fatia 1) | 23 mutantes (os comandos que não contam como ação, a janela do ping e os 100 segundos, o socket, o `ClosingIsDelayed`, o `rand`, a morte, o `StartLogout`, o atraso, o `Close` do estado 2, o `unchain` do `Disconnect`, o SIGHUP, os andares, o deslocamento, a largura, o `update`, a entrada livre, a segunda visibilidade, o desligamento da substituída, a cabeça da lista, o `unchain` do `Clear`, a entrada desligada, o iterador), no modo completo. **21 de 23 detectados**; os 2 que sobram são equivalentes: o `Clear(false)` só com a tabela vazia (a pré-condição) e a conexão 1.099, que nunca fica ocupada. O gerador ganhou os campos em volta do personagem, a borda da janela e o ping na fronteira dos 80 segundos | L2 | pass |
| CN-2 | **O processamento e o login:** 4 mundos com 1.500 operações (6.000), em 2 pedaços. Cobertura de `process.go`: 100% | L2 | pass |
| Mutação (fatia 2) | 20 mutantes de `process.go` (a conexão no login, os pings, o direito do aviso, os minutos, os 959 segundos, o flag do logout, a conexão caída, os 89 segundos, o prazo, a tabela, o terminal, a janela, morrendo, saindo, a conexão antiga, `DecrementIsOnlineOrder`, `TakeOver`, o nome, os relógios), no modo completo. **18 de 20 detectados**; os 2 que sobram são equivalentes: a tabela do login já chega vazia e com a dona (a pré-condição) e o tipo do terminal, lido sem sinal, nunca é negativo | L2 | pass |
