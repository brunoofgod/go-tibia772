# Fix 003: líder da party sai do jogo e o servidor cai

- **Status da spec:** implementado
- **Data:** 2026-12-21
- **Tipo:** correção de ligação (wiring) do runtime; o binário original ignora o envio sem conexão
- **Repositório da correção:** `brunoofgod/go-tibia772` (público), depois merge no `brunoofgod/go-tibia` (privado, remote `upstream`)
- **Destinos:** `internal/game/infrastructure/realm`

## 1. Sintoma

O game server caiu e o Docker o reiniciou várias vezes, sempre logo depois de um logout:

```
panic: interface conversion: interface is nil, not encode.Sink [recovered]
.../realm.chatSender.SendMessage(...)              realm/players_wired.go:225
.../realm.partySender.SendMessage(...)             realm/players_more.go:133
.../party.(*Manager).msg(...)                      party/party.go:58
.../party.(*Manager).Disband(...)                  party/party.go:128
.../party.(*Manager).Leave(...)                    party/party.go:399
.../player.(*Player).Destroy(...)                  player/login.go:279
.../realm.(*Realm).deleteCreature(...)             realm/idle.go:148
.../creature.(*Registry).ProcessCreatures(...)     creature/creature.go:281
```

## 2. Causa

O líder de uma party que sai do jogo chama `LeaveParty` no `Destroy`, e o `Disband` avisa cada membro ("Your party has been disbanded."). Um membro sem conexão tem `Conn(p) == nil`, e o `chatSender` fazia `c.(encode.Sink)` direto, sem checar. Os outros adaptadores (`partySender`, `opSender`) já usavam `sinkOf`/`viewOf`.

## 3. Correção

Os cinco métodos do `chatSender` (`SendMessage`, `SendTalk`, `SendTalkChannel`, `SendTalkAt`, `SendCloseChannel`) usam `sinkOf(c)` e ignoram o envio quando não há conexão, como o `SendMessage` do C.

## 4. Testes

`TestChatSenderNilConnection` (`internal/game/infrastructure/realm/chatsender_test.go`).
