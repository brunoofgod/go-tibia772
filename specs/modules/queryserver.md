# QueryManager embutido — contrato dos comandos

> Fatias R3a a R3c da [07-runtime](../07-runtime.md#53a-o-querymanager-e-o-login-server-embutidos-adr-009). Decisão: [ADR-009](../decisions/ADR-009-querymanager-e-login-embutidos.md).

## 1. Responsabilidade
O lado **servidor** do protocolo que o `query.c` verificado fala (`session/interfaces/querymanager`): recebe a consulta, executa sobre o banco de contas (`session/infrastructure/accountdb`) e responde no formato que o cliente lê. Não há binário original deste lado, então não há L2. A forma dos bytes é fixada pelo cliente verificado. A semântica de cada comando vem de três fontes:
- o que o jogo faz com a resposta;
- os textos e os comentários do `query.c` e do `communication.c`;
- onde faltar, a referência da comunidade, que serve só de referência ([ADR-009](../decisions/ADR-009-querymanager-e-login-embutidos.md)).

As escolhas sem fonte ficam marcadas como **[escolha]**.

## 2. Transporte
| Campo | Formato |
|---|---|
| inteiros | little-endian: byte, word (16), quad (32) |
| texto | word com o tamanho e os bytes, Latin-1, sem NUL |
| pedido | `word tamanho` (ou `0xffff` e `quad tamanho` acima de 0xfffe), `byte comando`, os campos |
| resposta | `word tamanho` (ou `0xffff` e `quad`), `byte resultado`, os campos |
| resultado | `0` ok, `1` recusado (o byte seguinte é o motivo), `2` **[escolha]** não usado, `3` erro (o cliente registra "Anfrage fehlgeschlagen" e devolve -1) |

A primeira mensagem de cada conexão é a **autenticação**:
- **pedido:** `byte 0` (o "comando" 0), `byte tipo da aplicação` (1 é o jogo), `string senha` e, no jogo, `string LoginData` (o nome do mundo).
- **resposta ok:** `0`, sem campos.
- **recusa:** senha errada ou mundo desconhecido; o cliente tenta o próximo QueryManager. Com o transporte local, a senha é a do `.tibia` (`QueryManager = {(...)}`).

Os nomes de personagem têm até 29 bytes (o cliente lê com `max = 30`).

## 3. Comandos do jogo
"→" é o pedido; "←" é a resposta no resultado 0.

| Cód. | Comando | → | ← | Recusas (resultado 1) | Efeito no banco |
|---:|---|---|---|---|---|
| 10 | CheckAccountPassword | quad conta, string senha, string IP | — | 1 conta não existe ou apagada; 2 senha errada; 3 conta bloqueada por tentativas; 4 IP bloqueado **[escolha]** (o jogo não usa este comando; é das ferramentas) | conta as tentativas erradas (como no 20) |
| 12 | LoginAdmin | quad conta, byte flag | byte n, n × (string nome, string host, 4 bytes IP, word porta), word último | 1 a conta não tem direito de admin | — |
| 20 | LoginGame | quad conta, string nome, string senha, string IP, byte mundo privado, byte zero, byte cliente de gamemaster | quad id, string nome (como no banco), byte sexo (1 homem, 2 mulher), string guilda, string posto, string título, byte n amigos, n × (quad id, string nome), byte n direitos, n × string direito, byte premium ativado agora | ver a seção 4 | marca o personagem online (`is_online`); guarda o IP e a hora |
| 21 | LogoutGame | quad id, word nível, string vocação, string cidade, quad hora do login, word pontos de tutor | — | — | grava nível, vocação, cidade e último login; desmarca online; **[escolha]** os pontos de tutor não são guardados |
| 23 | SetNamelock | quad gamemaster, punição¹ | — | 1 o nome não existe; 2 o nome "já foi aprovado" (**[escolha]**: o alvo é imune, `NO_BANISHMENT`); 3 já está denunciado (o jogo segue) | registra o namelock |
| 25 | BanishAccount | quad gamemaster, punição¹, byte aviso final pedido | quad número, byte dias (0xff para sempre), byte foi aviso final | 1 o nome não existe; 2 o alvo é deus ou gamemaster (`NO_BANISHMENT`); 3 já banido (o jogo segue e derruba o jogador) | registra o banimento; os dias vêm da escala **[escolha]** (`punishment.NextBanishment`): o 1º tem 7 dias, o 2º tem 30 com aviso final, e depois de um aviso final é para sempre; pedir o aviso final dá 30 dias com aviso |
| 26 | SetNotation | quad gamemaster, punição¹ | quad número | 1 o nome não existe; 2 o alvo é deus ou gamemaster | registra a anotação; **[escolha]** a 5ª anotação vira banimento |
| 27 | ReportStatement | quad gamemaster, string nome do denunciado, string motivo, string comentário, quad número da punição aplicada junto, quad a fala denunciada, word n, n × (quad número da fala, quad hora, quad personagem, string canal, string texto); as falas de número 0 não vêm, mas o n as conta | — | 1 o nome não existe; 2 a fala já foi denunciada | guarda a denúncia e o contexto |
| 28 | BanishIPAddress | quad gamemaster, punição¹ | — | 1 o nome não existe; 2 o alvo é deus ou gamemaster | bane o IP mandado (sem ele, o último do personagem) |
| 29 | LogCharacterDeath | quad id, word nível, quad assassino (0 se não é jogador), string nome do assassino, byte injusta, quad hora | — | — | guarda a morte |
| 30 | AddBuddy | quad conta, quad id do amigo | — | — | põe o amigo na lista da **conta** |
| 31 | RemoveBuddy | quad conta, quad id do amigo | — | — | tira |
| 32 | DecrementIsOnline | quad id | — | — | desmarca online (o login que não terminou) |
| 33 | FinishAuctions | — | word n, n × (word casa, quad id, string nome, quad lance) | — | encerra os leilões vencidos e devolve os vencedores |
| 35 | TransferHouses | — | word n, n × (word casa, quad novo dono, string nome, quad preço) | — | aplica as transferências pendentes |
| 36 | EvictFreeAccounts | — | word n, n × (word casa, quad dono) | — | as casas de donos sem premium |
| 37 | EvictDeletedCharacters | — | word n, n × word casa | — | as casas de donos apagados |
| 38 | EvictExGuildleaders | word n, n × (word casa, quad líder) | word m, m × word casa | — | das casas de guilda mandadas, as cujo dono não lidera mais uma guilda |
| 39 | InsertHouseOwner | word casa, quad dono, quad pago até | — | — | põe o dono |
| 40 | UpdateHouseOwner | idem | — | — | troca o dono |
| 41 | DeleteHouseOwner | word casa | — | — | tira o dono |
| 42 | GetHouseOwners | — | word n, n × (word casa, quad dono, string nome, quad pago até) | — | — |
| 43 | GetAuctions | — | word n, n × word casa | — | as casas em leilão |
| 44 | StartAuction | word casa | — | — | abre o leilão (sem lances: **[escolha]** fica aberto 7 dias) |
| 45 | InsertHouses | word n, n × (word id, string nome, quad aluguel, string descrição, word tamanho, word x, word y, byte z, string cidade, byte guilda) | — | — | substitui as casas do mundo |
| 46 | ClearIsOnline | — | word quantos estavam | — | zera os online do mundo (o boot) |
| 47 | CreatePlayerlist | word n (0xffff: sem lista), n × (string nome, word nível, string vocação) | byte é recorde | — | guarda a lista e o recorde do mundo |
| 48 | LogKilledCreatures | word n, n × (string raça, quad mortas, quad mataram) | — | — | soma as estatísticas |
| 50 | LoadPlayers | quad a partir do id | quad n, n × (string nome, quad id) | — | até 10.000 personagens do mundo com id ≥ o pedido, em ordem de id |
| 51 | ExcludeFromAuctions | quad id, byte por banimento | — | — | tira os lances do personagem |
| 52 | CancelHouseTransfer | word casa | — | — | cancela a transferência pendente |
| 53 | LoadWorldConfig | — | byte tipo, byte hora do reboot (horas), 4 bytes IP, word porta, word máximo de jogadores, word reserva premium, word máximo de novatos, word reserva premium de novatos | — | — |

¹ **punição** = string nome do punido, string IP dele, string texto do motivo, string comentário. O `quad` antes é o personagem do **gamemaster** que pune.

A forma vem do mangling do `query.c` (`setNotation(ulong, char*, char*, char*, char*, ulong&)`) e do `ProcessPunishmentOrder` do `writer.c`, que chama com `(GamemasterID, Name, IP, motivo, Comment)` e mostra o texto de cada recusa. A primeira versão deste contrato (R3b) tinha lido os campos como gamemaster, motivo, ação e comentário; a correção veio na R4b, ao ligar o writer. O cliente verificado não mudou, só os nomes dos campos dele.

## 4. Os motivos do LoginGame (resultado 1)
O texto mostrado ao cliente é o do `communication.c` verificado (`loginFailures`). A ordem das conferências é uma **[escolha]** e segue a do QueryManager da comunidade.

| Ordem | Condição | Motivo |
|---:|---|---|
| 1 | o personagem não existe | 1 |
| 2 | o personagem foi apagado | 2 |
| 3 | o personagem é de outro mundo | 3 |
| 4 | a conta do pedido não é a dona do personagem | 15 ("corrupt data") |
| 5 | a conta foi apagada | 8 |
| 6 | o IP está bloqueado por tentativas (10 erradas em 30 min, bloqueio de 30 min) | 9 |
| 7 | a conta está bloqueada por tentativas (5 erradas seguidas, bloqueio de 5 min) | 7 |
| 8 | a senha está errada (conta a tentativa na conta e no IP) | 6 |
| 9 | a conta está banida (e o banimento não venceu) | 10 |
| 10 | o personagem tem namelock | 11 |
| 11 | o IP está banido | 12 |
| 12 | o cliente é de gamemaster e a conta não tem o direito | 14 |
| 13 | o mundo é privado e o personagem não foi convidado (direito `INVITED`) | 4 |
| 14 | outro personagem da conta está online e a conta não tem `ALLOW_MULTICLIENT` | 13 |

O motivo 5 não aparece no jogo e não é usado.

## 5. Comandos de administração (200 a 215)
Esses comandos (`GetKeptCharacters`, `GetDeletedCharacters`, `DeleteOldCharacter`, `GetHiddenCharacters`, `CreateHighscores`, `CreateCensus`, `CreateKillStatistics`, `GetPlayersOnline`, `GetWorlds`, `GetServerLoad` e os seis de pagamento) são das ferramentas e do site, não do loop do jogo. Na R3b eles respondem:
- as listas: 0 itens;
- `CreateHighscores`, `CreateCensus` e `CreateKillStatistics`: ok sem efeito;
- `GetWorlds` e `GetPlayersOnline`: o mundo único;
- `GetServerLoad`: 600 × `0xffff`;
- os pagamentos: recusa 1.

Eles ganham comportamento quando houver uma ferramenta que os use.

## 6. O banco (`accountdb`, R3a)
SQLite em Go puro (`modernc.org/sqlite`), num arquivo só (`/save/accounts.db` no Docker), com migrações numeradas em `schema_version`. Senhas com bcrypt.

| Tabela | Conteúdo |
|---|---|
| `worlds` | o mundo: nome, tipo, hora do reboot, IP, porta, limites e o recorde de online |
| `accounts` | número, hash da senha, premium até, apagada, tentativas erradas e bloqueio |
| `account_rights`, `character_rights` | os direitos (os nomes do `query.c`) |
| `characters` | id, conta, nome (único, sem caixa), mundo, sexo, guilda, posto, título, nível, vocação, cidade, último login e IP, tempo online, online, apagado, escondido, mantido, namelock |
| `buddies` | conta e amigo |
| `deaths` | as mortes |
| `punishments` | anotações, namelocks, banimentos de conta e de IP: tipo, alvo, gamemaster, motivo, ação, comentário, hora, até, aviso final |
| `ip_failures` | as tentativas erradas por IP |
| `statements`, `statement_lines` | as denúncias e o contexto |
| `houses`, `house_owners`, `house_auctions`, `house_transfers` | as casas do mundo, os donos, os leilões e as transferências |
| `kill_statistics` | as mortes por raça |
| `online_list` | a última lista de quem está online |

## 6a. Escolhas da R3b
- **Direitos internos:** a conta de gamemaster é marcada com `CREATECHAR_GAMEMASTER`, o convite do mundo privado com `INVITED` e o multiclient com `ALLOW_MULTICLIENT`. Os três são ignorados pelo jogo, que não os mostra ao cliente.
- **`PREMIUM_ACCOUNT`:** é somado aos direitos enquanto a conta tem premium. O byte "premium ativado agora" vai sempre 0.
- **Ex-líderes de guilda:** o banco não guarda os postos das guildas, então quem não lidera mais é quem não tem guilda, foi apagado ou não existe.
- **`EvictFreeAccounts`:** um dono que não existe não entra (o `EvictDeletedCharacters` o pega).
- **`AddBuddy`:** com um amigo inexistente, responde ok e não grava.
- **Comandos de administração:** respondem como na seção 5. O `LoginAdmin` recusa (1).

## 7. Plano
| Fatia | Entrega |
|---|---|
| R3a | este contrato; `session/domain/account` e `session/domain/punishment` (os tipos e as regras puras: a escala dos banimentos, o bloqueio por tentativas, o premium); `session/application/port.AccountStore`; `session/infrastructure/accountdb` com as migrações e testes sobre SQLite em memória |
| R3b (**feito**) | os casos de uso (`session/application/accounts.Service`), o codec servidor (`session/interfaces/querymanager/server`) e os transportes (`qmclient.Local`, `qmclient.TCP`); a ida e volta dos comandos contra o cliente verificado (`qmclient/roundtrip_test.go`), sem nenhum erro registrado pelo cliente |
| R3c (**feito**) | o login server e `gameserver account ...` |

## 8. O login server (R3c)
**Pedido** (sem o tamanho):
- `byte 0x01`, `word sistema`, `word versão`, 12 bytes (as assinaturas dos arquivos do cliente) e o bloco RSA de 128 bytes.
- O bloco RSA, decifrado com a chave do jogo, traz `byte 0`, `16 bytes de chave XTEA`, `quad conta` e `string senha`.
- O bloco que não começa com 0 fecha a conexão sem resposta: sem a chave, não há como cifrar.

**Resposta:** cifrada com XTEA no enquadramento do `WriteToSocket` do jogo. O conteúdo é `0x14 string "número
MOTD"`, depois `0x64 byte n`, n × (`string nome`, `string mundo`, `4 bytes IP`, `word porta`), e por fim `word dias de premium` (`0xffff` com o premium grátis). Ou, na recusa, `0x0a string mensagem`.

**Conferências e mensagens:**

| Ordem | Condição | Mensagem |
|---:|---|---|
| 1 | versão diferente de 772 | `Only clients with protocol 7.72 allowed!` |
| 2 | conta inexistente ou apagada | `Accountnumber or password is not correct.` |
| 3 | IP bloqueado | a mensagem do jogo (communication.c) |
| 4 | conta bloqueada por tentativas | a mensagem do jogo |
| 5 | senha errada (conta a tentativa, como no `LoginGame`) | `Accountnumber or password is not correct.` |
| 6 | conta banida | `Your account is banished.` |

**A lista:** os personagens ficam em ordem de nome, sem os apagados e sem os de mundo inexistente, até 255.

**Status:** `0xff 0xff "info"` devolve o XML `tsqp` das listas de servidores, sem cifra.

**Comando de contas:** `gameserver account world|create|passwd|addchar|rights|list -db save/accounts.db ...`. A senha pode vir pela entrada (`-password-stdin`), para não ficar no histórico do shell.
