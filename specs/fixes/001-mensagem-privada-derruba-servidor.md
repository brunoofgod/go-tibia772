# Fix 001: mensagem privada derruba o servidor

- **Status da spec:** implementado
- **Data:** 2026-12-11
- **Tipo:** correção de ligação (wiring) do runtime; o comportamento esperado é o do binário original
- **Repositório da correção:** `brunoofgod/go-tibia772` (público), depois merge no `brunoofgod/go-tibia` (privado, remote `upstream`)
- **Destinos:** `internal/game/infrastructure/realm`, `test/`

## 1. Sintoma

Um jogador mandou mensagem privada para um personagem que não estava online. O game server caiu e o Docker o reiniciou (`Removendo /game/save/game.pid da execução que caiu`, `ClearPlayers: 1 Spieler waren als eingeloggt markiert`).

Trecho do `docker logs go-tibia77-gameserver-1`:

```
panic: runtime error: invalid memory address or nil pointer dereference [recovered]
	panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x8ac407]

goroutine 1 [running]:
.../gameloop.(*Lifecycle).protect.func1()          gameloop/lifecycle.go:407
.../chat.(*Talker).private(...)                      chat/talk.go:250
.../chat.(*Talker).Talk(...)                         chat/talk.go:203
.../realm.(*Realm).cwTalk(...)                       realm/players_wired.go:192
.../realm.execEnv.Talk(...)                          realm/crworld_fwd.go:338
.../creature.(*Registry).executeEntry(...)           creature/execute.go:135
.../creature.(*Registry).Execute(...)                creature/execute.go:82
.../creature.(*Registry).MoveCreatures(...)          creature/creature.go:295
.../gameloop.(*Clock).AdvanceGame(...)               gameloop/advance.go:147
.../gameloop.(*Lifecycle).LaunchGame(...)            gameloop/lifecycle.go:281
```

O `protect` só recupera os erros do léxico (ADR-007); um `runtime.Error` é relançado e o processo morre. Perde-se tudo que não estava no último autosave.

## 2. Causa

`talk.go:250`:

```go
code, q := m.Channels.Identify(&name, false, !m.Channels.CheckRight(c.ID, rightReadGamemaster))
```

`Channels.Identify` é um campo `func`. Em produção, `Realm.channels()` (`realm/players_wired.go:25`) monta o `chat.Channels` assim:

```go
r.chans = &chat.Channels{Channels: chat.NewChannels(), Player: r.playerByID,
	Conn:       func(p *player.Player) any { return r.connOf(p) },
	CheckRight: r.checkRight, Send: chatSender{r}, Log: r.Log}
```

Faltam três campos, que ficam `nil`:

| Campo | Usado em | Efeito hoje |
|---|---|---|
| `Identify` | `Talker.private` (talk.go:250), `Channels.identify` (channel.go:283) | panic em **toda** mensagem privada (online ou não) e em convidar/excluir do canal particular |
| `CharacterID` | `Channels.identify` (channel.go:288) | panic ao convidar/excluir alguém que não está online |
| `CharacterName` | `Channels.Invite` (channel.go:325) | idem |

O jogador offline não é a causa: o panic acontece antes de saber se o destinatário está online. Os testes diferenciais (`test/differential/talk_test.go`, `channel_test.go`) não pegaram porque montam o `Channels` com os próprios dublês; nenhum teste cobre o `Realm.channels()` real.

## 3. Comportamento esperado (original)

`IdentifyPlayer(name, false, !CheckRight(READ_GAMEMASTER_CHANNEL), &out)` (crplayer.c):

- destinatário não está online → `Talk` devolve `PLAYERNOTONLINE`, e o cliente mostra "A player with this name is not online.";
- nome ambíguo (`abc~` com vários) → `NAMEAMBIGUOUS`;
- achou → entrega a mensagem e manda "Message sent to X." ao remetente.

Em `InviteToChannel`/`ExcludeFromChannel`, quem não está online é procurado por `GetCharacterID`/`GetCharacterName` no índice de personagens.

## 4. Correção

Em `Realm.channels()` os três campos passam a ser ligados:

```go
CheckRight: r.checkRight, Identify: r.chatIdentify,
CharacterID:   func(name string) uint32 { return r.cwCharacterID(name) },               // GetCharacterID
CharacterName: func(name string) string { return r.Players.Index.CharacterName(name) }, // GetCharacterName
```

O `IdentifyPlayer` original **altera o nome** (tira o `~` do fim) e quem chama usa o nome alterado depois (`Channels.identify` passa `*name` ao `CharacterID`). `cwIdentifyPlayer` recebe `string` por valor e perderia isso, então o `chatIdentify` chama a lista direto, com o ponteiro:

```go
func (r *Realm) chatIdentify(name *string, exact, ignoreGM bool) (int, *player.Player) {
	var o *player.Online
	code := r.syncOnline().Identify(name, exact, ignoreGM, &o, playerRights{r})
	if o == nil {
		return code, nil
	}
	return code, r.playerByID(o.ID)
}
```

Os campos do índice são closures, e não method values, para não avaliar `r.Players` na hora em que o `channels()` é criado.

Fora do escopo: tornar o `protect` tolerante a `runtime.Error`. O panic de nil aqui é bug de ligação e deve continuar derrubando, para não esconder outro do mesmo tipo.

### 4.1. Varredura do mesmo defeito

Feita por reflexão sobre os adaptadores do `realm` com portas em campos `func`: `channels`, `parties`, `talker`, `communication`, `looker`, `operator`, `raids` e `Commands`. Só o `chat.Channels` tinha campos nulos (os três acima). A varredura virou o teste T6.

## 5. Testes

`TestGameLoopPrivateTalk` (`test/integration/private_talk_test.go`), pelo laço real, com Amy, Bob e Amanda logados e Zed só no banco:

| # | Caso | Esperado |
|---|---|---|
| T1 | privada para nome que não existe online | `result.PlayerNotOnline`, sem panic |
| T2 | privada para jogador online | o destinatário recebe a fala; o remetente recebe "Message sent to X." |
| T3 | privada com `abc~` e dois jogadores começando por `abc` | `result.NameAmbiguous` |
| T4 | convite ao canal particular para personagem existente offline | convite pelo ID do índice, sem panic |
| T5 | convite para nome inexistente | `result.PlayerNotExisting` |
| T6 | `TestPortsWired` (`realm/wiring_test.go`): nenhum campo `func` nulo nos adaptadores da seção 4.1 | passa; falha se alguém deixar uma porta sem ligar |

Sem a correção, `TestGameLoopPrivateTalk` reproduz o panic (`pânico no laço: runtime error: invalid memory address or nil pointer dereference`) e `TestPortsWired` aponta `*chat.Channels.Identify`, `CharacterID` e `CharacterName`. Com ela, os dois passam.

Verificação manual no Docker: subir, mandar `*nome offline* oi` e `*nome online* oi` pelo cliente, convidar um offline para o canal particular; o servidor não cai e as mensagens batem com a tabela acima.

## 6. Entrega

1. **Público (`go-tibia772`)**: branch `fix/001-mensagem-privada`, correção + testes + esta spec; suíte completa verde; PR para `main`.
2. **Privado (`go-tibia`)**: depois do merge no público, `git fetch upstream` e merge de `upstream/main` numa branch própria (o push para `upstream` está desligado, como deve). Resolver conflitos em `players_wired.go` se o fork tiver mexido nele; rodar a suíte; PR para o `main` do privado.
3. Rebuild da imagem `go-tibia77/gameserver:local` e o teste manual da seção 5.

## 7. Critérios de aceite

- Mensagem privada para jogador offline devolve "A player with this name is not online." e o servidor continua de pé.
- Mensagem privada para jogador online é entregue.
- Convidar/excluir do canal particular funciona com o alvo online e offline.
- T1–T6 verdes no público e no privado.
