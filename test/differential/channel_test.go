package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/chat"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os canais de operate.c, com o GetPlayer real e o CheckRight, o
// IdentifyPlayer e o índice de personagens como stubs, contra o original.

const (
	chChannels   = 0x08127bbc // Channels
	chChannel    = 0x081c35e0 // vector<TChannel> Channel
	chSize       = 108        // sizeof(TChannel)
	chVecEntry   = 132        // vector<TChannel>: entry
	chIterCh     = 0x081c3668 // o canal de GetFirst/NextSubscriber
	chIterIdx    = 0x081c366c // o índice
	chGuild      = 0x320      // TPlayer::Guild
	chSubscriber = 36         // TChannel::Subscriber
	chInvited    = 72         // TChannel::InvitedPlayer
)

type chLog struct{ w *chWorld }

func (l chLog) Error(s string) { l.w.errs = append(l.w.errs, s) }
func (l chLog) Print(level int32, text string) {
	l.w.rec(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)})
}

type chWorld struct {
	*ptWorld
	c      *chat.Channels
	rights map[string]bool
	// as respostas dos stubs na operação
	identify [][2]int64
	charID   []uint32
	charName []string
	addrPl   map[uint32]*player.Player
}

func (w *chWorld) SendOpenOwnChannel(conn any, ch int32) {
	w.rec(map[string]any{"fn": "SendOpenOwnChannel", "conn": connU32(conn), "ch": ch})
}
func (w *chWorld) SendCloseChannel(conn any, ch int32) {
	w.rec(map[string]any{"fn": "SendCloseChannel", "conn": connU32(conn), "ch": ch})
}

// qm manda ao emulador os direitos e as respostas dos stubs.
func (w *chWorld) qm() {
	var pairs []string
	for k := range w.rights {
		pairs = append(pairs, k)
	}
	sortStrings(pairs)
	ident := make([]any, len(w.identify))
	for i, x := range w.identify {
		ident[i] = []any{x[0], x[1]}
	}
	names := make([]any, len(w.charName))
	for i, n := range w.charName {
		names[i] = fromLatin1(n)
	}
	ids := make([]any, len(w.charID))
	for i, id := range w.charID {
		ids[i] = id
	}
	if err := w.emu.QMData(map[string]any{"CheckRight": pairs, "IdentifyPlayer": ident, "GetCharacterID": ids,
		"GetCharacterName": names}); err != nil {
		w.t.Fatal(err)
	}
}

func sortStrings(a []string) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

func newChWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *chWorld {
	t.Helper()
	w := &chWorld{ptWorld: newPtWorld(t, emu, r), rights: map[string]bool{}, addrPl: map[uint32]*player.Player{}}
	for _, fn := range []string{"_Z10CheckRightm5RIGHT", "_Z14IdentifyPlayerPcbbRP7TPlayer", "_Z14GetCharacterIDPc",
		"_Z16GetCharacterNamePc", "_Z18SendOpenOwnChannelP11TConnectioni", "_Z16SendCloseChannelP11TConnectioni",
		"_Z5printiPcz"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	if n := w.u32(chChannels); n != chat.PublicChannels {
		t.Fatalf("Channels no começo: %d", n)
	}
	w.write(chIterCh, append(le32(0), le32(0)...))
	guilds := []string{"", "", "Os Bravos", "Ordem da L\xe1mina"}
	for c, p := range w.pl {
		p.Guild = guilds[r.IntN(len(guilds))]
		g := make([]byte, 31)
		copy(g, p.Guild)
		w.write(w.addr[c]+chGuild, g)
		w.addrPl[w.addr[c]] = p
	}
	w.newRights(r)
	w.c = &chat.Channels{Channels: chat.NewChannels(), Player: w.m.Player, Conn: w.m.Conn,
		CheckRight: func(id uint32, right int32) bool {
			w.rec(map[string]any{"fn": "CheckRight", "char": id, "right": right})
			return w.rights[fmt.Sprintf("%d:%d", id, right)]
		},
		Identify: func(name *string, exact, ignoreGM bool) (int, *player.Player) {
			w.rec(map[string]any{"fn": "IdentifyPlayer", "name": fromLatin1(*name), "exact": b2i(exact), "ignoreGM": b2i(ignoreGM)})
			x := [2]int64{-1, 0}
			if len(w.identify) > 0 {
				x, w.identify = w.identify[0], w.identify[1:]
			}
			return int(x[0]), w.addrPl[uint32(x[1])]
		},
		CharacterID: func(name string) uint32 {
			w.rec(map[string]any{"fn": "GetCharacterID", "name": fromLatin1(name)})
			if len(w.charID) == 0 {
				return 0
			}
			id := w.charID[0]
			w.charID = w.charID[1:]
			return id
		},
		CharacterName: func(name string) string {
			w.rec(map[string]any{"fn": "GetCharacterName", "name": fromLatin1(name)})
			if len(w.charName) == 0 {
				return "Unknown"
			}
			n := w.charName[0]
			w.charName = w.charName[1:]
			return n
		},
		Send: w, Log: chLog{w}}
	return w
}

// newRights sorteia quem tem conta premium e quem lê os canais dos
// gamemasters e dos tutores.
func (w *chWorld) newRights(r *rand.Rand) {
	w.rights = map[string]bool{}
	for _, id := range w.ids {
		for _, right := range []int32{0, 0, 14, 15} {
			if r.IntN(3) != 0 {
				w.rights[fmt.Sprintf("%d:%d", id, right)] = true
			}
		}
	}
}

// compareCh confere os canais e o estado do percurso dos inscritos.
func (w *chWorld) compareCh(where string) {
	t := w.t
	t.Helper()
	n := int(int32(w.u32(chChannels)))
	if n != len(w.c.Channels) {
		t.Fatalf("%s: Channels Go %d, original %d", where, len(w.c.Channels), n)
	}
	start := int32(w.u32(chChannel + ptVecStart))
	entry := w.u32(chChannel + chVecEntry)
	for i, c := range w.c.Channels {
		a := entry + uint32(int32(i)-start)*chSize
		raw, err := w.emu.Read(a, chSize)
		if err != nil {
			t.Fatal(err)
		}
		mod := binary.LittleEndian.Uint32(raw)
		name := string(raw[4:34])
		if k := strings.IndexByte(name, 0); k >= 0 {
			name = name[:k]
		}
		subs := int(int32(binary.LittleEndian.Uint32(raw[68:])))
		inv := int(int32(binary.LittleEndian.Uint32(raw[104:])))
		if mod != c.Moderator || name != c.ModeratorName || subs != len(c.Subscribers) || inv != len(c.Invited) {
			t.Fatalf("%s: canal %d Go {%d %q %d %d}, original {%d %q %d %d}", where, i, c.Moderator, c.ModeratorName,
				len(c.Subscribers), len(c.Invited), mod, name, subs, inv)
		}
		if g := w.ptVector(a+chSubscriber, subs); fmt.Sprint(g) != fmt.Sprint(c.Subscribers) {
			t.Fatalf("%s: inscritos do canal %d Go %v, original %v", where, i, c.Subscribers, g)
		}
		if g := w.ptVector(a+chInvited, inv); fmt.Sprint(g) != fmt.Sprint(c.Invited) {
			t.Fatalf("%s: convidados do canal %d Go %v, original %v", where, i, c.Invited, g)
		}
	}
	if g := [2]int32{int32(w.u32(chIterCh)), int32(w.u32(chIterIdx))}; g != [2]int32{w.c.IterChannel, w.c.IterIndex} {
		t.Fatalf("%s: percurso Go %d/%d, original %v", where, w.c.IterChannel, w.c.IterIndex, g)
	}
}

// sameRes confere o RESULT lançado (nil: nenhum) e o tira de o.
func (w *chWorld) sameRes(where string, err error, o *emuclient.Result) {
	w.t.Helper()
	if err == nil {
		return
	}
	res := err.(result.Result)
	if o.Thrown == nil || o.Thrown.Type != "_ZTI6RESULT" || o.ThrownText() != fmt.Sprint(int(res)) {
		w.t.Fatalf("%s: Go lança %d, original %+v", where, res, o.Thrown)
	}
	o.Thrown = nil
}

// someCh é um canal: quase sempre um que existe, às vezes um fora.
func (w *chWorld) someCh(r *rand.Rand) int32 {
	n := int32(len(w.c.Channels))
	switch r.IntN(12) {
	case 0:
		return -1 - r.Int32N(2)
	case 1:
		return n + r.Int32N(2)
	}
	if n > chat.PublicChannels && r.IntN(2) == 0 {
		return chat.PublicChannels + r.Int32N(n-chat.PublicChannels)
	}
	return r.Int32N(n)
}

// moderator é o dono de um canal particular (ou alguém).
func (w *chWorld) moderator(r *rand.Rand) uint32 {
	var ms []uint32
	for _, c := range w.c.Channels[chat.PublicChannels:] {
		if c.Moderator != 0 {
			ms = append(ms, c.Moderator)
		}
	}
	if len(ms) == 0 || r.IntN(5) == 0 {
		return w.someID(r)
	}
	return ms[r.IntN(len(ms))]
}

// ownCh é o canal particular de id (-1 se nenhum), como o original acha.
func (w *chWorld) ownCh(id uint32) int32 {
	ch := int32(-1)
	for k := chat.PublicChannels; k < len(w.c.Channels); k++ {
		if w.c.Channels[k].Moderator == id {
			ch = int32(k)
		}
	}
	return ch
}

// player é um jogador ao acaso (o endereço e o Go).
func (w *chWorld) player(r *rand.Rand) (uint32, *player.Player) {
	k := r.IntN(len(w.cr))
	for i := 0; i < len(w.cr); i++ {
		c := w.cr[(k+i)%len(w.cr)]
		if p := w.pl[c]; p != nil {
			return w.addr[c], p
		}
	}
	w.t.Fatal("nenhum jogador")
	return 0, nil
}

// answers sorteia o que IdentifyPlayer, GetCharacterID e
// GetCharacterName respondem para o convite ou a exclusão no canal ch.
// Na exclusão, um inscrito achado só pelo índice (sem o jogador) não
// entra: o original usaria o ponteiro nulo.
func (w *chWorld) answers(r *rand.Rand, ch int32, exclude bool) string {
	var pool []uint32
	if ch >= 0 {
		pool = append(pool, w.c.Channels[ch].Invited...)
		pool = append(pool, w.c.Channels[ch].Subscribers...)
	}
	pick := func() uint32 {
		if len(pool) > 0 && r.IntN(2) == 0 {
			return pool[r.IntN(len(pool))]
		}
		if r.IntN(6) == 0 {
			return 5000 + r.Uint32N(3)
		}
		return w.ids[r.IntN(len(w.ids)-3)]
	}
	names := []string{"Ana", "bo~", "Fl\xe1vio", "Zed", "c"}
	name := names[r.IntN(len(names))]
	w.identify, w.charID, w.charName = nil, nil, nil
	switch k := r.IntN(10); {
	case k < 5: // achou no jogo (um que está na lista, às vezes)
		a, _ := w.player(r)
		if len(pool) > 0 && r.IntN(2) == 0 {
			if q := w.byID[pool[r.IntN(len(pool))]]; q != nil {
				a = w.addr[&q.Creature]
			}
		}
		w.identify = [][2]int64{{0, int64(a)}}
	case k < 9: // nenhum ou vários; o índice
		code, a := int64(-1), uint32(0)
		if r.IntN(2) == 0 {
			code = -2
			a, _ = w.player(r)
		}
		id := uint32(0)
		if r.IntN(5) != 0 {
			id = pick()
		}
		if exclude && code == -1 && ch >= 0 {
			for _, s := range w.c.Channels[ch].Subscribers {
				if s == id {
					id = 5000
				}
			}
		}
		w.identify = [][2]int64{{code, int64(a)}}
		w.charID = []uint32{id}
		w.charName = []string{[]string{"Ana", "Bob", "Fl\xe1vio", "Unknown"}[r.IntN(4)]}
	default: // códigos que o IdentifyPlayer real não dá
		w.identify = [][2]int64{{[]int64{1, -3}[r.IntN(2)], 0}}
	}
	w.qm()
	return name
}

func (w *chWorld) do(where string, o emuclient.Result, err error) {
	w.t.Helper()
	w.sameRes(where, err, &o)
	w.same(where, o)
	w.compareCh(where)
}

func (w *chWorld) chStep(r *rand.Rand, where string) {
	t, c := w.t, w.c
	w.identify, w.charID, w.charName = nil, nil, nil
	w.qm()
	switch r.IntN(20) {
	case 0, 1, 2:
		id := w.someID(r)
		where += fmt.Sprintf(" OpenChannel(%d)", id)
		o := call(t, w.emu, "_Z11OpenChannelm", id)
		w.do(where, o, c.Open(id))
	case 3:
		ch := w.someCh(r)
		where += fmt.Sprintf(" CloseChannel(%d)", ch)
		o := call(t, w.emu, "_Z12CloseChanneli", ch)
		c.Close(ch)
		w.do(where, o, nil)
	case 4, 5, 6:
		ch, id := w.someCh(r), w.someID(r)
		where += fmt.Sprintf(" JoinChannel(%d, %d)", ch, id)
		o := call(t, w.emu, "_Z11JoinChannelim", ch, id)
		g, err := c.Join(ch, id)
		if err == nil && (o.EAX&0xff != 0) != g {
			t.Fatalf("%s: Go %v, original %d", where, g, o.EAX&0xff)
		}
		w.do(where, o, err)
	case 7, 8:
		ch := w.someCh(r)
		id := w.someID(r)
		if ch >= 0 && int(ch) < len(c.Channels) && r.IntN(2) == 0 {
			if s := c.Channels[ch].Subscribers; len(s) > 0 {
				id = s[r.IntN(len(s))]
			}
			if r.IntN(3) == 0 && c.Channels[ch].Moderator != 0 {
				id = c.Channels[ch].Moderator
			}
		}
		closeAll := r.IntN(2) == 0
		where += fmt.Sprintf(" LeaveChannel(%d, %d, %v)", ch, id, closeAll)
		o := call(t, w.emu, "_Z12LeaveChannelimb", ch, id, b01(closeAll))
		c.Leave(ch, id, closeAll)
		w.do(where, o, nil)
	case 9:
		id := w.someID(r)
		where += fmt.Sprintf(" LeaveAllChannels(%d)", id)
		o := call(t, w.emu, "_Z16LeaveAllChannelsm", id)
		c.LeaveAll(id)
		w.do(where, o, nil)
	case 10, 11, 12:
		host := w.moderator(r)
		name := w.answers(r, w.ownCh(host), false)
		where += fmt.Sprintf(" InviteToChannel(%d, %q) %v %v %q", host, name, w.identify, w.charID, w.charName)
		o := call(t, w.emu, "_Z15InviteToChannelmPc", host, emuclient.Str(name))
		w.do(where, o, c.Invite(host, name))
	case 13, 14:
		host := w.moderator(r)
		name := w.answers(r, w.ownCh(host), true)
		where += fmt.Sprintf(" ExcludeFromChannel(%d, %q) %v %v", host, name, w.identify, w.charID)
		o := call(t, w.emu, "_Z18ExcludeFromChannelmPc", host, emuclient.Str(name))
		w.do(where, o, c.Exclude(host, name))
	case 15:
		ch, id := w.someCh(r), w.someID(r)
		switch r.IntN(3) {
		case 0:
			where += fmt.Sprintf(" ChannelAvailable(%d, %d)", ch, id)
			o := call(t, w.emu, "_Z16ChannelAvailableim", ch, id)
			if g := c.Available(ch, id); (o.EAX&0xff != 0) != g {
				t.Fatalf("%s: Go %v, original %d", where, g, o.EAX&0xff)
			}
			w.do(where, o, nil)
		case 1:
			where += fmt.Sprintf(" ChannelSubscribed(%d, %d)", ch, id)
			o := call(t, w.emu, "_Z17ChannelSubscribedim", ch, id)
			if g := c.Subscribed(ch, id); (o.EAX&0xff != 0) != g {
				t.Fatalf("%s: Go %v, original %d", where, g, o.EAX&0xff)
			}
			w.do(where, o, nil)
		default:
			where += fmt.Sprintf(" ChannelActive(%d)", ch)
			o := call(t, w.emu, "_Z13ChannelActivei", ch)
			if g := c.Active(ch); (o.EAX&0xff != 0) != g {
				t.Fatalf("%s: Go %v, original %d", where, g, o.EAX&0xff)
			}
			w.do(where, o, nil)
		}
	case 16:
		ch, id := w.someCh(r), w.someID(r)
		where += fmt.Sprintf(" GetChannelName(%d, %d)", ch, id)
		o := call(t, w.emu, "_Z14GetChannelNameim", ch, id)
		g := c.Name(ch, id)
		raw, err := w.emu.Read(o.EAX, 64)
		if err != nil {
			t.Fatal(err)
		}
		e := string(raw)
		if k := strings.IndexByte(e, 0); k >= 0 {
			e = e[:k]
		}
		if g != e {
			t.Fatalf("%s: Go %q, original %q", where, g, e)
		}
		w.do(where, o, nil)
	case 17:
		var o emuclient.Result
		var g uint32
		if r.IntN(3) == 0 {
			where += " GetNextSubscriber()"
			o = call(t, w.emu, "_Z17GetNextSubscriberv")
			g = c.NextSubscriber()
		} else {
			ch := w.someCh(r)
			where += fmt.Sprintf(" GetFirstSubscriber(%d)", ch)
			o = call(t, w.emu, "_Z18GetFirstSubscriberi", ch)
			g = c.FirstSubscriber(ch)
		}
		if g != o.EAX {
			t.Fatalf("%s: Go %d, original %d", where, g, o.EAX)
		}
		w.do(where, o, nil)
	case 18:
		id := w.someID(r)
		where += fmt.Sprintf(" MayOpenChannel(%d)", id)
		o := call(t, w.emu, "_Z14MayOpenChannelm", id)
		if g := c.MayOpen(id); (o.EAX&0xff != 0) != g {
			t.Fatalf("%s: Go %v, original %d", where, g, o.EAX&0xff)
		}
		w.do(where, o, nil)
	case 19:
		switch r.IntN(4) {
		case 0: // os direitos mudam
			w.newRights(r)
		case 1: // alguém sai do jogo (sai do hash; os canais ficam com ele)
			cr := w.cr[r.IntN(len(w.cr))]
			if w.pl[cr] == nil || w.gone[cr] {
				return
			}
			w.gone[cr] = true
			w.same("DelID", call(t, w.emu, "_ZN9TCreature5DelIDEv", w.addr[cr]))
			w.reg.DelID(cr)
		case 2:
			where += " GetNumberOfChannels()"
			o := call(t, w.emu, "_Z19GetNumberOfChannelsv")
			if int32(o.EAX) != c.Number() {
				t.Fatalf("%s: Go %d, original %d", where, c.Number(), int32(o.EAX))
			}
			w.do(where, o, nil)
		default:
			w.tooMany(r, where)
		}
	}
}

// tooMany: com Channels no limite, ninguém abre canal.
func (w *chWorld) tooMany(r *rand.Rand, where string) {
	t, c := w.t, w.c
	n := len(c.Channels)
	w.write(chChannels, le32(0xffff))
	saved := c.Channels
	c.Channels = make([]chat.Channel, 0xffff)
	copy(c.Channels, saved)
	id := w.someID(r)
	o := call(t, w.emu, "_Z14MayOpenChannelm", id)
	if g := c.MayOpen(id); (o.EAX&0xff != 0) != g {
		t.Fatalf("%s limite: MayOpenChannel(%d) Go %v, original %d", where, id, g, o.EAX&0xff)
	}
	w.same(where+" limite: MayOpenChannel", o)
	o = call(t, w.emu, "_Z11OpenChannelm", id)
	err := c.Open(id)
	w.sameRes(where+" limite: OpenChannel", err, &o)
	w.same(where+" limite: OpenChannel", o)
	w.write(chChannels, le32(int32(n)))
	c.Channels = saved
	w.compareCh(where + " limite")
}

func TestChannelsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 60
	if testing.Short() {
		worlds = 6
	}
	inShards(t, 2, worlds, 321, 322, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newChWorld(t, emu, r)
			for n := 0; n < 300; n++ {
				w.chStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
