# Módulo original: `sending.c` (os pacotes para o cliente)

- **Status da spec:** completa (2026-12-03): as 6 fatias feitas e verificadas. O módulo monta os pacotes do protocolo 7.72 que o servidor manda ao cliente, num anel de saída por conexão. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. O buffer e os pacotes simples** | `BeginSendData`, `FinishSendData`, `SendAll`, `SkipFlush`, `SendText` e os pacotes sem o mundo: `SendPing`, `SendCloseContainer`, `SendDeleteInventory`, `SendCloseTrade`, `SendGraphicalEffect`, `SendTextualEffect`, `SendMissileEffect`, `SendMarkCreature`, `SendEditList`, `SendPlayerState`, `SendClearTarget`, `SendMessage`, as três `SendTalk`, `SendPrivateChannel`, `SendOpenRequestQueue`, `SendDeleteRequest`, `SendFinishRequest`, `SendCloseRequest`, `SendCloseChannel`, `SendBuddyData`, `SendBuddyStatus` | **feita** (2026-12-03) |
| **2a. O mapa** | `SendMapObject`, `SendMapPoint`, `SendFullScreen`, `SendRow`, `SendFloors`, `SendFieldData`, `SendAddField`, `SendDeleteField`, `SendChangeField`, `SendMoveCreature` | **feita** (2026-12-03) |
| **2b. Os containers, o inventário, a troca e as criaturas** | `SendContainer`, `SendCreateInContainer`, `SendChangeInContainer`, `SendDeleteInContainer`, `SendBodyInventory`, `SendSetInventory`, `SendTradeObjects`, `SendTradeOffer`, `SendCreatureHealth`, `SendCreatureLight`, `SendCreatureOutfit`, `SendCreatureSpeed`, `SendCreatureSkull`, `SendCreatureParty` | **feita** (2026-12-03) |
| **3a. A sessão** | `SendResult`, `SendInitGame`, `SendRights`, `SendAmbiente`, `SendSnapback`, `SendOutfit`, `BroadcastMessage`, `DeleteGamemasterRequest` | **feita** (2026-12-03) |
| **3b. O jogador e os canais** | `SendPlayerData`, `SendPlayerSkills`, `SendChannels`, `SendOpenChannel`, `SendOpenOwnChannel` | **feita** (2026-12-03) |
| **3c. A tela de novo e o texto** | `SendRefresh` (a tela, a luz, os dados e as habilidades), `SendEditText` | **feita** (2026-12-03) |

- **Destino Go:** o anel em [`internal/network/domain/connection`](../../internal/network/domain/connection/outbuffer.go) (`OutBuffer`, `SendQueue`, `Sender`); os pacotes em [`internal/game/interfaces/protocol/encode`](../../internal/game/interfaces/protocol/encode/basic.go), que escrevem pela interface `encode.Sink` (o `connection.Sender` a implementa; o módulo game não importa o network).
- **Prova:** [`test/differential/sending_test.go`](../../test/differential/sending_test.go) (fatia 1), [`sendmap_test.go`](../../test/differential/sendmap_test.go) (fatia 2a), [`senditems_test.go`](../../test/differential/senditems_test.go) (fatia 2b), [`sendsession_test.go`](../../test/differential/sendsession_test.go) (fatia 3a), [`sendplayer_test.go`](../../test/differential/sendplayer_test.go) (fatia 3b), [`sendedit_test.go`](../../test/differential/sendedit_test.go) (fatia 3c).

## 1. Fatia 1: o buffer e os pacotes simples

### O anel de saída
O `TConnection` guarda um anel de 0x4000 bytes em `+0x806` e as posições absolutas (crescem sem voltar): `+0x4808` Read (o que a thread de envio já mandou), `+0x480c` Commit (o fim do último pacote confirmado), `+0x4810` Write (onde o pacote atual escreve); `+0x4814` o estouro do pacote atual, `+0x4815` "está na fila", `+0x4818` o próximo da fila, `+0x4820` o estado, `+0x4824` o pid da thread de envio, `+0x4828` o socket. A fila (`FirstSendingConnection`) é global.

| Original | Go | O que faz |
|---|---|---|
| `BeginSendData(conn)` | `OutBuffer.Begin` | só nos estados 4 a 6; com o anel cheio (Commit = Read + 0x4000), o print 2 e falso; senão Write = Commit e o estouro limpo |
| `FinishSendData(conn)` | `OutBuffer.Finish` | NULL e o estado fora de 3 a 6 são o erro; com o estouro, o print 2 e o pacote não vale; senão Commit = Write e a conexão entra na fila (uma vez) |
| `SendAll()` | `SendQueue.SendAll` | cada conexão da fila sai dela e, se ainda tem o que mandar, `kill(pid, SIGUSR2)` acorda a thread de envio; uma da fila sem a marca é o erro |
| `SendText(conn, s, n)` | `OutBuffer.Text` | os n bytes, só se todos cabem (com a volta do anel); n ≤ 0 é o erro |
| os `SendByte`, `SendWord`, `SendQuad` inline | `OutBuffer.Byte`, `Word`, `Quad` | little-endian; só se todos os bytes cabem (Write < Read + 0x4000 − n + 1); senão o estouro e nada escrito |
| `SkipFlush(conn)` | `Encoder.SkipFlush` | a contagem global de campos vazios (`Skip`, −1 sem nenhuma): pares `0xff 0xff` de 256 em 256, depois a contagem e `0xff` |

### Os pacotes
| Original | Go | Bytes |
|---|---|---|
| `SendPing` | `SendPing` | `1e` |
| `SendCloseContainer` | `SendCloseContainer` | `6f` janela |
| `SendDeleteInventory` | `SendDeleteInventory` | `79` posição |
| `SendCloseTrade` | `SendCloseTrade` | `7f` |
| `SendGraphicalEffect` | `SendGraphicalEffect` | `83` x(2) y(2) z efeito |
| `SendTextualEffect` | `Encoder.SendTextualEffect` | `84` x(2) y(2) z cor texto; o texto vazio é o erro (antes de começar) |
| `SendMissileEffect` | `SendMissileEffect` | `85` origem (x y z) destino (x y z) tipo |
| `SendMarkCreature` | `SendMarkCreature` | `86` id(4) cor |
| `SendEditList` | `Encoder.SendEditList` | `97` tipo id(4) texto; mais de 4.000 bytes é o erro |
| `SendPlayerState` | `SendPlayerState` | `a2` estado |
| `SendClearTarget` | `SendClearTarget` | `a3` |
| `SendTalk` (sem lugar) | `Encoder.SendTalk` | `aa` fala(4) nome modo [dado(4) no modo 6] texto; os modos 4, 6, 7, 8, 9 e 11 |
| `SendTalk` (canal) | `Encoder.SendTalkChannel` | `aa` fala(4) nome modo canal(2) texto; os modos 5, 10, 12 e 14 (o 14 sem o nome) |
| `SendTalk` (lugar) | `Encoder.SendTalkPosition` | `aa` fala(4) nome modo x(2) y(2) z texto; os modos 1, 2, 3, 16 e 17 |
| `SendPrivateChannel` | `SendPrivateChannel` | `ad` nome |
| `SendOpenRequestQueue` | `SendOpenRequestQueue` | `ae 03 00` |
| `SendDeleteRequest`, `SendFinishRequest` | idem | `af` nome, `b0` nome |
| `SendCloseRequest` | `SendCloseRequest` | `b1` |
| `SendCloseChannel` | `SendCloseChannel` | `b3` canal(2) |
| `SendMessage` | `Encoder.SendMessage` | `b4` modo texto; os modos de 18 a 23; o texto do `vsnprintf` (até 4.095 bytes) |
| `SendBuddyData` | `SendBuddyData` | `d2` id(4) nome online |
| `SendBuddyStatus` | `SendBuddyStatus` | `d3` (entrou) ou `d4` (saiu) id(4) |

Os textos vão com o tamanho em 2 bytes (truncado a 16 bits) e os bytes (`SendText` só se não vazio).

### Quirks preservados (fatia 1)
| Quirk | Onde |
|---|---|
| Um campo que não cabe marca o estouro e os seguintes ainda tentam (um byte depois de uma palavra que não coube pode caber); o pacote todo não vale | todos |
| O texto longo demais de `SendEditList` é o erro depois do cabeçalho escrito e sem `FinishSendData`: os bytes ficam no anel além do confirmado | `SendEditList` |
| O tamanho de um texto vai truncado a 16 bits, mas os bytes vão todos | todos os textos |
| `BeginSendData` não começa no estado 3, mas `FinishSendData` aceita o 3 | `Begin`, `Finish` |

### Não reproduzido (fatia 1)
| Diferença | Por quê |
|---|---|
| Os textos NULL ("SendString: String ist NULL.", "Text ist NULL", "Sender ist NULL", "Name ist NULL"), e `SendEditList` com o texto NULL faz `strlen(NULL)` | em Go os textos são `string` |
| `SendText` com o tamanho negativo | idem (o tamanho é o da string) |
| As posições negativas do anel | nunca acontecem (crescem desde 0) |

### Emulador (fatia 1)
- **O mundo:** três `TConnection` no emulador e três `OutBuffer` no Go, com o estado (de 2 a 7), as posições (o anel cheio, quase cheio e com espaço, em posições que dão a volta), o estouro, o conteúdo do anel e a fila sorteados; às vezes, antes de `SendAll`, uma da fila sem a marca.
- **O real e os stubs:** tudo de `sending.c` é o de verdade; `print` e `kill` (na libc do emulador) são stubs que registram.
- **O sorteio:** cada pacote com textos de 0 a 17.000 bytes (os limites de 4.000, 4.095 e do anel), modos válidos e não, `SkipFlush` com contagens de −7 a 1.000, `SendText`, `BeginSendData`, `FinishSendData` e `SendAll` soltos.
- **O que o teste compara:** os 16 KB do anel, as posições, os flags e a fila de cada conexão, a fila global, o `Skip`, os erros, os prints e os kills.

## 1a. Fatia 2a: o mapa

Em [`mapview.go`](../../internal/game/interfaces/protocol/encode/mapview.go). A conexão é o `encode.Viewer` (o `Sink`, a posição do jogador, a janela de visão em `+0x4864` (o canto), `+0x486c` (o tamanho), as criaturas conhecidas e `IsVisible`); o mundo é o `encode.MapEnv`.

| Original | Go | Bytes |
|---|---|---|
| `SendMapObject(conn, obj)` | `Encoder.SendMapObject` | um pedaço de pacote. A coisa: o tipo(2) (o `DISGUISETARGET` com `DISGUISE`), a cor do líquido (recipiente ou poça), a quantidade (cumulativo). A criatura, pela `KnownCreature`: conhecida, `63 00` id(4) direção; a atualizar, `62 00` id(4) e o corpo; nova, `61 00` a esquecida(4) id(4) nome e o corpo (o monstro sem o artigo). O corpo: a vida, a direção, a roupa(2) e as 4 cores (ou o objeto(2)), a luz (2 bytes), a velocidade(2), a caveira e a party (só de jogadores, vistas pelo jogador da conexão) |
| `SendMapPoint(conn, x, y, z)` | `Encoder.SendMapPoint` | o campo vazio só conta (`Skip`); senão `SkipFlush` e os primeiros 10 objetos; e conta |
| `SendFullScreen(conn)` | `Encoder.SendFullScreen` | `64` x(2) y(2) z e os campos da janela de cada andar visível (7 a 0 na superfície; de z−2 a z+2, até o 15, embaixo), deslocados pela diferença de andar; `SkipFlush` |
| `SendRow(conn, dir)` | `Encoder.SendRow` | `65`–`68` e a linha (norte, sul) ou a coluna (leste, oeste) da janela de cada andar |
| `SendFloors(conn, up)` | `Encoder.SendFloors` | `be` (subindo) ou `bf` e os andares novos: subindo à superfície, 5 a 0; subindo embaixo, z−2; descendo ao 8, 8 a 10; descendo mais, z+2 (até o 15) |
| `SendFieldData(conn, x, y, z)` | `Encoder.SendFieldData` | `69` x y z e o campo |
| `SendAddField`, `SendChangeField`, `SendDeleteField` | idem | `6a` x y z o objeto; `6b` x y z a posição o objeto; `6c` x y z a posição (só até a 9ª) |
| `SendMoveCreature(conn, id, x, y, z)` | `Encoder.SendMoveCreature` | vendo a origem (com a posição até a 9ª) e o destino, `6d` origem a posição destino; só a origem, `SendDeleteField`; só o destino, `SendAddField` |

### Quirks preservados (fatia 2a)
| Quirk | Onde |
|---|---|
| A direção inválida de `SendRow` é o erro depois de começar o pacote, sem terminá-lo | `SendRow` |
| O objeto que não existe de `SendDeleteField` dá o erro de `SendAddField` | `SendDeleteField` |
| O objeto que não existe e a posição além da 9ª deixam o pacote começado, sem `FinishSendData` | `SendAddField`, `SendDeleteField`, `SendChangeField` |
| O nome do monstro (tipo 1) vai sem o que vem antes do primeiro espaço ("a rat" → "rat") | `SendMapObject` |

### Emulador (fatia 2a)
- **O mundo:** o mapa das caixas com coisas (caixas, moedas, tochas, pás, grama, um disfarce, frascos e poças com líquidos, baús), um campo com 13 objetos, 8 criaturas (uma atrás de 11 poças) com o `TCreature` no emulador e um objeto de criatura sem criatura; uma conexão com a janela, a posição (na superfície e embaixo, de 3 a 15) e as criaturas conhecidas sorteadas.
- **O real e os stubs:** o mapa, `GetObjectRNum`, `GetLiquidColor` e tudo de `sending.c` são os de verdade; a posição e a visão da conexão, `KnownCreature`, `NewKnownCreature`, `GetCreature`, a vida, a velocidade, a luz e as marcas são stubs.
- **O que o teste compara:** o anel, as posições, a fila, o `Skip`, os erros e as chamadas.

## 1b. Fatia 2b: os containers, o inventário, a troca e as criaturas

Em [`items.go`](../../internal/game/interfaces/protocol/encode/items.go). O mundo é o `encode.ItemEnv` (o `MapEnv`, os containers, as contagens, o corpo, o jogador da conexão, as janelas abertas e `GetPlayer`).

| Original | Go | Bytes |
|---|---|---|
| `SendContainer(conn, window)` | `Encoder.SendContainer` | `6e` a janela, o tipo(2) (ou o disfarce), o nome, a capacidade, se há um container acima (o tipo do pai não é 0 nem uma posição do corpo, 1 a 10), a quantidade (até 36) e os primeiros 36 objetos |
| `SendCreateInContainer`, `SendChangeInContainer`, `SendDeleteInContainer` | idem | `70` a janela o objeto; `71` a janela a posição o objeto; `72` a janela a posição (as duas últimas, só até a 36ª posição) |
| `SendBodyInventory(conn, id)` | `Encoder.SendBodyInventory` | `SendSetInventory` de cada posição ocupada, 1 a 10 |
| `SendSetInventory(conn, pos, obj)` | `Encoder.SendSetInventory` | `78` a posição o objeto |
| `SendTradeObjects`, `SendTradeOffer(conn, name, own, obj)` | `sendTradeObjects`, `Encoder.SendTradeOffer` | `7d` (a própria) ou `7e`, o nome, quantos (`CountObjects`, um byte) e os objetos, os containers com o que têm dentro, recursivamente |
| `SendCreatureHealth`, `Light`, `Outfit`, `Speed`, `Skull`, `Party` | idem | `8c`–`91` id(4) e a vida, a luz (2 bytes), a roupa(2) e as 4 cores (ou o objeto(2)), a velocidade(2), a caveira, a party. A caveira e a party são só de jogadores (`GetPlayer`), vistas pelo jogador da conexão |

### Quirks preservados (fatia 2b)
| Quirk | Onde |
|---|---|
| Os erros (sem jogador, sem container, sem objeto, sem criatura) deixam o pacote começado, sem `FinishSendData` | todas |
| A criatura que não existe é o erro com o id com sinal (`%d`) | `SendCreature*` |

### Emulador (fatia 2b)
- **O mundo:** o da fatia 2a com 12 caixas (algumas são uma bolsa disfarçada), coisas, líquidos e disfarces dentro, containers dentro de containers e uma caixa com 40 objetos; as janelas abertas, o corpo e o jogador da conexão (às vezes nenhum) sorteados a cada operação.
- **O real e os stubs:** os containers, `CountObjects`, `CountObjectsInContainer`, `GetObjectRNum` e tudo de `sending.c` são os de verdade; `GetOpenContainer`, `GetBodyObject`, `GetPlayer` e o jogador da conexão são stubs.
- **O que o teste compara:** o anel, as posições, a fila, o `Skip`, os erros e as chamadas.

## 1c. Fatia 3a: a sessão

Em [`session.go`](../../internal/game/interfaces/protocol/encode/session.go). O mundo é o `encode.SessionEnv` (o jogador da conexão, `CheckRight`, `CheckBanishmentRight`, `GetAmbiente`, o `Beat`, `ChannelSubscribed` e as conexões com o estado).

| Original | Go | Bytes |
|---|---|---|
| `SendResult(conn, r)` | `Encoder.SendResult` | pela tabela de `r+1` (de −1 a 60): a mensagem do modo `0x17`, o erro no log (`NOERROR`, `OUTOFHOME`, `NOMATCH`, `NOTCUMULABLE`, `TOOMANYPARTS`, `EMPTYCONTAINER`, `SPLITOBJECT`, `NOSKILL`, `TOOLONG`) ou nada; os de movimento recusado (48, 50, 52) também `SendSnapback` |
| `SendInitGame(conn, id)` | `SendInitGame` | `0a` id(4) o `Beat`(2) e `SEND_BUGREPORTS` (1 byte) |
| `SendRights(conn)` | `SendRights` | `0b` e, para cada motivo 0–31 (os direitos 18–49) que o jogador tem, um bit por ação 0–6 de `CheckBanishmentRight`, `0x80` com `IP_BANISHMENT` se há alguma |
| `SendAmbiente(conn)` | `SendAmbiente` | `82` a luz e a cor |
| `SendSnapback(conn)` | `SendSnapback` | `b5` a direção do jogador |
| `SendOutfit(conn)` | `SendOutfit` | `c8` a roupa original(2) e os 4 bytes seguintes, a primeira e a última roupa: `80`–`83` (homem) ou `88`–`8b`, mais 3 com `PREMIUM_ACCOUNT` |
| `BroadcastMessage(mode, fmt, ...)` | `Encoder.BroadcastMessage` | o texto (até 1.023 bytes) por `SendMessage` a cada conexão nos estados 3 a 6 |
| `DeleteGamemasterRequest(name)` | `Encoder.DeleteGamemasterRequest` | `SendDeleteRequest` a cada conexão nos estados 3 a 6 com um jogador no canal 3 (o dos gamemasters) |

### Quirks preservados (fatia 3a)
| Quirk | Onde |
|---|---|
| Sem nenhuma ação em nenhum motivo, o pacote fica começado, sem `FinishSendData`; o jogador não é conferido | `SendRights` |
| Sem jogador, o pacote fica começado, sem `FinishSendData` | `SendSnapback`, `SendOutfit` |
| Os 4 bytes depois do tipo da roupa original vão como estão (as cores, ou o objeto e dois zeros) | `SendOutfit` |
| O texto é o formato de `SendMessage` (um `%` nele seria interpretado); o Go o manda como está | `BroadcastMessage` |

### Emulador (fatia 3a)
- **O mundo:** 4 conexões (os estados, o anel e a fila sorteados) e 6 jogadores com o `TCreature` no emulador (o id, a roupa original, o sexo e a direção); a cada operação, o jogador de cada conexão (às vezes nenhum), a ordem das conexões, os direitos, as ações de punição, os canais, a luz e o `Beat`.
- **O real e os stubs:** tudo de `sending.c` é o de verdade; `GetPlayer`, `CheckRight`, `CheckBanishmentRight`, `ChannelSubscribed`, `GetAmbiente` e as conexões são stubs.
- **O que o teste compara:** o anel, as posições, a fila, o `Skip`, os erros e as chamadas (`CheckRight`).

## 1d. Fatia 3b: o jogador e os canais

Em [`player.go`](../../internal/game/interfaces/protocol/encode/player.go). O mundo é o `encode.PlayerEnv` (o jogador da conexão, `CheckRight`, `GetInventoryWeight`, os `TSkill` do jogador como `encode.SkillView` (nil: o ponteiro nulo) e os canais).

| Original | Go | Bytes |
|---|---|---|
| `SendPlayerData(conn)` | `Encoder.SendPlayerData` | `a0` a vida(2), a vida máxima(2), a capacidade(2) (`(100·CARRYSTRENGTH − GetInventoryWeight)/100`, não negativa, 0 com `ZERO_CAPACITY`), a experiência(4), o nível(2) e o progresso, a mana(2), a mana máxima(2), o nível mágico e o progresso, a alma. A habilidade que não existe vale 0 |
| `SendPlayerSkills(conn)` | `Encoder.SendPlayerSkills` | `a1` e o valor e o progresso de punho, clava, espada, machado, distância, escudo e pesca (nessa ordem) |
| `SendChannels(conn)` | `Encoder.SendChannels` | `ab`, quantos, o canal privado (`ffff` "Private Chat Channel", com `MayOpenChannel`) e cada canal disponível (`ChannelAvailable`): o número(2) e o nome (`GetChannelName`; o NULL é o erro de `SendString`) |
| `SendOpenChannel(conn, ch)`, `SendOpenOwnChannel(conn, ch)` | idem | `ac` (o canal 3, o dos pedidos, é o erro antes) ou `b2`, o número(2) e o nome; o canal fora de 0 até `GetNumberOfChannels` é o erro |

### Quirks preservados (fatia 3b)
| Quirk | Onde |
|---|---|
| Sem jogador, o pacote fica começado, sem `FinishSendData` (com o erro "SendStatus" e "SendInventory" nos dois primeiros) | todas |
| O canal inválido e o dos pedidos deixam o pacote começado, sem `FinishSendData`; o nome NULL vai sem o nome, mas com o `FinishSendData` | `SendOpenChannel`, `SendOpenOwnChannel` |

### Emulador (fatia 3b)
- **O mundo:** o da fatia 3a, com os 25 `TSkill` de cada jogador no emulador (às vezes nulos; os valores pequenos, grandes, negativos e o máximo), o peso, `ZERO_CAPACITY`, quantos canais há (0, 1, 5, 12), os disponíveis e os nomes (às vezes NULL).
- **O real e os stubs:** tudo de `sending.c` é o de verdade, e `Max` e `Exp` são lidos da memória; `TSkill::Get`, `GetProgress`, `GetInventoryWeight` e os canais são stubs.
- **O que o teste compara:** o anel, as posições, a fila, o `Skip`, os erros e as chamadas (`CheckRight`, `GetInventoryWeight`).

## 1e. Fatia 3c: a tela de novo e o texto

Em [`edit.go`](../../internal/game/interfaces/protocol/encode/edit.go). `SendEditText` usa o `encode.EditEnv` (o objeto, os textos dinâmicos com o NULL, o jogador da conexão e `GetSpellbook`); `SendRefresh`, o `encode.RefreshEnv` (o `MapEnv`, o `PlayerEnv` e `GetAmbiente`).

| Original | Go | Bytes |
|---|---|---|
| `SendEditText(conn, obj)` | `Encoder.SendEditText` | `96` o objeto(4), o tipo(2) (o `DISGUISETARGET` com `DISGUISE`), o tamanho máximo(2) e o texto e quem o escreveu (dois textos com o tamanho). Com `WRITE` ou `WRITEONCE`, o máximo é `MAXLENGTH` (ou `MAXLENGTHONCE`) − 1, em 16 bits (o 0 vira `ffff`), e o texto e o autor são os textos dinâmicos de `TEXTSTRING` e `EDITOR`; o livro de feitiços (`INFORMATION` com `INFORMATIONTYPE` 4) é `GetSpellbook` do jogador, sem autor, com o tamanho do texto; os outros, o texto e o autor dinâmicos, com o tamanho do texto (0 sem texto). Sem texto ou com o máximo 0, vão dois textos vazios (`00 00 00 00`); sem autor, um vazio |
| `SendRefresh(conn)` | `Encoder.SendRefresh` | `SendFullScreen`, o pacote de `SendAmbiente` (`82` a luz e a cor), `SendPlayerData` e `SendPlayerSkills` |

### Quirks preservados (fatia 3c)
| Quirk | Onde |
|---|---|
| O objeto que não existe e o livro de feitiços sem jogador deixam o pacote começado, sem `FinishSendData` | `SendEditText` |
| O `MAXLENGTH` 0 vira o máximo `ffff` (16 bits de −1) | `SendEditText` |
| O texto e o autor são lidos de qualquer objeto que não é de escrever nem o livro (o `getAttribute` sem a flag `TEXT` registra os dois erros) | `SendEditText` |

### Emulador (fatia 3c)
- **O mundo:** o do mapa (fatia 2a) com 24 objetos de texto (carta, pergaminho de uma escrita com máximo 1, livro de feitiços, placa, pergaminho de leitura (INFORMATIONTYPE 3), quadro disfarçado com máximo 0, livro de visitas), os textos e os autores dinâmicos de verdade (às vezes vazios, até 3.000 bytes), e um jogador à parte com os 25 `TSkill` no emulador (às vezes nenhum jogador).
- **O real e os stubs:** o mapa, os objetos, `GetDynamicString` e tudo de `sending.c` são os de verdade; o jogador da conexão, `CheckRight`, `GetInventoryWeight`, `TSkill::Get`, `GetProgress`, `GetAmbiente`, `GetSpellbook` e os de 2a são stubs.
- **O que o teste compara:** o anel, as posições, a fila, o `Skip`, os erros (os do mapa na ordem dos outros) e as chamadas.

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| SD-1 | **O buffer e os pacotes simples:** 8 mundos com 600 operações (4.800), em 2 pedaços. Cobertura: 100% de `basic.go` e de `outbuffer.go` menos o `FinishSendData` com a conexão NULL | L2 | pass |
| SD-2a | **O mapa:** 8 mundos com 300 operações (2.400), em 2 pedaços. Cobertura de `mapview.go`: 100% menos o `Viewer` nulo | L2 | pass |
| SD-2b | **Os containers, o inventário, a troca e as criaturas:** 8 mundos com 300 operações (2.400), em 2 pedaços. Cobertura de `items.go`: 100% menos o nome nulo e o objeto que não existe dentro da troca (inalcançáveis) | L2 | pass |
| SD-3a | **A sessão:** 6 mundos com 400 operações (2.400), em 2 pedaços. Cobertura de `session.go`: 100% | L2 | pass |
| SD-3b | **O jogador e os canais:** 6 mundos com 400 operações (2.400), em 2 pedaços. Cobertura de `player.go`: 100% | L2 | pass |
| SD-3c | **A tela de novo e o texto:** 6 mundos com 300 operações (1.800), em 2 pedaços. Cobertura de `edit.go`: 100% | L2 | pass |
| Mutação (fatia 3c) | 20 mutantes de `edit.go` (o pacote sem objeto, o objeto, o disfarce, `WRITEONCE`, o atributo do máximo, o −1, o autor, o tipo do livro, sem jogador, o livro vazio, o tamanho do livro, o tamanho sem texto, o máximo, o máximo 0, o autor vazio, os dois vazios, a tela, a luz e a cor, o `82`, a ordem dos dados e das habilidades), no modo completo. **17 de 20 detectados**; os 3 são equivalentes: o livro vazio já manda os dois vazios, o texto NULL tem tamanho 0 e o texto dinâmico vazio é o NULL (o gerador ganhou o `INFORMATIONTYPE` 3) | L2 | pass |
| Mutação (fatia 3b) | 22 mutantes de `player.go` (a ordem das habilidades, a habilidade nula, o pacote sem jogador, a vida máxima, o peso, a capacidade negativa, `ZERO_CAPACITY`, o divisor, a experiência, o progresso do nível, a mana máxima, a alma, o valor e o progresso, o canal privado na contagem e o número dele, os disponíveis, o limite dos canais, o dos pedidos, o `b2`, o nome NULL, o número do canal, a contagem dos canais), no modo completo. **19 de 19 detectados** (3 não compilaram) | L2 | pass |
| Mutação (fatia 3a) | 22 mutantes de `session.go` (o índice `r+1`, os erros, o modo, o recuo, o id, o `Beat`, o direito de relatório, os 32 motivos, as 7 ações, o motivo, o `IP_BANISHMENT`, a luz, o recuo sem jogador, a roupa original, os 4 bytes, o sexo, a premium, o corte em 1.023, os estados, o canal), no modo completo. **20 de 21 detectados** (1 não compilou): o estado 2 de `DeleteGamemasterRequest` é equivalente (`BeginSendData` já o recusa) | L2 | pass |
| Mutação (fatia 2b) | 24 mutantes de `items.go` (o disfarce do objeto e do container, a cor da poça, a quantidade, a janela, sem jogador, a capacidade, o byte de acima, os 36, os 70, 71 e 72 e a 36ª posição, as 10 posições do corpo, o objeto do inventário, os containers da troca, a contagem, a própria, a luz, a roupa, a caveira de jogador, a velocidade), no modo completo. **22 de 24 detectados**: a ordem do id e da busca da criatura é equivalente; o pai do tipo 1 a 10 (as posições do corpo) não existe no mundo sintético | L2 | pass |
| Mutação (fatia 2a) | 24 mutantes de `mapview.go` (o disfarce, as duas cores, a quantidade, a direção do conhecido, a ordem da nova, o monstro, o artigo, a vida e a direção, a roupa, a luz, a party, os 10 objetos, o `SkipFlush` do campo, os andares, o deslocamento, as colunas e linhas, os andares ao subir e descer, a 9ª posição, a origem visível, o destino), no modo completo. **23 de 23 detectados** (1 não compilou; o gerador ganhou a roupa 1 e a criatura além da 9ª posição) | L2 | pass |
| Mutação (fatia 1) | 24 mutantes (os estados, o estado 3, o anel cheio, o Write do começo, o Commit, a fila, os limites de byte, palavra, quad e texto, a ordem dos bytes, a volta do anel, o kill, a marca da fila, o `SkipFlush` de 256 e a contagem, os 4.000 e os 4.095 bytes, os modos, o dado do modo 6, o nome do 14, o modo 17, o canal 3, o d3/d4), no modo completo. **24 de 24 detectados** | L2 | pass |
