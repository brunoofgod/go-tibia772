# 07 — Runtime: do código verificado ao servidor que roda

> Fase 5b do [roadmap](06-roadmap.md). Decisões base: [ADR-008](decisions/ADR-008-composicao-do-runtime.md) (a composição) e [ADR-009](decisions/ADR-009-querymanager-e-login-embutidos.md) (o QueryManager e o login server dentro do binário).

## 1. Problema
As 1.611 funções do `bin/game` estão portadas e verificadas (`tracking.csv` 100%). Mesmo assim, o binário Go ainda não sobe. Cada função portada recebe o resto do jogo por **portas** (interfaces `Env`, `OS`, `Socket`, `Sink`…), e hoje só os testes as implementam, com fakes e com o emulador.

Medido em 2026-12-05 com [`tools/gen_ports.py`](tools/gen_ports.py) (o inventário fica em [`inventory/ports.csv`](inventory/ports.csv)):

| Área | Interfaces | Métodos | O que falta |
|---|---:|---:|---|
| `game/domain/*` (criatura, jogador, monstro, NPC, moveuse, magia, skill, mundo) | 60 | 603 | o estado global do jogo e as chamadas entre módulos |
| `game/application/*` (loop, ciclo de vida, sinais, itemaction, chat, party, port) | 26 | 190 | idem, mais o SO (sinais, timer, daemon) |
| `game/interfaces/*` (protocolo e persistência) | 20 | 257 | o `Sink` de saída e os handlers dos comandos |
| `game/infrastructure/*` (writer, reader) | 8 | 37 | as threads e o QueryManager |
| `network/domain/*` (comunicação e conexões) | 14 | 89 | **o servidor TCP**: sockets, accept, poll, alarm, sinais |
| `session/interfaces/querymanager` | 3 | 12 | **o cliente do QueryManager por socket** |
| `platform/*`, `kernel/*` | 15 | 37 | relógio, arquivos e logs; threads e SHM já têm adaptador |
| **Total** | **152**¹ | **1.225** | |

¹ Inclui 6 interfaces que só embutem outras.

Esse era o estado no começo da fase. Ao fim da R9, o `cmd/gameserver` sobe o servidor inteiro e as pontes estão ligadas. O `ports.csv` não tem nenhuma porta em `todo`: 753 ligadas, 307 verificadas e 318 `n/a` (embutidas, ou sem uso no runtime, com o motivo anotado).

Além disso, o `bin/game` sozinho não basta para jogar. Dois serviços que o tarball não traz completam o sistema:

| Serviço | O que faz | Referência da comunidade |
|---|---|---|
| **QueryManager** | o banco de contas e personagens: o jogo pede, por TCP e num protocolo binário de 47 comandos (mais a autenticação `0x00`), o login, o logout, a morte, os amigos, as punições, as casas e os leilões `realots-query-manager` (cópia local do mantenedor, fora do repositório): C++ sobre MySQL, 2017, GPL |
| **Login server** | a porta 7171: o cliente 7.72 manda conta e senha (RSA, depois XTEA) e recebe o MOTD e a lista de personagens com o IP e a porta do mundo; só então conecta no jogo | [HeavenIsLost/realotsloginserver](https://github.com/HeavenIsLost/realotsloginserver): C++ derivado do TFS, MySQL, 2016, GPLv2 |

Os dois usam o mesmo banco MySQL (tabelas `users` e `players`). Pelo [ADR-009](decisions/ADR-009-querymanager-e-login-embutidos.md), os dois passam a ser **reimplementados dentro do binário Go**, sobre um banco SQLite. Os projetos da comunidade servem só de referência do protocolo e do comportamento.

## 2. Objetivo
Um binário `gameserver`, sem processos auxiliares, que:
1. lê o `.tibia` e os dados (`dat/`, `map/`, `mon/`, `npc/`, `usr/`) de diretórios configuráveis;
2. tem o QueryManager **embutido**, com as contas num SQLite; um QueryManager externo por TCP continua possível por configuração;
3. tem o login server **embutido**, na porta 7171;
4. aceita o cliente 7.72 na porta do jogo (7172);
5. roda o loop do jogo com o código já verificado, sem reescrever regra nenhuma;
6. traz um comando para criar contas e personagens, já que não há site;
7. roda em Docker num container só, sobre um **mundo sintético** ou sobre o mundo que o operador montar.

## 3. Escopo
**Dentro:**
- adaptadores de produção para todas as portas de `ports.csv`;
- o estado global do jogo, que no original são as globais;
- as pontes entre módulos;
- o composition root;
- o QueryManager embutido: o lado servidor dos 47 comandos, o banco e o transporte dentro do processo;
- o login server embutido (lista de personagens) e, opcional, o protocolo de status (`0xFF info`);
- o comando de contas (`gameserver account ...`);
- o gerador do mundo sintético;
- o Docker.

**Fora:**
- equivalência com o QueryManager e o login server da CipSoft: não há binário deles para comparar, então não há L2 (ver a seção 6);
- copiar código dos projetos da comunidade (GPL): eles são só referência ([ADR-009](decisions/ADR-009-querymanager-e-login-embutidos.md));
- vários mundos atrás de um login server, o site, o highscore público;
- mudanças de regra;
- paralelizar o jogo ([ADR-006](decisions/ADR-006-concorrencia.md));
- os cenários L3 de equivalência, que ficam na Fase 6 mas passam a ser possíveis com o runtime pronto.

**Proibido (P7):**
- os dados reais (`dat/moveuse.dat`, mapa, `usr/`, `.tibia` com senha e primos RSA) nunca entram no repositório nem na imagem;
- o Docker os recebe só por volume montado pelo operador;
- os testes e o mundo de exemplo são sintéticos.

## 4. Critérios de aceite
| # | Critério | Medida |
|---|---|---|
| R1 | Portas ligadas | `ports.csv` sem `todo`. Cada adaptador tem `var _ Porta = (*Adaptador)(nil)` e o build quebra se faltar método. |
| R2 | Boot | `gameserver` carrega o mundo sintético e o original carrega o mesmo mundo; os logs de boot (`game.log`, `error.log`) são iguais, a menos de datas e PIDs. |
| R3 | Rede | Um cliente sintético em Go pede a lista de personagens ao login server embutido e recebe o MOTD, os personagens e o IP e a porta do mundo. Depois ele faz o handshake RSA e o XTEA no jogo, entra na fila, loga pelo QueryManager embutido, anda, fala e sai. |
| R4 | Persistência | Ao sair, o `.usr` do personagem é escrito e um novo login o lê igual. O `SaveMap` e o reboot por sinal funcionam. |
| R5 | Docker | `docker compose up` sobe **um** container com o mundo sintético e uma conta de exemplo. O cliente 7.72 apontado para `localhost:7171` loga e entra no jogo. |
| R8 | Contas | Os 47 comandos do QueryManager passam ida e volta: o cliente verificado (`session/interfaces/querymanager`) conversa com o servidor embutido, e as respostas batem com o contrato de cada comando, sucesso e erros. As senhas ficam com hash no banco. |
| R6 | Arquitetura | `go-cleanarch` e `archlint` verdes. As pontes ficam só em `infrastructure` e importam só `interfaces` do outro módulo. |
| R7 | Desligamento | `SIGTERM`/`SIGINT` salvam e encerram limpo, e `SIGHUP` recarrega, como no original. Os testes não vazam goroutine. |

## 5. Arquitetura

### 5.1 O estado do jogo
O original é um programa C++ com globais: o mapa, as listas de criaturas, as conexões e os módulos `Init*`/`Exit*`. A porta disso é um único `game/infrastructure/realm.Realm`:
- ele guarda as instâncias que hoje os testes criam soltas (`world.Map`, o registro de criaturas, `player.Pool`, `house` e leilões, `moveuse.Rules`, `spell.Book`, `npc`/`monster`, `gameclock`, o writer, o reader e os canais);
- ele é dono delas: só a goroutine do jogo as toca, como a thread principal do original.

Como cada `Env` foi desenhada para a função que a pede, há 115 nomes de método com assinaturas diferentes entre portas. Por isso o `Realm` **não** implementa as portas sozinho. Há um tipo fino por porta, ou por grupo de portas compatíveis, embutindo `*Realm`:

```go
// origin: as chamadas de TCreature para o resto do jogo (crmain.c)
type creatureEnv struct{ *Realm }

var _ creature.Env = creatureEnv{}

func (e creatureEnv) SendCreatureHealth(c *creature.Creature) { e.Sender.CreatureHealth(c) } // origin: SendCreatureHealth (sending.c)
```

Regra: um método de adaptador **só delega** para uma função já portada (com o `// origin:` dela) ou lê ou escreve uma global. Lógica nova num adaptador é bug: se faltar uma função, ela volta para o `tracking.csv`.

### 5.2 O SO: descritores como no original
As portas de rede e SO têm a forma POSIX do original (`fd int32`, `errno`, `poll`, `alarm`, `sigwait`). Elas são implementadas uma vez, em `internal/platform/posix`, sobre a stdlib:

| Peça | Implementação |
|---|---|
| tabela de descritores | `int32` → `net.Listener` ou `net.Conn`, com o mesmo reaproveitamento de números do kernel (o menor livre) |
| `Read`/`Write`/`Poll`/`Close` | `SetReadDeadline` e um byte de espia por conexão; os `errno` (`EAGAIN`, `EINTR`, `ECONNRESET`) mapeados para os que o código portado testa |
| `Alarm`/`SigWait`/`SigPause` | `os/signal` e `time.Timer`. O `SIGALRM` da batida do relógio vira um ticker do `Beat` que entrega o mesmo evento à thread que esperava. |
| `Fork`/`Setsid`/`Umask` | **divergência documentada**: o Go não faz `fork`. O modo daemon é o do supervisor (Docker ou systemd). `Fork` devolve 0, como no filho, e o `BeADaemon` só deixa de imprimir no terminal. |
| `Execv` do reinício | `syscall.Exec` no Linux; no Windows o processo sai com o código de reinício e o supervisor reinicia |
| threads e semáforos | os `threads.GoPosix` e `Semaphore` que já existem |
| SHM | o `shm.LocalSysV` que já existe (memória do processo). O monitor externo vem depois, por `game/interfaces/monitor`. |

**Como ficou na R1.** `posix.Kernel` é o processo (a tabela de descritores, as threads e as disposições dos sinais), e `posix.Thread` é uma thread com pid próprio. Detalhes:
- Cada conexão tem uma goroutine leitora, que faz o papel do buffer de recepção do kernel. Ela acumula até 1 MiB e manda o SIGIO ao dono quando chegam dados ou o fim.
- O `Bind` já escuta, porque no Go o bind e o listen são uma chamada só. O `Listen` só confirma.
- Os tratadores rodam só no `SigPause` da thread, nunca no meio do código.
- As esperas não devolvem `EINTR`. O acceptor acaba pelo close do socket (`EBADF`).
- O `Thread.Write` levanta o SIGPIPE no `EPIPE`.
- O `SIG_DFL` que terminaria o processo é descartado no `SigPause`, porque o código portado instala tratadores para tudo o que recebe.

**Os stubs gerados (R4c).** Cada adaptador é um tipo com os métodos da porta. O `tools/gen/stubs` gera, em `realm/stubs_gen.go`, os métodos que ainda não foram escritos à mão, cada um com um `panic` que nomeia a porta. Assim:
- o build confere que a porta está inteira;
- o teste do boot mostra a próxima porta que a inicialização chama, e só ela é ligada à mão, com o `origin:` da função portada;
- no `ports.csv`, um método que está nos stubs fica `todo`.

Ligar o `InitCr` assim revelou dois erros de porta:
- o `CreatePlayerList` mandava vetores `nil` sem jogadores, e o original sempre os aloca com `new[]`;
- o virtual `CreatureMoveStimulus` do monstro chama no fim a versão **base**, não a virtual.

Revelou também o que o mundo sintético precisava: os tipos 1 a 10 (as posições do corpo, containers pegáveis), a mochila com o significado 14 e capacidade para os ratos.

### 5.3 As pontes
O código portado fixou quem chama quem. As pontes passam a ser as abaixo, todas de `infrastructure` para `interfaces` do outro módulo, como o ADR-004 exige:

| Ponte | Implementa (porta) | Importa |
|---|---|---|
| `network/infrastructure/tcpserver` | `communication.OS`, `Socket`, `ThreadEnv` | `platform/posix`, `platform/threads` |
| `network/infrastructure/dispatch` | `connection.GameEnv` e o `encode.Sink` por conexão | `game/interfaces/protocol/{decode,encode}` |
| `network/infrastructure/sessionlink` *(novo)* | `communication.QueryManager`, `LoginEnv` | `session/interfaces/querymanager` |
| `game/infrastructure/sessionbridge` | `filestore.QueryManager`, `gameloop.WorldConfigConn`, `port.PlayerDirectory`, `port.HouseAuctions` | `session/interfaces/querymanager` |
| `session/infrastructure/qmclient` | `querymanager.OS`: o transporte **local** (padrão) e o TCP (QueryManager externo) | `platform/posix` |
| `network/infrastructure/loginlink` *(novo, R3c)* | o listener da porta 7171: decifra o RSA, entrega as credenciais ao login server e cifra a resposta com XTEA, no enquadramento do `WriteToSocket` do jogo | `session/interfaces/protocol`, `network/infrastructure/crypto` |

- `session/infrastructure/gamebridge` e `session/interfaces/gameapi` continuam vazios. O QueryManager não chama o jogo, e o login no jogo entra pelo `communication.c`.
- O ADR-008 registra essa mudança no desenho do ADR-004.

### 5.3a O QueryManager e o login server embutidos ([ADR-009](decisions/ADR-009-querymanager-e-login-embutidos.md))
O lado **cliente** do QueryManager (`query.c`) está portado e verificado, e não muda. O que entra é o lado **servidor**, que ocupa as camadas de `session` previstas desde o ADR-004 e até agora vazias:

```
 jogo (código verificado)                       login server (7171)
   │ TQueryManagerConnection                       │ ProtocolOld do 7.72
   ▼  session/interfaces/querymanager (cliente)    ▼  session/interfaces/protocol (codec do login)
 querymanager.OS ── transporte local ──► session/interfaces/querymanager/server (codec dos 47 comandos)
   (ou TCP para um QM externo)                    │
                                                  ▼
                              session/application/{accounts,login,logout,punishments,houses,worldinfo}
                                                  │ port.AccountStore
                                                  ▼
                              session/infrastructure/accountdb (SQLite, modernc.org/sqlite, sem cgo)
```

| Peça | Pacote | Conteúdo |
|---|---|---|
| domínio | `session/domain/account`, `.../punishment` | conta (número, hash da senha, premium, tipo), personagem (nome, mundo, sexo, guilda, `online`, apagado), banimentos, notações e namelocks |
| casos de uso | `session/application/accounts` | um método por comando (o pacote único foi a escolha da R3b; o login server da R3c usa `session/application/login`): o login no jogo e o do admin, o logout, a morte e as estatísticas, os amigos, as punições, as casas e os leilões, a configuração do mundo, a lista de online e a carga dos jogadores |
| codec servidor | `session/interfaces/querymanager/server` | o inverso de cada comando do cliente: lê o pedido, chama o caso de uso e escreve a resposta no formato que o cliente verificado espera, incluindo o pacote de autenticação `0x00` |
| transporte local | `session/infrastructure/qmclient.Local` | implementa `querymanager.OS` dentro do processo: o `Write` entrega o pedido ao codec servidor, o `Poll`/`Read` devolvem a resposta. O pool, os timeouts e os reenvios do cliente continuam os verificados. |
| banco | `session/infrastructure/accountdb` | SQLite num arquivo do volume (`/save/accounts.db`), com migrações versionadas. As senhas ficam com hash (bcrypt). |
| login server | `session/interfaces/protocol` e `session/application/login` | o `ProtocolOld` do 7.72: versão (só 772), RSA com a **mesma chave privada do jogo** (o `.tibia`), a chave XTEA, conta e senha; a resposta é o MOTD (`0x14`), a lista (`0x64`: nome, mundo, IP e porta) e os dias de premium, ou o erro `0x0A` com o texto |
| status (opcional) | idem | o `0xFF info` da porta 7171, em XML, para listas de servidores |
| contas | `cmd/gameserver account {create,passwd,addchar,list}` | sem site; o comando abre o mesmo banco |

O comportamento de cada comando é especificado numa tabela por comando em `specs/modules/queryserver.md`, que é a spec da fatia. A tabela registra o pedido, a resposta, os códigos de erro (os 15 do `LoginGame`) e o que muda no banco. Os comandos de código 200 em diante (census, pagamentos, mundos, carga) são da ferramenta de administração e entram por último, com resposta de "sem dados" até lá. A forma dos bytes vem do cliente verificado. A semântica vem dos comentários do `query.c`, do que o jogo faz com cada resposta e, onde faltar, da referência da comunidade.

### 5.4 Concorrência
As threads seguem o original, que já está portado e verificado:
- **a principal:** o loop e o `AdvanceGame`;
- **o accept**, mais **uma por conexão** (`HandleConnection`);
- **o writer** e **o reader**;
- **o pool do QueryManager**.

Elas falam pelas filas com semáforo que já existem. Isso cumpre o que o ADR-006 pede (o mundo com um dono só), sem o canal por comando do diagrama original, que não existia no binário. O ADR-006 é atualizado pelo ADR-008.

### 5.5 O composition root
`cmd/gameserver/main.go` lê as flags e chama o `cmd/gameserver/serve`, que é o composition root (e o que os testes sobem dentro do processo):
1. as flags: `-world` (o diretório com o `.tibia`), `-db` (o banco de contas, padrão `<world>/save/accounts.db`), `-key` (a chave RSA em PEM, padrão `<world>/save/rsa.pem`; gerada com 1024 bits se não existe, e o módulo público vai para a saída, para o operador pôr no cliente), `-login` (`:7171`), `-bind` (onde o jogo escuta; o IP do mundo continua o anunciado), `-motd` e, para o exemplo, `-example`, `-public-ip`, `-example-account` e `-example-chars`; a senha do exemplo vem de `$GAMESERVER_EXAMPLE_PASSWORD`, nunca de uma flag;
2. o `Start` lê o `.tibia`, abre o banco e monta o QueryManager embutido (`accounts.Service` com o `qmclient.Local`), o `Realm`, o `posix`, a rede (`dispatch.Network` com o `sessionlink`) e o login server (`loginlink`);
3. o `Run` chama o `Lifecycle.Main` com os sinais de fora entregues à thread principal (`Kernel.Notify`), e no fim roda os atexit e fecha o login server e o banco.

Toda a ordem de `InitAll`/`ExitAll` já está no `gameloop` verificado; o `main` só injeta.

### 5.6 Mundo sintético
`tools/synthworld` (**R2 feita**) gera `test/fixtures/world`. O teste do gerador falha se o fixture do repositório estiver desatualizado.

| Arquivo | Conteúdo |
|---|---|
| `.tibia` | os caminhos relativos ao diretório do mundo, o mundo `Synthetica`, `Beat = 50` e um QueryManager em `127.0.0.1:7174`. A senha sintética é gravada disfarçada, como o original lê. |
| `dat/objects.srv` | 41 tipos inventados (a partir de 100, mais os tipos 0 e 99): chão, parede, moedas, mochila, depot, cartas, sangue, runa, os 8 campos mágicos, cadáveres, espada, maçã, placa, porta e cama. Todos os 26 significados especiais estão definidos. |
| `dat/map.dat` | 2×2 setores no andar 7 (os campos 32000–32063); a cidade `Synthtown` com depot, as marcas e o início de novatos e veteranos |
| `map/*.sec` | 4 setores: a borda de parede, o templo e o depot em zona de proteção, uma casa 3×3 com cama e porta, e uma placa com texto |
| `dat/moveuse.dat` | 2 regras de uso (a placa e a maçã) |
| `dat/circles.dat` | os anéis 0 a 4, em 11×11 |
| `mon/human.mon`, `mon/rat.mon` | a raça 1 e um monstro (raça 2) |
| `dat/monster.db` | um ninho de 2 ratos |
| `npc/guide.npc` | um NPC com 9 regras de conversa |
| `dat/houseareas.dat`, `dat/houses.dat` | uma área e uma casa |
| `conversion.lst` | vazio |
| `usr/`, `log/`, `save/`, `origmap/`, `bin/` | vazios |

**Como é validado.** Os arquivos de texto são escritos direto no formato. A prova é o teste do gerador: ele carrega o mundo com os leitores já verificados (L2), do jeito que o boot os chama, e exige log de erros vazio:
- o `.tibia` (`config.Read`);
- os tipos de objeto (`objecttypes.Load`), o `map.dat` (`mapconfig.Read`) e os setores (`sectorfile.Map.Load`);
- o `moveuse.dat` (`InitMoveUse`) e os anéis (`InitCircles`);
- as raças (`Races.LoadAll`) e as casas (`LoadAreas`, `LoadHouses`).

O NPC e os ninhos criam criaturas, o que precisa do mundo vivo. Por enquanto eles são conferidos pelo léxico e pelo banco de comportamento; a carga completa entra no teste do boot (R4).

**Pendente para a R4/R8: a chave RSA.** O original tinha os primos dentro do binário, e eles não entram no repositório. O `gameserver` vai ler a chave de um arquivo do operador. O mundo sintético terá uma chave de teste gerada.

### 5.7 Docker
- `Dockerfile` multi-stage: `golang:1.23` → `gcr.io/distroless/static-debian12:nonroot`, com `CGO_ENABLED=0`. A imagem (22,7 MB) leva só o binário e o mundo sintético em `/data`.
- `docker-compose.yml` (projeto `go-tibia77`) sobe o mundo real: o `init` (`gameserver init`, uma vez, antes) e o `gameserver`, que expõe a 7171 (login) e a 7172 (jogo). O `docker-compose.synthetic.yml` sobe o mundo sintético da imagem, num serviço só (R5 e CI). O QueryManager é interno ao processo e não abre porta.
- O `init` lê o `tibia-game.tarball.tar.gz` da raiz do projeto (montada só para leitura), grava no volume `/game` o `.tibia`, `dat`, `map`, `origmap`, `mon` e `npc`, monta a `rsa.pem` com os primos do `bin/game` (sem copiar nem executar o binário) e cria o `accounts.db` com a conta inicial ou, se houver o dump `realots-schema-inc-players.sql`, com as contas dele e o `usr`. O `/game/.initialized` impede que uma nova subida apague o progresso.
- O IP que o login server anuncia vem do mundo no banco; o `-example` o cria com `-public-ip` (no compose, `$GAMESERVER_PUBLIC_IP`, padrão `127.0.0.1`, para o cliente na mesma máquina). O jogo escuta em `0.0.0.0` (`-bind`).
- `/data` (sintético) é um volume só: na primeira subida, o mundo sintético da imagem é copiado para ele, e o `accounts.db` e a `rsa.pem` ficam em `/data/save`.
- O `.dockerignore` é uma lista branca (só `go.mod`, `go.sum`, `cmd/`, `internal/` e `test/fixtures/world/`), e barra ainda `*.pem`, `*.key`, `.ssh`, `.bash_history`, `.lftp`, `accounts.db` e `*.usr`.
- `stop_signal: SIGQUIT`: no original, o SIGTERM é o desligamento planejado (fecha o jogo e marca o reinício para alguns minutos depois, avisando os jogadores), e o SIGQUIT termina na hora e grava o mapa (o `DefaultHandler`). Com o SIGTERM, o `docker stop` mataria o processo no meio da contagem e deixaria o `game.pid`, que o `LockGame` do original recusa na próxima subida.

## 6. Estados de uma porta (`ports.csv`)
| Status | Significa |
|---|---|
| `todo` | sem adaptador de produção |
| `wired` | o adaptador existe, só delega, tem o `origin:` e compila contra a porta (`var _`) |
| `verified` | coberto por um teste de integração que passa pelo método (o boot, a rede, a sessão sintética) ou por L3 |
| `n/a` | interface embutida, contada na que embute |

Um adaptador que faz mais do que delegar precisa de um teste unitário próprio (L1), como nos casos de `posix` e `synthworld`.

**QueryManager e login server.** São código novo, sem binário original para comparar, então não entram no `tracking.csv`. A prova deles é:
- **ida e volta:** o cliente verificado do `query.c` contra o codec servidor, para cada um dos 47 comandos, com sucesso e com cada código de erro;
- **testes de caso de uso** sobre um SQLite em memória;
- **o login server** testado com um cliente sintético que cifra como o 7.72 (RSA com a chave de teste, depois XTEA);
- **manual:** o cliente 7.72 real loga, com o resultado registrado no roadmap.

## 7. Plano em fatias
Cada fatia segue o [workflow](05-workflow.md), trocando o L2 pela verificação desta seção 6. Cada uma fecha com:
- a suíte completa, `gofmt`, `vet` e `archlint`;
- `ports.csv` regenerado;
- o roadmap atualizado;
- o grep de segurança e o commit.

| Fatia | Entrega | Portas | Saída |
|---|---|---|---|
| **R0** | `gen_ports.py` e `ports.csv` (**feito**); teste `ports_test.go` que falha se um adaptador não cobrir a porta; marcar como `wired` o que já existe (`GoPosix`, `LocalSysV`) | ~15 | o backlog medido |
| **R1** | `platform/posix` (**feito**): descritores, TCP, poll, O_ASYNC/F_SETOWN com SIGIO, sinais por thread (pendentes, máscara, `sigwait`, `sigpause`, `kill`), `alarm`, `setitimer`, `exec`, `umask` e os sinais de fora. L1 com sockets de loopback, no Windows e no Linux (com `-race`). | — | a base do SO |
| **R2** | `tools/synthworld` e `test/fixtures/world` (**feito**) | — | um mundo que os leitores verificados aceitam |
| **R3a** | `specs/modules/queryserver.md` (o contrato dos 47 comandos); `session/domain/{account,punishment}`; `session/application/port.AccountStore`; `session/infrastructure/accountdb` (SQLite em Go puro, migrações, bcrypt) (**feito**) | 42 (`AccountStore`) | o banco de contas |
| **R3b** | os casos de uso (`session/application/accounts`), o codec servidor (`session/interfaces/querymanager/server`), `qmclient.Local` e `qmclient.TCP` (**feito**). Ida e volta dos 47 comandos contra o cliente verificado. Mutação: 17 de 19 (um equivalente; ficam a ordem do aviso final na escala e a contagem das falas da denúncia). | 8 (`querymanager.OS`) | **R8: o QueryManager embutido** |
| **R3c** | o login server (**feito**): o caso de uso `session/application/login`, o formato em `session/interfaces/protocol` e o servidor TCP com RSA e XTEA em `network/infrastructure/loginlink`, mais o status `0xff info`. Também o `gameserver account world\|create\|passwd\|addchar\|rights\|list`. Testes com um cliente 7.72 sintético (chave RSA de teste gerada na hora). Mutação: 12 de 13 (o outro é equivalente). | — | a lista de personagens chega a um cliente sintético |
| **R4a** | `game/infrastructure/realm` (**feito**): o estado (`Realm`); o `.tibia` lido do diretório do mundo; os Init de dados (`InitStrings`, `InitObjects`, `InitMap` = `ReadMapConfig` + o mundo vazio com a troca em SAVEPATH + `LoadMap`, `InitInfo`, `InitMoveUse`, `InitMagic`) e os Exit deles. O teste carrega o mundo sintético sem nenhum erro no log. | 5 | o mapa e as regras carregados |
| **R4b** | o `sessionbridge` (**feito**): a configuração do mundo, a conexão do writer, as casas e o índice dos jogadores, pelo cliente verificado até o QueryManager embutido; o `InitWriter` e o `InitReader` no `Realm` (goroutines, os semáforos do `platform/threads` e o protocolo dos logs em LOGPATH). Ao ligar o writer apareceu a semântica real das punições e da denúncia, corrigida no QueryManager embutido (commit `40e6fc4`). | ~45 | o writer grava no QueryManager e nos logs |
| **R4c** | (**feita**) `InitCr`: as raças, as invasões, o pool e o índice dos jogadores pelo QueryManager embutido, o NPC e os ninhos com os monstros iniciais e o inventário deles. `InitHouses`: as áreas, as casas no registro e no QueryManager, os donos, os leilões, as transferências e os aluguéis, com os leilões e despejos pela ponte. `ApplyPatches`: o teste aplica um patch de setor inteiro em SAVEPATH, que é aplicado e apagado. Nada fica no log de erros. | ~250 | as criaturas iniciais e as casas no mapa |
| **R4d** | (**feita**) o `gameloop.LifecycleEnv` e o `SignalEnv` sobre o `posix` (a thread principal com os tratadores no `SigPause`, o `setitimer` da batida, a SHM, a trava pelo PID, o protocolo dos logs antes do writer, a semente). A rede entra por um gancho `Realm.Net`, que o composition root injeta (a rede real é a R8). O teste roda o `Lifecycle.Main` até "Game-Server ist bereit": o relógio bate, um SIGINT desliga o jogo, e o `ExitAll` do atexit destrói as criaturas e apaga o PID. No teste do `main`, o `AdvanceGame` fica desligado, e o laço é testado na R5. | ~60 | **R2: o boot** até entrar no loop |
| **R5** | (**feita**) o `gameloop.Env` inteiro: o `AdvanceGame` com as criaturas (`ProcessCreatures`, `ProcessSkills`, `MoveCreatures`), o cron, as respostas do leitor (o setor vai para o `RefreshSector`, o personagem para o `SendMails`) e do escritor, o comando do monitor pela SHM, a luz, o refresh dos cilindros, a lista de jogadores, as gravações, a estatística das mortes, os avisos e o reinício (`RefreshMap`, `SaveMap`, `EndGame`). A hora de parede do `Realm` é injetável (`Realm.Now`). A rede da batida (`ProcessConnections`, `SendAll`, a carga e as conexões para o `sending.c`) entra pelo `Realm.Net`. O teste roda o `Main` com a hora falsa das 8:53:30 ao reinício das 9:00, num mundo sem NPCs e sem ninhos. Ele confere o refresh de um campo pelo leitor, o cron que apaga uma mancha de sangue, as mensagens e as luzes numa conexão de teste, o `SaveMap` e as 420 rodadas. Mutação: 19 de 22; os 3 restantes são equivalentes nesse cenário (o próximo minuto, as invasões e as respostas do escritor). | ~70 | o cron, o refresh e o `SaveMap` rodam |
| **R6** | (**feita**) as criaturas no laço: o `TCreature::Execute`, o virtual `IdleStimulus` (do monstro, do NPC e da base; o RESULT do monstro sobe até o `main`, porque a chamada fica fora do try na tabela de exceções de 0x080c1af0), os virtuais `Death` e `Delete` do `ProcessCreatures`, o destrutor virtual (o `~TMonster` avisa o ninho; o `ExitNonplayer` passa a usá-lo, antes só chamava o `~TNonplayer`), o corpo e o sangue, a experiência, o ninho fazendo nascer de novo e o `monster.IdleEnv` e o `npc.NPCEnv` sem os jogadores. O teste roda o mundo inteiro: sem jogadores, o NPC e os ratos dormem na primeira vez (fiel: a busca do monstro usa a máscara jogadores e monstros, e o NPC não conta). Um rato sem vida morre, deixa o corpo e o sangue, e o ninho faz nascer outro em até 60 rodadas. Os testes do laço passam a ler o `error.log`, porque depois do `InitSHM` o `error()` vai para lá; isso revelou o `KillStatisticsOrder` sem os vetores, corrigido (o original sempre faz o `new[]`). A semente do `rand` usa a hora injetável. Mutação: 11 de 20; os 9 restantes só agem com jogadores (passeio, logout, experiência, anúncio). | ~110 | os monstros nascem, morrem e voltam no loop; o passeio e o ataque precisam de jogadores (R7 e R8) |
| **R7a** | (**feita**) o jogador entra, luta, morre e sai. O realm expõe a fachada que a R8 vai chamar (`NewPlayer`, `ClearConnection`, `StartLogout`). A `PlayerList` autoritativa é a de `*player.Player`; a `player.List` de `*player.Online` é uma vista montada na hora (`syncOnline`). O "cast" de criatura para `TPlayer` vale do `new` ao fim do `delete`. A conexão do jogador é um `encode.Sink` (e `encode.Viewer`), e o que é do `TConnection` vai pelo `Net` (`EnterGame`, `Logout`, `Die`, `IPAddress`, `LagDetected`). Cada goroutine de thread tem o próprio pid (o `getpid()` do LinuxThreads), porque o pool trava os slots por ele. Os virtuais (`IdleStimulus`, `MovePossible`, `Death`, `DamageStimulus`, `AttackStimulus`, `IsPeaceful`, `GetMaster`, o destrutor) despacham para o jogador, o monstro, o NPC ou a base. O mundo das criaturas fica num conjunto único de funções `cw*` (`crworld.go`), e `tools/gen/crworld` gera os encaminhadores dos vários Env. O `MovePossible` do `creature.GoEnv` e do `itemaction.Creatures` passou a devolver o RESULT que o virtual lança: o `Go` e o `Move` o repassam ao `catch`, como no original. O mundo sintético ganhou a raça humana completa, o inventário inicial como objetos de verdade, o amuleto da perda pela conversão 77/12, o `Text` no corpo e os `usr/00` a `usr/99` (o original não faz `mkdir`). O teste: a Amy entra pela primeira vez ao lado do ninho, recebe o começo do jogo e o inventário inicial. Os ratos acordam, dizem "Meep!" e a matam na rodada 40. O corpo diz "You recognize Amy Synth. He was killed by a rat", a morte vai ao banco e o `.usr` é gravado; o único erro é a cidade do templo sintético, que a tabela fixa do `LogoutOrder` não conhece. Mutação: 11 de 21; os 10 restantes são equivalentes nesse cenário (ela não anda, não tem armadura e não está online no reinício). | ~170 | o jogador entra, é atacado, morre e sai |
| **R7b** | (**feita**) os comandos do cliente, a magia, os canais e a party. O realm expõe `Commands()`, o `decode.Commands` com os seis Env ligados (o despacho dos pacotes, o `DispatchEnv`, fica com a rede da R8), e o `Network` ganha o nome e o terminal da conexão. A fala chama o `CheckForSpell` (o `magic.c` com o `spell.SendEnv`), e os monstros usam as formas e os impactos das magias. Os usos dos objetos (`moveuse.UseEnv`) e as regras do `moveuse.dat` (`moveuse.EventEnv`) passam a ter mundo. Os temporizadores de veneno, fogo e energia ganham o dano e o campo AVOID: o `TSkillPoison::Event` (0x080c99b0) compara `AVOIDDAMAGETYPES == tipo`, não por máscara. O NPC negocia, a lista VIP vai ao escritor, e as respostas do escritor alcançam os jogadores online. O gerador `tools/gen/crworld` passou a ler as funções `cw*` de todo o pacote. Uma correção de fidelidade: a criatura vista pelo `info.c` não levava as janelas abertas nem o direito `ILLUMINATE`, e o `GetObject` de um container aberto falhava. O mundo sintético ganhou a ração comestível (`Food`, `Nutrition` 15). O teste: a Amy e o Bob entram no templo. A Amy anda três passos até o guia, gira e diz "hi", e o guia responde "Hello, Amy Synth.". O "exura" sem conhecer dá "You must learn this spell first."; depois de aprender, com nível 9 e mana, a cura sobe a vida e gasta 25 de mana. Ela abre a bolsa, come a ração, larga a arma no chão e olha para ela ("You see training club."). Pede os canais e entra no Help, convida o Bob para a party, ele aceita e sai do jogo. Ficam para a R7c 23 stubs: as casas, o depot, as cartas, as punições, as invasões por magia e a cama. Mutação: 20 de 20 detectadas (um 21º mutante não compila); os sobreviventes da primeira rodada (a entrada no canal, o logout e a mensagem do comando) pediram verificações no teste. | ~180 | o jogador anda, fala, usa e lança magias |
| **R7c** | (**feita**) as casas, o depot e as cartas, as punições e as invasões pela magia: o `stubs_gen.go` ficou vazio, e o último closure à mão (`KickGuests`) foi ligado. As listas da casa (convidados, subdonos, porta com nome) e a expulsão usam o `housing.Kicker` com os jogadores do realm; a cama do expulso é usada por `UseObjects(0, cama, cama)`, conferido em 0x08061bdb. O `ShowGuestList`, o `ShowSubownerList` e o `ShowNameDoor` do `spell.AdminEnv` passaram a devolver o RESULT que o original lança (`NOTACCESSIBLE` para quem não pode editar), que antes se perdia. O depot abre e grava pelas regras do `moveuse.dat` (`LoadDepot`/`SaveDepot` no armário, como no original), e a carta jogada na caixa de correio vai pelo `SendMail`. A punição automática segue os argumentos do `TPlayer::RecordMurder` (0x080aefba: sem gamemaster, sem falas). A denúncia guarda o contexto das falas (`GetCommunicationContext`) até o `PunishmentOrder` levá-lo ao escritor, que o lê pelo `statements`. O mundo sintético ganhou o piso do depot (com os eventos de chegada e de saída), a caixa de correio, uma carta em branco no chão e as três regras; o armário fica vazio, como no mapa original. O teste: a Amy pisa em frente ao depot ("Your depot contains 1 item.", o baú vazio que o `SendMails` do login põe num depot nunca gravado). O Bob escreve "Amy Synth / Synthtown" numa carta e a joga na caixa, e ela chega carimbada ao depot aberto ("New mail has arrived."). A Amy sai de cima, e o depot é gravado e o armário esvaziado. Depois, dona da casa, ela entra, abre a lista de subdonos com "aleta som" e põe o Bob, que entra; ao tirá-lo da lista, ele é expulso para a saída. Mutação: 13 de 16 válidas; os 3 restantes não agem neste cenário (o tamanho do depot só aparece no print de nível 3 e no depot cheio, a cama sem ninguém dormindo, o `IsOwner` sem uma regra que o pergunte). | ~25 | o `stubs_gen.go` vazio |
| **R8** | (**feita**) a rede, toda já portada e verificada, ligada ao jogo. O `tcpserver` dá o `communication.OS` e o `Socket` sobre o `posix`. O `sessionlink` dá o pool do QueryManager: o pool do `query.c`, com as 10 conexões do construtor estático (0x080dbac5). O `dispatch.Network` junta as conexões, as threads da comunicação, o envio e o despacho dos pacotes, e implementa o `realm.Network`. Como a rede não importa o jogo nem o jogo a rede, o `dispatch` define o `Game` só com os tipos do protocolo e primitivos, e o realm o implementa (`NetGame`); o slot do pool vai opaco e é o `communication.Slot`. Cada `TConnection` é um `dispatch.Sink` (`encode.Viewer`), o mesmo objeto do login ao fim. As threads do realm passaram a ser `posix.Thread` (o pid de cada uma é o do kernel), e assim a thread de um cliente trava o slot do pool e recebe o SIGIO, o SIGUSR1 e o SIGUSR2 pelo mesmo pid. O `ReceiveData` da rede devolve o RESULT que escapa de um comando, e o realm o lança no laço. O `posix` ganhou o `PeerAddr` (o `getpeername`). O `TERMINALVERSION` é 770 nos três terminais (0x081283c0); a chave RSA é a do operador. Correção de fidelidade: o `loginGame` reescreve o nome com a forma do QueryManager, e a porta da rede o perdia; agora o nome vai por ponteiro, como no original. O teste: um cliente 7.72 sintético pede a lista de personagens ao login server (7171) e entra no servidor do jogo de verdade. O login vai com o bloco RSA, e a resposta "The game is just starting" vem se ele chega antes do `StartGame`. Pela porta TCP, com as threads e os sinais do `posix`, o QueryManager embutido e o `ReceiveData`, ele recebe o começo do jogo. Depois, com os pacotes cifrados em XTEA, anda um passo, fala e ouve a própria fala. Uma segunda conexão entra com a mesma conta e assume a Amy (`TakeOver`), e a antiga cai. Por fim ele sai. Estável em 25 rodadas no Linux. Mutação: 17 de 20; os 3 restantes não mudam este cenário (sem o `Logout` da conexão a saída ainda acontece pelo `StartLogout` do jogador, o `Poll` só importa com dados a mais no login, e os pids `Base+id` coincidem com os do kernel pela ordem de criação). | ~330 | **R3 e R4** |
| **R9** | (**feita**) o `cmd/gameserver` final (o composition root em `cmd/gameserver/serve`), o `Dockerfile`, o compose de um serviço e o `.dockerignore` (ver 5.5 e 5.7). O cliente 7.72 sintético virou o pacote `tools/client7`, usado pelos testes de integração e pelo `tools/smoke`. O CI ganhou o job `docker-smoke`: o compose sobe o container, e o cliente pede a lista ao login server, entra no jogo, fala e sai. Testado também no Docker local: o `stop` leva menos de 1 s, grava o mapa e libera o PID, o container volta sem erro, e a chave e o banco persistem no volume. Uma correção: o contador de objetos da SHM (o que o monitor lê) não estava ligado ao `world.Store`; agora está. O inventário ficou sem nenhum `todo`. O teste `TestGameserverServe` sobe a composição real dentro do processo, em tempo real, com o banco novo e a conta de exemplo, a chave gerada e gravada, o login server e o jogo. O cliente pede a lista, entra, fala e sai, e o SIGINT desliga o jogo com o código 0. | — | **R5 e R7** |

As R3a a R3c não dependem do jogo e podem andar em paralelo com as R4 a R7. As R5 a R7 podem ser feitas em qualquer ordem depois da R4. A R8 depende de todas.

## 8. Riscos
| Risco | Mitigação |
|---|---|
| Delegar para a função errada (os nomes parecidos entre portas) | o `origin:` em cada método, conferido contra o comentário da porta; testes de integração por fluxo; L3 na Fase 6 |
| Semântica de `errno`/`poll` diferente do Linux | tabela de mapeamento explícita em `posix` e L1 com loopback; o `poll` sem espera é testado com e sem dados |
| `SIGALRM` interrompendo `read` (o `SA_INTERRUPT` do `handler()`) | o ticker do `posix` acorda a espera com `EINTR`; teste do laço de conexão com batidas |
| `fork`/daemon | divergência documentada; o modo daemon é o supervisor |
| O mundo sintético não exercitar o carregador como o real | o operador roda localmente o boot com o mundo dele (nunca commitado) e compara o log com o do original (R2) |
| Semântica de um comando do QueryManager diferente da CipSoft | o contrato por comando em `queryserver.md`, guiado pelo que o jogo verificado faz com a resposta; divergências registradas lá |
| Licença dos projetos da comunidade (GPL) | só referência de comportamento e protocolo; nenhum trecho copiado ([ADR-009](decisions/ADR-009-querymanager-e-login-embutidos.md)) |
| Senhas e contas | hash no banco; o `accounts.db` só no volume; nenhuma senha em log (o QueryManager da comunidade imprime a senha no console, e isso não é reproduzido) |
| Vazar dado real pelo Docker | `.dockerignore`, imagem sem dados e o grep de segurança cobrindo `Dockerfile` e compose |
