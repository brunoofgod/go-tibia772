package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/application/chat"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Falar (operate.c, fatia 4d) no mundo das ações: os canais e o registro
// das falas reais, com a magia, as conexões, os envios de fala e o
// estímulo das criaturas como stubs.

const (
	tkYell       = 0x2a4 // TCreature::EarliestYellRound
	tkTrade      = 0x2a8 // TCreature::EarliestTradeChannelRound
	tkTalkBuffer = 0xd3c // TPlayer::TalkBufferFullTime, MutingEndRound, NumberOfMutings, Addressees[20], AddresseesTimes[20]
	tkMilli      = 0x0812690c
)

type tkWorld struct {
	*acWorld
	tk         *chat.Talker
	ch         *chat.Channels
	cm         *chat.Communication
	identify   [][2]int64
	spell      []int32
	connPlayer map[uint32]*player.Player
	now        uint32
}

type tkLog struct{ w *tkWorld }

func (l tkLog) Error(s string) { l.w.errs = append(l.w.errs, s) }
func (l tkLog) Print(level int32, text string) {
	l.w.rec(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)})
}

// tkSender registra como os stubs dos envios.
type tkSender struct{ w *tkWorld }

func (s tkSender) SendMessage(conn any, mode int32, text string) {
	s.w.opWorld.SendMessage(conn, mode, text)
}
func (s tkSender) SendOpenOwnChannel(conn any, ch int32) {
	s.w.rec(map[string]any{"fn": "SendOpenOwnChannel", "conn": connU32(conn), "ch": ch})
}
func (s tkSender) SendCloseChannel(conn any, ch int32) {
	s.w.rec(map[string]any{"fn": "SendCloseChannel", "conn": connU32(conn), "ch": ch})
}
func (s tkSender) SendTalk(conn any, stmt uint32, name string, mode int32, text string, data int32) {
	s.w.rec(map[string]any{"fn": "SendTalk", "conn": connU32(conn), "id": stmt, "name": fromLatin1(name), "mode": mode,
		"text": fromLatin1(text), "data": data})
}
func (s tkSender) SendTalkChannel(conn any, stmt uint32, name string, mode, channel int32, text string) {
	s.w.rec(map[string]any{"fn": "SendTalkChannel", "conn": connU32(conn), "stmt": stmt, "name": fromLatin1(name), "mode": mode,
		"channel": channel, "text": fromLatin1(text)})
}
func (s tkSender) SendTalkAt(conn any, stmt uint32, name string, mode, x, y, z int32, text string) {
	s.w.rec(map[string]any{"fn": "SendTalkAt", "conn": connU32(conn), "stmt": stmt, "name": fromLatin1(name), "mode": mode,
		"x": x, "y": y, "z": z, "text": fromLatin1(text)})
}

func newTkWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tkWorld {
	t.Helper()
	w := &tkWorld{acWorld: newAcWorld(t, emu, r), now: 1_150_000_000 + r.Uint32N(1000)}
	call(t, emu, "_GLOBAL__I_Channel") // os vetores de operate.c (canais, parties)
	for _, fn := range []string{"_Z14IdentifyPlayerPcbbRP7TPlayer", "_Z13CheckForSpellmPc", "_Z18GetFirstConnectionv",
		"_Z17GetNextConnectionv", "_ZN11TConnection9GetPlayerEv", "_ZN11TConnection11GetPositionERiS0_S0_",
		"_Z8SendTalkP11TConnectionmPciS1_i", "_Z8SendTalkP11TConnectionmPciiS1_", "_Z8SendTalkP11TConnectionmPciiiiS1_",
		"_ZN9TCreature12TalkStimulusEmPc", "_Z18SendOpenOwnChannelP11TConnectioni", "_Z16SendCloseChannelP11TConnectioni"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	if err := emu.SetTime(time.Unix(int64(w.now), 0), 0); err != nil {
		t.Fatal(err)
	}
	w.setMs(r.Uint32N(100000))
	getPlayer := func(id uint32) *player.Player {
		c := w.reg.Get(id)
		if c == nil {
			return nil
		}
		if c.Type != creature.TypePlayer {
			w.errs = append(w.errs, "GetPlayer: Kreatur ist kein Spieler.\n")
			return nil
		}
		return w.pl[c]
	}
	conn := func(p *player.Player) any {
		if a := w.connOf[&p.Creature]; a != 0 {
			return a
		}
		return nil
	}
	w.ch = &chat.Channels{Channels: chat.NewChannels(), Player: getPlayer, Conn: conn, CheckRight: w.info.CheckRight,
		Identify: func(name *string, exact, ignoreGM bool) (int, *player.Player) {
			w.rec(map[string]any{"fn": "IdentifyPlayer", "name": fromLatin1(*name), "exact": b2i(exact), "ignoreGM": b2i(ignoreGM)})
			x := [2]int64{-1, 0}
			if len(w.identify) > 0 {
				x, w.identify = w.identify[0], w.identify[1:]
			}
			if c := w.byAddr[uint32(x[1])]; c != nil {
				return int(x[0]), w.pl[c]
			}
			return int(x[0]), nil
		},
		Send: tkSender{w}, Log: tkLog{w}}
	w.cm = &chat.Communication{Now: func() uint32 { return w.now }, Strings: w.strs, CheckRight: w.info.CheckRight, Log: tkLog{w}}
	w.connPlayer = map[uint32]*player.Player{}
	for _, c := range w.cr {
		if a := w.connOf[c]; a != 0 && w.connPlayer[a] == nil && w.pl[c] != nil {
			w.connPlayer[a] = w.pl[c]
		}
	}
	w.tk = &chat.Talker{Channels: w.ch, Statements: w.cm, Registry: w.reg, Coordinates: w.st.Coordinates,
		PlayerOf: func(c *creature.Creature) *player.Player { return w.pl[c] }, Send: tkSender{w},
		CheckForSpell: func(cr uint32, text string) int32 {
			w.rec(map[string]any{"fn": "CheckForSpell", "cr": cr, "text": fromLatin1(text)})
			v := int32(0)
			if len(w.spell) > 0 {
				v, w.spell = w.spell[0], w.spell[1:]
			}
			return v
		},
		Round: func() uint32 { return w.round },
		Connections: func() []any {
			out := make([]any, len(w.conns))
			for i, a := range w.conns {
				out[i] = a
			}
			return out
		},
		ConnState:  func(conn any) int32 { return w.connState[conn.(uint32)] },
		ConnPlayer: func(conn any) *player.Player { return w.connPlayer[conn.(uint32)] },
		ConnPosition: func(conn any) (int32, int32, int32) {
			if p := w.connPlayer[conn.(uint32)]; p != nil {
				return p.Position.X, p.Position.Y, p.Position.Z
			}
			return 0, 0, 0
		},
		TalkStimulus: func(c *creature.Creature, speaker uint32, text string) {
			w.rec(map[string]any{"fn": "TalkStimulus", "cr": w.addr[c], "speaker": speaker, "text": fromLatin1(text)})
		}}
	// as conexões em todos os estados (o broadcast vai às de 3 a 6)
	for i, a := range w.conns {
		st := []int32{3, 4, 5, 6, 2, 0}[(i+r.IntN(6))%6]
		w.connState[a] = st
		w.write(a+opConnState, le32(st))
	}
	movedObj := false
	for _, c := range w.cr {
		p := w.pl[c]
		if p == nil {
			continue
		}
		// os direitos de não ser silenciado (11), de ter as falas ouvidas registradas (13) e de ler o canal dos tutores (15)
		rights := w.rights[c]
		rights[1] |= byte(r.IntN(2))<<3 | byte(r.IntN(2))<<5 | byte(r.IntN(2))<<7
		w.write(w.addr[c]+acRights, rights[:])
		pos := c.Position
		switch r.IntN(9) {
		case 0: // abaixo do chão (só a posição e a cadeia)
			w.tkPlace(c, world.Point{X: pos.X, Y: pos.Y, Z: 8})
		case 1: // longe (mais de 30 campos)
			w.tkPlace(c, world.Point{X: pos.X + 35 + r.Int32N(10), Y: pos.Y, Z: pos.Z})
		case 2: // na borda do grito
			w.tkPlace(c, world.Point{X: pos.X + 30 + r.Int32N(2), Y: pos.Y, Z: pos.Z})
		case 3: // na borda da fala (y a 6 e 7)
			w.tkPlace(c, world.Point{X: pos.X, Y: pos.Y + 6 + r.Int32N(2), Z: pos.Z})
		case 4: // entre 8 e 29 campos
			w.tkPlace(c, world.Point{X: pos.X + 8 + r.Int32N(22), Y: pos.Y, Z: pos.Z})
		case 5: // o objeto e a posição abaixo do chão: quem fala de lá
			if !movedObj && c.Object != world.None {
				movedObj = true
				dest := w.field(pos.X, pos.Y, 8)
				o := call(w.t, w.emu, "_Z10MoveObject6ObjectS_", w.objArg(c.Object), w.objArg(dest))
				w.st.Move(c.Object, dest)
				w.same("MoveObject", o)
				w.tkPlace(c, world.Point{X: pos.X, Y: pos.Y, Z: 8})
			}
		}
		if r.IntN(3) == 0 { // a lista de destinatários cheia e recente: a próxima mensagem a outro silencia
			a := w.addr[c]
			for i := range p.Addressees {
				p.Addressees[i] = 50000 + uint32(i)
				p.AddresseesTimes[i] = w.round
				w.write(a+tkTalkBuffer+12+4*uint32(i), le32(int32(p.Addressees[i])))
				w.write(a+tkTalkBuffer+92+4*uint32(i), le32(int32(p.AddresseesTimes[i])))
			}
		}
	}
	// os inscritos dos canais públicos (e da guilda)
	for _, c := range w.cr {
		p := w.pl[c]
		if p == nil {
			continue
		}
		for _, ch := range []int32{0, 2, 4, 5, 6, 7} {
			if r.IntN(2) == 0 || (ch == 0 && p.Guild == "") || (ch == 2 && !w.info.CheckRight(c.ID, 15)) {
				continue
			}
			where := fmt.Sprintf("JoinChannel(%d, %d)", ch, c.ID)
			o := call(t, emu, "_Z11JoinChannelim", ch, c.ID)
			_, err := w.ch.Join(ch, c.ID)
			res := result.NoError
			if err != nil {
				res = err.(result.Result)
			}
			w.sameRes(where, res, &o)
			w.same(where, o)
		}
	}
	// um canal particular (o 8), de um jogador com conta premium
	for _, c := range w.cr {
		if w.pl[c] != nil && w.info.CheckRight(c.ID, 0) && r.IntN(2) == 0 {
			o := call(t, emu, "_Z11OpenChannelm", c.ID)
			res := result.NoError
			if err := w.ch.Open(c.ID); err != nil {
				res = err.(result.Result)
			}
			w.sameRes("OpenChannel", res, &o)
			w.same("OpenChannel", o)
			break
		}
	}
	return w
}

// tkPlace muda a posição (e a cadeia) da criatura nos dois lados.
func (w *tkWorld) tkPlace(c *creature.Creature, p world.Point) {
	a := w.addr[c]
	o := call(w.t, w.emu, "_Z19DeleteChainCreatureP9TCreature", a)
	w.reg.DeleteChain(c)
	w.same("DeleteChainCreature", o)
	c.Position = p
	w.writePos(c)
	o = call(w.t, w.emu, "_Z19InsertChainCreatureP9TCreatureii", a, int(p.X), int(p.Y))
	w.reg.InsertChain(c, p.X, p.Y)
	w.same("InsertChainCreature", o)
}

func (w *tkWorld) setMs(v uint32) {
	w.ms = v
	w.write(tkMilli, le32(int32(v)))
}

// tkFifo lê uma fifo do original (de Head a Tail).
func (w *tkWorld) tkFifo(addr uint32, size int) [][]byte {
	raw, err := w.emu.Read(addr, 16)
	if err != nil {
		w.t.Fatal(err)
	}
	entry := binary.LittleEndian.Uint32(raw)
	capacity := int32(binary.LittleEndian.Uint32(raw[4:]))
	tail := int32(binary.LittleEndian.Uint32(raw[8:]))
	head := int32(binary.LittleEndian.Uint32(raw[12:]))
	if tail < head {
		return nil
	}
	buf, err := w.emu.Read(entry, int(capacity)*size)
	if err != nil {
		w.t.Fatal(err)
	}
	var out [][]byte
	for i := head; i <= tail; i++ {
		k := int(i%capacity) * size
		out = append(out, buf[k:k+size])
	}
	return out
}

// compareTk confere o registro das falas, o percurso dos inscritos e os
// tempos e o silêncio do falante.
func (w *tkWorld) compareTk(where string, c *creature.Creature) {
	t := w.t
	t.Helper()
	if id := w.u32(stStatementID); id != w.cm.LastID {
		t.Fatalf("%s: StatementID Go %d, original %d", where, w.cm.LastID, id)
	}
	sts := w.tkFifo(stStatements, stSize)
	if len(sts) != len(w.cm.Statements) {
		t.Fatalf("%s: %d falas no Go, %d no original", where, len(w.cm.Statements), len(sts))
	}
	for i, b := range sts {
		u := func(o int) uint32 { return binary.LittleEndian.Uint32(b[o:]) }
		e := chat.Statement{ID: u(0), Time: u(4), Character: u(8), Mode: int32(u(12)), Channel: int32(u(16)), Text: u(20),
			Reported: b[24] != 0}
		if e != w.cm.Statements[i] {
			t.Fatalf("%s: fala %d Go %+v, original %+v", where, i, w.cm.Statements[i], e)
		}
	}
	ls := w.tkFifo(stListeners, 8)
	if len(ls) != len(w.cm.Listeners) {
		t.Fatalf("%s: %d ouvintes no Go, %d no original", where, len(w.cm.Listeners), len(ls))
	}
	for i, b := range ls {
		e := chat.Listener{Statement: binary.LittleEndian.Uint32(b), Character: binary.LittleEndian.Uint32(b[4:])}
		if e != w.cm.Listeners[i] {
			t.Fatalf("%s: ouvinte %d Go %+v, original %+v", where, i, w.cm.Listeners[i], e)
		}
	}
	if g := [2]int32{int32(w.u32(chIterCh)), int32(w.u32(chIterIdx))}; g != [2]int32{w.ch.IterChannel, w.ch.IterIndex} {
		t.Fatalf("%s: percurso Go %d/%d, original %v", where, w.ch.IterChannel, w.ch.IterIndex, g)
	}
	if c == nil {
		return
	}
	a := w.addr[c]
	if g := [2]uint32{w.u32(a + tkYell), w.u32(a + tkTrade)}; g != [2]uint32{c.EarliestYellRound, c.EarliestTradeChannelRound} {
		t.Fatalf("%s: grito/troca Go %d/%d, original %v", where, c.EarliestYellRound, c.EarliestTradeChannelRound, g)
	}
	if p := w.pl[c]; p != nil {
		raw, err := w.emu.Read(a+tkTalkBuffer, 12+160)
		if err != nil {
			t.Fatal(err)
		}
		u := func(o int) uint32 { return binary.LittleEndian.Uint32(raw[o:]) }
		if u(0) != p.TalkBufferFullTime || u(4) != p.MutingEndRound || int32(u(8)) != p.NumberOfMutings {
			t.Fatalf("%s: silêncio Go %d/%d/%d, original %d/%d/%d", where, p.TalkBufferFullTime, p.MutingEndRound,
				p.NumberOfMutings, u(0), u(4), int32(u(8)))
		}
		for i := range p.Addressees {
			if u(12+4*i) != p.Addressees[i] || u(92+4*i) != p.AddresseesTimes[i] {
				t.Fatalf("%s: destinatário %d Go %d/%d, original %d/%d", where, i, p.Addressees[i], p.AddresseesTimes[i],
					u(12+4*i), u(92+4*i))
			}
		}
	}
}

// pushTalk manda aos stubs as respostas da fala.
func (w *tkWorld) pushTalk() {
	ident := make([]any, len(w.identify))
	for i, x := range w.identify {
		ident[i] = []any{x[0], x[1]}
	}
	spell := make([]any, len(w.spell))
	for i, v := range w.spell {
		spell[i] = v
	}
	cp, pos := map[string]any{}, map[string]any{}
	for conn, p := range w.connPlayer {
		cp[fmt.Sprint(conn)] = w.addr[&p.Creature]
		pos[fmt.Sprint(conn)] = []any{p.Position.X, p.Position.Y, p.Position.Z}
	}
	conns := make([]any, len(w.conns))
	for i, a := range w.conns {
		conns[i] = a
	}
	w.extraQM = map[string]any{"IdentifyPlayer": ident, "CheckForSpell": spell, "Connections": conns, "ConnPlayer": cp,
		"ConnPosition": pos}
	w.pushOpQM()
}

func (w *tkWorld) talkText(r *rand.Rand) *string {
	if r.IntN(25) == 0 {
		return nil
	}
	var s string
	switch r.IntN(12) {
	case 0:
		s = strings.Repeat("a", 254+r.IntN(4)) // no limite
	case 1:
		s = ""
	default:
		words := []string{"hi", "trade", "sell", "Ol\xe1", "exura", "help", "buy"}
		var parts []string
		for n := 1 + r.IntN(4); n > 0; n-- {
			parts = append(parts, words[r.IntN(len(words))])
		}
		s = strings.Join(parts, " ")
	}
	return &s
}

func (w *tkWorld) tkStep(r *rand.Rand, where string) {
	t := w.t
	if r.IntN(10) == 0 { // o tempo passa
		w.setRound(w.round + []uint32{1, 5, 30, 30, 119, 120, 600}[r.IntN(7)])
		w.setMs(w.ms + r.Uint32N(20000))
		w.now += r.Uint32N(100)
		if err := w.emu.SetTime(time.Unix(int64(w.now), 0), 0); err != nil {
			t.Fatal(err)
		}
		return
	}
	if r.IntN(25) == 0 { // a troca de novo exatamente 120 rodadas depois (ou 119)
		if c := w.player(r); c != nil && c.Object != world.None {
			ch, txt := "5", "sell"
			for k := 0; k < 2; k++ {
				w.identify, w.spell = nil, []int32{0}
				w.pushTalk()
				where := fmt.Sprintf("%s troca %d Talk(%d, 5)", where, k, c.ID)
				o := call(t, w.emu, "_Z4TalkmiPcS_b", c.ID, 5, emuclient.Str(ch), emuclient.Str(txt), 0)
				w.sameRes(where, w.tk.Talk(c.ID, 5, &ch, &txt, false), &o)
				w.same(where, o)
				w.compareTk(where, c)
				if k == 0 {
					w.setRound(c.EarliestTradeChannelRound - uint32(r.IntN(2)))
				}
			}
			return
		}
	}
	var c *creature.Creature
	cr := uint32(9999)
	switch k := r.IntN(12); {
	case k == 0:
		// nenhuma
	case k < 3:
		c = w.cr[r.IntN(len(w.cr))]
	default:
		c = w.player(r)
	}
	mode := int32([]int{1, 1, 2, 3, 4, 5, 5, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 6, 0, 18}[r.IntN(21)])
	if (mode == 4 || mode == 7 || mode == 8 || mode == 11 || mode == 15) && c != nil && c.Type != creature.TypePlayer {
		c = w.player(r) // o privado de quem não é jogador usa o TPlayer sobre ele no original
	}
	if c != nil {
		cr = c.ID
	}
	var addressee *string
	switch {
	case mode == 5 || mode == 10 || mode == 12 || mode == 14:
		s := []string{"0", "3", "4", "5", "5", "6", "7", "1", "2", "8", "9", "-1", "abc", " 7"}[r.IntN(14)]
		addressee = &s
	case r.IntN(6) != 0:
		s := []string{"Cr1", "Cr2", "Fulano", "cr3"}[r.IntN(4)]
		addressee = &s
	}
	txt := w.talkText(r)
	check := r.IntN(3) != 0
	// as respostas dos stubs
	w.identify = nil
	if r.IntN(5) != 0 {
		code, a := int64(0), uint32(0)
		switch k := r.IntN(8); {
		case k < 5:
			if q := w.player(r); q != nil {
				a = w.addr[q]
			} else {
				code = -1
			}
		case k == 5:
			code = -1
		case k == 6:
			code = -2
		default:
			code = 3
		}
		w.identify = [][2]int64{{code, int64(a)}}
	}
	w.spell = []int32{[]int32{0, 0, 0, 0, 1, 5, -1, 2}[r.IntN(8)]}
	w.pushTalk()
	argText, argAddr := any(0), any(0)
	if txt != nil {
		argText = emuclient.Str(*txt)
	}
	if addressee != nil {
		argAddr = emuclient.Str(*addressee)
	}
	where += fmt.Sprintf(" Talk(%d, %d, %v, %v, %v)", cr, mode, addressee != nil, txt != nil, check)
	o := call(t, w.emu, "_Z4TalkmiPcS_b", cr, mode, argAddr, argText, b01(check))
	res := w.tk.Talk(cr, mode, addressee, txt, check)
	w.sameRes(where, res, &o)
	w.same(where, o)
	w.compareTk(where, c)
	w.rescan()
}

func TestTalkAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 371, 372, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTkWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.tkStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
