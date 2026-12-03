package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A sessão (sending.c, fatia 3a): o resultado, o começo do jogo, os
// direitos, a luz, o recuo, a roupa e as mensagens a todos, com 4 conexões
// e os jogadores, os direitos, os canais e a luz como stubs.

const (
	ssCrOrgOutfit = 0x254
	ssCrSex       = 0x27c
)

type ssWorld struct {
	sd       *sdWorld
	players  []*creature.Creature // os jogadores possíveis
	addr     map[*creature.Creature]uint32
	conn     map[int]*creature.Creature // a conexão → o jogador (nil: nenhum)
	order    []int                      // a ordem de GetFirstConnection/GetNextConnection
	rights   map[string]bool
	ban      map[string]bool
	channel  map[string]bool
	ambiente [2]int32
	beat     int32
	extra    map[string]any // os dados de outras fatias
}

func newSsWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *ssWorld {
	t.Helper()
	w := &ssWorld{sd: newSdWorldN(t, emu, r, 4, sdConnSize), addr: map[*creature.Creature]uint32{}}
	for _, fn := range []string{"_ZN11TConnection9GetPlayerEv", "_Z10CheckRightm5RIGHT", "_Z20CheckBanishmentRightmii",
		"_Z17ChannelSubscribedim", "_Z11GetAmbienteRiS_", "_Z18GetFirstConnectionv", "_Z17GetNextConnectionv"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for k := 0; k < 6; k++ {
		c := &creature.Creature{ID: uint32(0x40000100 + k), Sex: r.Int32N(3), Direction: r.Int32N(4)}
		if r.IntN(4) == 0 {
			c.OrgOutfit = creature.Outfit{ObjectType: uint16(r.IntN(3000))}
		} else {
			c.OrgOutfit = creature.Outfit{ID: 1 + r.Int32N(300), Colors: [4]byte{byte(r.IntN(133)), byte(r.IntN(133)),
				byte(r.IntN(133)), byte(r.IntN(133))}}
		}
		mem := make([]byte, smCrSize)
		binary.LittleEndian.PutUint32(mem[smCrID:], c.ID)
		binary.LittleEndian.PutUint32(mem[ssCrOrgOutfit:], uint32(c.OrgOutfit.ID))
		if c.OrgOutfit.ID != 0 {
			copy(mem[ssCrOrgOutfit+4:], c.OrgOutfit.Colors[:])
		} else {
			binary.LittleEndian.PutUint16(mem[ssCrOrgOutfit+4:], c.OrgOutfit.ObjectType)
		}
		binary.LittleEndian.PutUint32(mem[ssCrSex:], uint32(c.Sex))
		mem[smCrDir] = byte(c.Direction)
		a, err := emu.Alloc(len(mem), mem)
		if err != nil {
			t.Fatal(err)
		}
		w.players = append(w.players, c)
		w.addr[c] = a
	}
	return w
}

type ssEnv struct{ w *ssWorld }

func (e ssEnv) index(s encode.Sink) int { return e.w.sd.index(s.(connection.Sender).OutBuffer) }
func (e ssEnv) Player(s encode.Sink) *creature.Creature {
	return e.w.conn[e.index(s)]
}
func (e ssEnv) CheckRight(id uint32, right int32) bool {
	e.w.sd.log.calls = append(e.w.sd.log.calls, canon(map[string]any{"fn": "CheckRight", "char": id, "right": right}))
	return e.w.rights[fmt.Sprintf("%d:%d", id, right)]
}
func (e ssEnv) CheckBanishmentRight(id uint32, reason, action int32) bool {
	return e.w.ban[fmt.Sprintf("%d:%d:%d", id, reason, action)]
}
func (e ssEnv) Ambiente() (int32, int32) { return e.w.ambiente[0], e.w.ambiente[1] }
func (e ssEnv) Beat() int32              { return e.w.beat }
func (e ssEnv) ChannelSubscribed(channel int32, id uint32) bool {
	return e.w.channel[fmt.Sprintf("%d:%d", channel, id)]
}
func (e ssEnv) Connections() []encode.Sink {
	var out []encode.Sink
	for _, i := range e.w.order {
		out = append(out, e.w.sink(i))
	}
	return out
}
func (e ssEnv) State(s encode.Sink) int32 { return s.(connection.Sender).State }

func (w *ssWorld) sink(i int) connection.Sender {
	return connection.Sender{OutBuffer: w.sd.bufs[i], Queue: w.sd.queue}
}

// ssPrepare sorteia os jogadores das conexões, os direitos, os canais, a
// luz e o Beat, e os escreve no emulador.
func (w *ssWorld) ssPrepare(r *rand.Rand) {
	if r.IntN(10) == 0 {
		w.sd.shuffle(r)
	}
	w.conn = map[int]*creature.Creature{}
	for i := range w.sd.bufs {
		if r.IntN(6) != 0 {
			w.conn[i] = w.players[r.IntN(len(w.players))]
		}
	}
	w.order = r.Perm(len(w.sd.bufs))[:r.IntN(len(w.sd.bufs)+1)]
	w.rights, w.ban, w.channel = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, p := range w.players {
		density := []int{0, 2, 8}[r.IntN(3)]
		for right := int32(0); right < 50; right++ {
			if r.IntN(10) < density {
				k := fmt.Sprintf("%d:%d", p.ID, right)
				w.rights[k] = true
			}
		}
		for reason := 0; reason < 32; reason++ {
			for action := 0; action <= 6; action++ {
				if r.IntN(10) < density {
					k := fmt.Sprintf("%d:%d:%d", p.ID, reason, action)
					w.ban[k] = true
				}
			}
		}
		for _, ch := range []int{2, 3} {
			if r.IntN(2) == 0 {
				k := fmt.Sprintf("%d:%d", ch, p.ID)
				w.channel[k] = true
			}
		}
	}
	w.ambiente = [2]int32{r.Int32N(300), r.Int32N(300)}
	w.beat = []int32{50, 200, 1, 70000}[r.IntN(4)]
	w.sd.setGlobal("Beat", w.beat)
	w.ssQM()
}

func (w *ssWorld) ssStep(r *rand.Rand, where string) {
	t, emu, enc := w.sd.t, w.sd.emu, w.sd.enc
	w.ssPrepare(r)
	env := ssEnv{w}
	i := r.IntN(len(w.sd.bufs))
	conn, s := w.sd.addr[i], w.sink(i)
	var o emuclient.Result
	switch k := r.IntN(9); k {
	case 0, 1:
		res := r.Int32N(64) - 1
		if r.IntN(3) == 0 {
			res = []int32{48, 50, 52, -1, -2, 61}[r.IntN(6)]
		}
		where += fmt.Sprintf(" SendResult(%d, %d)", i, res)
		o = call(t, emu, "_Z10SendResultP11TConnection6RESULT", conn, res)
		enc.SendResult(s, res, env)
	case 2:
		id := uint32(0x40000100 + r.IntN(7))
		where += fmt.Sprintf(" SendInitGame(%d, %#x)", i, id)
		o = call(t, emu, "_Z12SendInitGameP11TConnectionm", conn, id)
		encode.SendInitGame(s, id, env)
	case 3:
		if w.conn[i] == nil { // o original não confere o jogador
			w.conn[i] = w.players[0]
			w.ssQM()
		}
		where += fmt.Sprintf(" SendRights(%d)", i)
		o = call(t, emu, "_Z10SendRightsP11TConnection", conn)
		encode.SendRights(s, env)
	case 4:
		where += fmt.Sprintf(" SendAmbiente(%d)", i)
		o = call(t, emu, "_Z12SendAmbienteP11TConnection", conn)
		encode.SendAmbiente(s, env)
	case 5:
		where += fmt.Sprintf(" SendSnapback(%d)", i)
		o = call(t, emu, "_Z12SendSnapbackP11TConnection", conn)
		encode.SendSnapback(s, env)
	case 6:
		where += fmt.Sprintf(" SendOutfit(%d)", i)
		o = call(t, emu, "_Z10SendOutfitP11TConnection", conn)
		encode.SendOutfit(s, env)
	case 7:
		mode := []int32{17, 18, 19, 20, 21, 22, 23, 24}[r.IntN(8)]
		text := sdText(r)
		if r.IntN(4) == 0 {
			text = sdText(r) + sdText(r) + sdText(r)
		}
		where += fmt.Sprintf(" BroadcastMessage(%d, %d)", mode, len(text))
		o = call(t, emu, "_Z16BroadcastMessageiPcz", mode, emuclient.Str(text))
		enc.BroadcastMessage(mode, text, env)
	default:
		name := sdText(r)
		if r.IntN(8) == 0 {
			where += " DeleteGamemasterRequest(NULL)"
			o = call(t, emu, "_Z23DeleteGamemasterRequestPc", 0)
			enc.DeleteGamemasterRequest(nil, env)
			break
		}
		where += fmt.Sprintf(" DeleteGamemasterRequest(%d)", len(name))
		o = call(t, emu, "_Z23DeleteGamemasterRequestPc", emuclient.Str(name))
		enc.DeleteGamemasterRequest(&name, env)
	}
	w.sd.sdCompare(where, o)
}

// ssQM escreve no emulador os jogadores das conexões, a ordem delas, os
// direitos, os canais e a luz.
func (w *ssWorld) ssQM() {
	connPlayer := map[string]any{}
	for j, p := range w.conn {
		if p != nil {
			connPlayer[fmt.Sprint(w.sd.addr[j])] = w.addr[p]
		}
	}
	var conns []uint32
	for _, j := range w.order {
		conns = append(conns, w.sd.addr[j])
	}
	rights, ban, channel := []string{}, []string{}, []string{}
	for k := range w.rights {
		rights = append(rights, k)
	}
	for k := range w.ban {
		ban = append(ban, k)
	}
	for k := range w.channel {
		channel = append(channel, k)
	}
	q := map[string]any{"ConnPlayer": connPlayer, "Connections": conns, "CheckRight": rights,
		"CheckBanishmentRight": ban, "ChannelSubscribed": channel, "Ambiente": w.ambiente[:]}
	for k, v := range w.extra {
		q[k] = v
	}
	if err := w.sd.emu.QMData(q); err != nil {
		w.sd.t.Fatal(err)
	}
}

func TestSendingSessionAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 6, 400
	if testing.Short() {
		worlds, ops = 2, 100
	}
	inShards(t, 2, worlds, 10601, 157, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newSsWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.ssStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
