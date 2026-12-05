# Módulo original: `query.c` (o cliente do QueryManager)

- **Status da spec:** completa (2026-12-05): as 5 fatias feitas e verificadas. O QueryManager é o servidor do banco (as contas, os personagens, as casas, as punições, as estatísticas); o jogo fala com ele por TCP, com um pool de conexões. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. A conexão e o pool** | `SetQueryManagerLoginData`, o construtor e o destrutor, `connect`, `disconnect`, `write`, `read`, `prepareQuery`, os `send*` e os `get*`, `executeQuery`, o pool e `TQueryManagerPoolConnection` | **feita** (2026-12-05) |
| **2. O login e o admin** | `checkAccountPassword`, `loginAdmin`, `loadWorldConfig`, `loginGame`, `logoutGame` | **feita** (2026-12-05) |
| **3. As punições, os amigos e os online** | `setNotation` … `loadPlayers` | **feita** (2026-12-05) |
| **4. As casas e os leilões** | `finishAuctions` … `insertHouses`, os personagens mantidos, apagados e escondidos | **feita** (2026-12-05) |
| **5. As estatísticas e os pagamentos** | `createHighscores` … `cancelPaymentNew` | **feita** (2026-12-05) |

- **Destino Go:** [`internal/session/interfaces/querymanager`](../../internal/session/interfaces/querymanager/connection.go): a `Connection` (o buffer da consulta e da resposta, o socket e `QueryOk`), a `Config` (os QueryManagers, o tipo da aplicação e `LoginData`), o `Pool` e o `PoolConnection`. As chamadas do sistema operacional são o `querymanager.OS`; os semáforos do pool, o `querymanager.Semaphore`.
- **Prova:** [`test/differential/query_test.go`](../../test/differential/query_test.go) (fatia 1), [`query2_test.go`](../../test/differential/query2_test.go) (fatia 2), [`query3_test.go`](../../test/differential/query3_test.go) (fatia 3), [`query4_test.go`](../../test/differential/query4_test.go) (fatia 4) e [`query5_test.go`](../../test/differential/query5_test.go) (fatia 5).

## 1. Fatia 1

### O protocolo
A consulta: o tamanho (2 bytes; acima de 0xfffe, 0xffff e 4 bytes), o comando (1 byte) e os campos (os bytes, os uint16 e uint32 little-endian, os textos com o tamanho). A resposta: o tamanho (do mesmo jeito), o resultado (0 ok; 3 erro) e os campos. O login da aplicação é a consulta 0 com o tipo da aplicação, a senha do QueryManager e, no jogo (tipo 1), `LoginData`.

| Original | Go | O que faz |
|---|---|---|
| `SetQueryManagerLoginData(tipo, dado)` | `Config.SetLoginData` | o tipo da aplicação e o dado do login (strncpy de 30; NULL é vazio) |
| `TQueryManagerConnection(tamanho)` | `NewConnection` | o buffer de pelo menos 16 KiB, o socket -1, `QueryOk` falso e `connect` |
| `~TQueryManagerConnection()`, `disconnect()` | `Connection.Close`, `Connection.Disconnect` | fecha o socket (o erro do close) |
| `connect()` | `Connection.Connect` | os QueryManagers em ordem: o endereço (o IP ou o nome resolvido), o socket, a conexão e o login (30 s, sem retry); o que falha vai ao próximo; nenhum: "Kein Query-Manager verfügbar." |
| `write(buf, n)`, `read(buf, n, timeout)` | `Connection.write`, `Connection.read` | a escrita (EAGAIN espera até 50 vezes) e a leitura (o poll de timeout segundos antes de cada pedaço: -2 sem resposta; EINTR repete; EAGAIN no meio espera até 50 vezes) |
| `prepareQuery`, `send*`, `get*` | `Connection.PrepareQuery`, `Send*`, `Get*` | a consulta (o que não cabe é o erro e `QueryOk` falso) e a resposta (o que falta é o erro e 0, o texto vazio ou os bytes como estavam) |
| `executeQuery(timeout, retry)` | `Connection.ExecuteQuery` | o tamanho da consulta (grande demais: "Puffer zu klein"); a consulta ruim: "Fehler beim Zusammenbauen"; sem socket, reconecta só com retry (guardando a consulta); a primeira falha do envio ou da resposta desconecta e tenta de novo; o timeout da resposta, o tamanho inválido e os dados que não chegam desconectam; o resultado 3 é o erro "Anfrage fehlgeschlagen" |
| `TQueryManagerConnectionPool(n)`, `init`, `exit`, `getConnection`, `releaseConnection` | `NewPool`, `Pool.*` | as n conexões (n inválido: o erro e 1); a que não conecta é o erro e "cannot connect to query manager"; a primeira livre; a devolução |
| `TQueryManagerPoolConnection(pool)`, `~TQueryManagerPoolConnection()` | `Borrow`, `PoolConnection.Release` | a conexão emprestada pelo tempo de uma operação (o pool NULL é o erro) |

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| O strncpy de 30 bytes não termina `LoginData` de 30 ou mais bytes | `SetLoginData` |
| O IP 255.255.255.255 é tratado como nome (o `inet_addr` devolve -1) | `Connect` |
| O erro de `getFlag` diz "getByte" | `GetFlag` |
| `sendFlag` não captura o erro (ele escapa) | `SendFlag` |
| Sem conexão livre, o semáforo das livres continua baixado | `GetConnection` |
| `releaseConnection` não usa o semáforo da lista | `ReleaseConnection` |
| O tamanho da resposta em 4 bytes acima de 2^31 é negativo: passa da verificação e a leitura de nada é o erro "Fehler beim Auslesen" | `ExecuteQuery` |

### Emulador (fatia 1)
- **O socket:** o modelo da fatia 2 de `communication.c` mais `connect` (`ConnectRet`), `gethostbyname_r` (`Hosts`) e o `poll` em sequência (`PollSeq`). O construtor e o destrutor de verdade voltam no lugar do QueryManager falso do emulador (`Restore`).
- **O mundo:** 1 a 3 QueryManagers sintéticos (IPs, um nome que resolve, um que não, 255.255.255.255; as portas; as senhas sintéticas), o tipo da aplicação e `LoginData`; as respostas (os resultados 0 a 3, o tamanho em 4 bytes, os tamanhos inválidos, negativos e cortados); as falhas da escrita, da leitura, do poll, da conexão e do close; as consultas grandes (no limite do buffer).
- **O que o teste compara:** o retorno (ou a exceção), as chamadas (o socket, a conexão, as escritas, os fechamentos, as esperas, a resolução), os erros, os prints, os campos da conexão (o tamanho do buffer, a leitura, a escrita, o socket, `QueryOk`) e o começo do buffer; no pool, as livres e o socket de cada conexão.

## 1a. Fatia 2: o login

Em [`login.go`](../../internal/session/interfaces/querymanager/login.go). Cada consulta é o comando, os campos, `executeQuery` (com retry) e a leitura da resposta pelo resultado: 0 os campos; 1 o motivo da recusa (fora da faixa: o erro "Ungültiger Fehlercode" e -1); o resto, -1.

| Original | Go | Comando | O que faz |
|---|---|---|---|
| `checkAccountPassword(conta, senha, IP)` | `Connection.CheckAccountPassword` | 10 | 0 ou os motivos 1 a 4 |
| `loginAdmin(conta, flag, &n, nomes, hosts, IPs, portas, &x)` | `Connection.LoginAdmin` | 12 | os n mundos (o nome, o host, o IP de 4 bytes e a porta) e um número no fim; a recusa 1 |
| `loadWorldConfig(...)` | `Connection.LoadWorldConfig` | 53 | o tipo, a hora do reinício (o byte ×60), o IP (4 bytes), a porta, `MaxPlayers`, `PremiumPlayerBuffer`, `MaxNewbies` e `PremiumNewbieBuffer` |
| `loginGame(conta, nome, senha, IP, privado, 0, gm, ...)` | `Connection.LoginGame` | 20 (120 s) | o personagem, o nome (por cima do do chamador), o sexo, a guilda, o posto, o título, os amigos (até 100; mais é o erro, e os outros são lidos e descartados), os direitos (os nomes viram os bits: 82 do jogo, os do site ignorados, o desconhecido é o erro "Unbekanntes Recht") e se a conta premium acabou de ser ativada; as recusas 1 a 15 |
| `logoutGame(id, nível, vocação, cidade, login, tempo)` | `Connection.LogoutGame` | 21 (120 s) | 0 ok, -1 a falha |

### Quirks preservados (fatia 2)
| Quirk | Onde |
|---|---|
| O nome do chamador é trocado pelo que o QueryManager devolve | `LoginGame` |
| Os direitos lidos são somados aos que já estavam (o chamador zera) | `LoginGame` |
| Os nomes dos direitos são comparados com as maiúsculas exatas | `LoginGame` |
| `loginAdmin` escreve quantos mundos vierem (até 255), sem o tamanho das saídas | `LoginAdmin` |

### Emulador (fatia 2)
- **O mundo:** a conexão da fatia 1 (com o login da aplicação); as respostas de cada consulta com os campos sintéticos (os nomes, os mundos, os amigos até 103, os direitos conhecidos, ignorados, desconhecidos e em minúsculas), às vezes recusadas (os motivos dentro e fora da faixa), com outro resultado, cortadas ou com o tamanho de um texto mentindo; às vezes a conexão cai e reconecta.
- **O que o teste compara:** o retorno, o que a consulta mandou (as escritas), os erros e as saídas (zeradas antes dos dois lados).

## 1b. Fatia 3: as punições, os amigos e os online

Em [`records.go`](../../internal/session/interfaces/querymanager/records.go). Ao contrário das da fatia 2, estas consultas dizem a falha: "<consulta>: Anfrage fehlgeschlagen." e -1.

| Original | Go | Comando (timeout) | O que faz |
|---|---|---|---|
| `setNotation(id, gm, motivo, ação, comentário, &n)` | `Connection.SetNotation` | 26 (30 s) | o número da anotação; as recusas 1 e 2 |
| `setNamelock(id, ...)` | `Connection.SetNamelock` | 23 (30 s) | as recusas 1 a 4 |
| `banishAccount(id, ..., &final, &dias, &n)` | `Connection.BanishAccount` | 25 (30 s) | o pedido do aviso final; o número, os dias (0xff: -1) e se foi o aviso final; as recusas 1 a 3 |
| `reportStatement(id, motivo, comentário, gm, quem, fala, n, horas, personagens, canais, nomes, textos)` | `Connection.ReportStatement` | 27 (180 s) | as falas de hora diferente de 0; as recusas 1 e 2 |
| `banishIPAddress(id, ...)` | `Connection.BanishIPAddress` | 28 (30 s) | as recusas 1 e 2 |
| `logCharacterDeath(id, nível, assassino, nome, injusta, hora)` | `Connection.LogCharacterDeath` | 29 (90 s) | |
| `addBuddy`, `removeBuddy` | idem | 30, 31 (90 s) | |
| `decrementIsOnline(id)` | `Connection.DecrementIsOnline` | 32 (30 s) | |
| `clearIsOnline(&n)` | `Connection.ClearIsOnline` | 46 (120 s) | quantos estavam online |
| `createPlayerlist(n, nomes, níveis, vocações, &recorde)` | `Connection.CreatePlayerlist` | 47 (240 s) | n < 0 manda 0xffff; se é o recorde |
| `logKilledCreatures(n, nomes, mortas, matadores)` | `Connection.LogKilledCreatures` | 48 (240 s) | |
| `loadPlayers(id, &n, nomes, ids)` | `Connection.LoadPlayers` | 50 (900 s) | os n personagens a partir do id |

### Quirks preservados (fatia 3)
| Quirk | Onde |
|---|---|
| O número das falas mandado é o total menos as de hora 0 do começo; as de hora 0 depois da primeira não são mandadas mas contam | `ReportStatement` |
| Os dias 0xff são "para sempre" (-1) | `BanishAccount` |
| `loadPlayers` escreve quantos personagens vierem, sem o tamanho das saídas | `LoadPlayers` |

### Emulador (fatia 3)
- **O mundo:** o da fatia 2, com as respostas de cada consulta (as recusas dentro e fora da faixa, as falhas, os campos cortados); as falas com horas 0 no começo e no meio; a lista vazia e com n negativo. `loadPlayers` de verdade volta no lugar do falso do emulador; a resposta dele vem sozinha no socket (outra daria um n qualquer, e o original escreveria além das saídas).
- **O que o teste compara:** o retorno, o que a consulta mandou, os erros e as saídas.

## 1c. Fatia 4: as casas, os leilões e os personagens

Em [`houses.go`](../../internal/session/interfaces/querymanager/houses.go). As listas que vêm conferem o tamanho das saídas: n entra com quanto cabe e sai com quantos vieram; mais do que cabe é o erro "zu viele ... (%d>%d)" e -1 (com n já trocado).

| Original | Go | Comando (timeout) | O que faz |
|---|---|---|---|
| `finishAuctions`, `transferHouses`, `getHouseOwners` | `Connection.*` | 33, 35, 42 (60 s) | as casas, os personagens, os nomes e os preços (ou o prazo pago) |
| `evictFreeAccounts(&n, casas, donos)` | `Connection.EvictFreeAccounts` | 36 (60 s) | as casas e os donos despejados |
| `evictDeletedCharacters`, `getAuctions` | `Connection.*` | 37 (60 s), 43 (120 s) | as casas |
| `evictExGuildleaders(n, &m, casas, líderes)` | `Connection.EvictExGuildleaders` | 38 (60 s) | manda as casas de guilda e os donos; as despejadas voltam no vetor das casas (sem conferir o tamanho) |
| `excludeFromAuctions(id, banido)`, `cancelHouseTransfer`, `insertHouseOwner`, `updateHouseOwner`, `deleteHouseOwner`, `startAuction` | `Connection.*` | 51, 52, 39, 40, 41, 44 (30 s) | |
| `insertHouses(n, ...)` | `Connection.InsertHouses` | 45 (60 s) | as casas do mapa: o id, o nome, o aluguel, a descrição, o tamanho, a posição (x e y como uint16, z como byte), a cidade e se é de guilda |
| `getKeptCharacters`, `getDeletedCharacters`, `getHiddenCharacters` | `Connection.*` | 200 (1800 s), 201 (900 s), 203 (120 s) | os personagens a partir do id (sem conferir o tamanho) |
| `deleteOldCharacter(id)` | `Connection.DeleteOldCharacter` | 202 (30 s) | |

## 1d. Fatia 5: as estatísticas, os mundos e os pagamentos

Em [`stats.go`](../../internal/session/interfaces/querymanager/stats.go).

| Original | Go | Comando (timeout) | O que faz |
|---|---|---|---|
| `createHighscores(n, ids, experiências, 9 níveis)` | `Connection.CreateHighscores` | 204 (120 s) | os recordes (os 9 níveis como uint16) |
| `createCensus`, `createKillStatistics` | `Connection.*` | 205 (600 s), 206 (300 s) | |
| `getPlayersOnline(&n, mundos, quantos)`, `getWorlds(&n, mundos)` | `Connection.*` | 207, 208 (120 s) | os mundos (até 255; sem conferir o tamanho) |
| `getServerLoad(mundo, tipo, carga)` | `Connection.GetServerLoad` | 209 (360 s) | os 600 pontos da carga (0xffff: -1) |
| `insertPaymentDataOld`, `insertPaymentDataNew` | `Connection.*` | 210, 213 (360 s) | o pagamento (os 12 textos, o valor, a moeda e um número ou um texto no fim); o número dele; a recusa 1 |
| `addPaymentOld`, `addPaymentNew` | `Connection.*` | 211, 214 (360 s) | o crédito: o resultado (no novo, o 5 traz o texto do erro); as recusas 1 e 2 (antigo), 1 a 3 (novo) |
| `cancelPaymentOld`, `cancelPaymentNew` | `Connection.*` | 212, 215 (360 s) | o cancelamento: os flags e a mensagem; as recusas 1 e 2 (antigo), 1 (novo) |

### Quirks preservados (fatias 4 e 5)
| Quirk | Onde |
|---|---|
| A falha diz "getKeptCharacters" | `GetDeletedCharacters` |
| As despejadas voltam no vetor das casas mandadas | `EvictExGuildleaders` |
| O código inválido mostra o que sobrou na pilha: o timeout (360); se o byte do código não chegou, o ponteiro do texto da exceção (um endereço; o teste o normaliza) | `CancelPaymentOld`, `CancelPaymentNew` |

### Emulador (fatias 4 e 5)
- **O mundo:** o da fatia 2; as listas no tamanho das saídas, menores e maiores; as que não conferem o tamanho recebem só a resposta delas (outra daria um n qualquer). As funções de verdade das casas voltam no lugar das do QueryManager falso do emulador. Os pagamentos são sintéticos.

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| QM-1 | **A conexão e o pool:** 6 mundos com 4.000 operações e 12 pools com 300 operações. Cobertura: 100% | L2 | pass |
| Mutação (fatia 1) | 17 de 20 detectadas (1 não compilou); as 3 restantes são fronteiras não alcançadas: `LoginData` de exatamente 30 bytes (coberta depois pelo gerador), a consulta de exatamente 0xfffe bytes e a resposta de um byte a mais que o buffer | L2 | pass |
| QM-2 | **O login:** 6 mundos com 1.500 consultas (9.000). Cobertura de `login.go`: 100% | L2 | pass |
| Mutação (fatia 2) | 20 de 21 detectadas; a restante é o timeout do `loginGame` (120 em vez de 30 s), que o modelo do `poll` não registra | L2 | pass |
| QM-3 | **As punições, os amigos e os online:** 6 mundos com 1.500 consultas (9.000). Cobertura de `records.go`: 100% | L2 | pass |
| Mutação (fatia 3) | 21 de 21 detectadas | L2 | pass |
| QM-4 | **As casas, os leilões e os personagens:** 6 mundos com 1.500 consultas (9.000). Cobertura de `houses.go`: 100% | L2 | pass |
| QM-5 | **As estatísticas, os mundos e os pagamentos:** 6 mundos com 1.500 consultas (9.000). Cobertura de `stats.go`: 100% | L2 | pass |
| Mutação (fatias 4 e 5) | 18 de 19 detectadas; a restante (a carga 0xfffe) foi coberta depois pelo gerador | L2 | pass |
