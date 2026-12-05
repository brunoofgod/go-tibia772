# Módulo original: `query.c` (o cliente do QueryManager)

- **Status da spec:** em andamento. O QueryManager é o servidor do banco (as contas, os personagens, as casas, as punições, as estatísticas); o jogo fala com ele por TCP, com um pool de conexões. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. A conexão e o pool** | `SetQueryManagerLoginData`, o construtor e o destrutor, `connect`, `disconnect`, `write`, `read`, `prepareQuery`, os `send*` e os `get*`, `executeQuery`, o pool e `TQueryManagerPoolConnection` | **feita** (2026-12-05) |
| 2. O login e o admin | `checkAccountPassword`, `loginAdmin`, `loadWorldConfig`, `loginGame`, `logoutGame` | a fazer |
| 3. As punições, os amigos e os online | `setNotation` … `loadPlayers` | a fazer |
| 4. As casas e os leilões | `finishAuctions` … `insertHouses`, os personagens mantidos, apagados e escondidos | a fazer |
| 5. As estatísticas e os pagamentos | `createHighscores` … `cancelPaymentNew` | a fazer |

- **Destino Go:** [`internal/session/interfaces/querymanager`](../../internal/session/interfaces/querymanager/connection.go): a `Connection` (o buffer da consulta e da resposta, o socket e `QueryOk`), a `Config` (os QueryManagers, o tipo da aplicação e `LoginData`), o `Pool` e o `PoolConnection`. As chamadas do sistema operacional são o `querymanager.OS`; os semáforos do pool, o `querymanager.Semaphore`.
- **Prova:** [`test/differential/query_test.go`](../../test/differential/query_test.go) (fatia 1).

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

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| QM-1 | **A conexão e o pool:** 6 mundos com 4.000 operações e 12 pools com 300 operações. Cobertura: 100% | L2 | pass |
| Mutação (fatia 1) | 17 de 20 detectadas (1 não compilou); as 3 restantes são fronteiras não alcançadas: `LoginData` de exatamente 30 bytes (coberta depois pelo gerador), a consulta de exatamente 0xfffe bytes e a resposta de um byte a mais que o buffer | L2 | pass |
