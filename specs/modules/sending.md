# Módulo original: `sending.c` (os pacotes para o cliente)

- **Status da spec:** em andamento. O módulo monta os pacotes do protocolo 7.72 que o servidor manda ao cliente, num anel de saída por conexão. É portado em fatias:

| Fatia | Conteúdo | Status |
|---|---|---|
| **1. O buffer e os pacotes simples** | `BeginSendData`, `FinishSendData`, `SendAll`, `SkipFlush`, `SendText` e os pacotes sem o mundo: `SendPing`, `SendCloseContainer`, `SendDeleteInventory`, `SendCloseTrade`, `SendGraphicalEffect`, `SendTextualEffect`, `SendMissileEffect`, `SendMarkCreature`, `SendEditList`, `SendPlayerState`, `SendClearTarget`, `SendMessage`, as três `SendTalk`, `SendPrivateChannel`, `SendOpenRequestQueue`, `SendDeleteRequest`, `SendFinishRequest`, `SendCloseRequest`, `SendCloseChannel`, `SendBuddyData`, `SendBuddyStatus` | **feita** (2026-12-03) |
| 2. Os objetos, o mapa e as criaturas | `SendMapObject`, `SendMapPoint`, as telas (`SendFullScreen`, `SendRow`, `SendFloors`, `SendFieldData`), os campos, os containers, o inventário, a troca, o movimento, as criaturas | a fazer |
| 3. O jogador e o resto | `SendInitGame`, `SendRights`, `SendRefresh`, `SendResult`, `SendPlayerData`, `SendPlayerSkills`, `SendSnapback`, `SendEditText`, `SendAmbiente`, os canais, `SendOutfit`, `BroadcastMessage`, `DeleteGamemasterRequest` | a fazer |

- **Destino Go:** o anel em [`internal/network/domain/connection`](../../internal/network/domain/connection/outbuffer.go) (`OutBuffer`, `SendQueue`, `Sender`); os pacotes em [`internal/game/interfaces/protocol/encode`](../../internal/game/interfaces/protocol/encode/basic.go), que escrevem pela interface `encode.Sink` (o `connection.Sender` a implementa; o módulo game não importa o network).
- **Prova:** [`test/differential/sending_test.go`](../../test/differential/sending_test.go) (fatia 1).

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

## 2. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| SD-1 | **O buffer e os pacotes simples:** 8 mundos com 600 operações (4.800), em 2 pedaços. Cobertura: 100% de `basic.go` e de `outbuffer.go` menos o `FinishSendData` com a conexão NULL | L2 | pass |
| Mutação (fatia 1) | 24 mutantes (os estados, o estado 3, o anel cheio, o Write do começo, o Commit, a fila, os limites de byte, palavra, quad e texto, a ordem dos bytes, a volta do anel, o kill, a marca da fila, o `SkipFlush` de 256 e a contagem, os 4.000 e os 4.095 bytes, os modos, o dado do modo 6, o nome do 14, o modo 17, o canal 3, o d3/d4), no modo completo. **24 de 24 detectados** | L2 | pass |
