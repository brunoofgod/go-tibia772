package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os dados do jogador, as habilidades e os canais (sending.c, fatia 3b), no
// mundo da sessão (4 conexões, 6 jogadores), com os TSkill no emulador
// (Get e GetProgress como stubs, Max e Exp na memória) e os canais como
// stubs.

const (
	spSkills   = 0x4   // TCreature::Skills[nr], 4 bytes cada
	spSkillMax = 0x18  // TSkill::Max
	spSkillExp = 0x30  // TSkill::Exp
	spSkillLen = 0x40  // o TSkill no emulador (só esses campos)
	spNumSkill = 25    // os ponteiros escritos
	spChannels = 12    // os canais possíveis
	spInvW     = 40000 // o peso máximo sorteado
)

type spSkill struct{ get, progress, max, exp int32 }

func (s *spSkill) Get() int32         { return s.get }
func (s *spSkill) GetProgress() int32 { return s.progress }
func (s *spSkill) Max() int32         { return s.max }
func (s *spSkill) Exp() int32         { return s.exp }

type spWorld struct {
	*ssWorld
	skills    map[*creature.Creature][spNumSkill]*spSkill
	skillAddr map[*creature.Creature][spNumSkill]uint32
	weight    map[uint32]int32
	mayOpen   map[uint32]bool
	nch       int32
	avail     map[string]bool
	names     map[string]string
}

func newSpWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *spWorld {
	t.Helper()
	w := &spWorld{ssWorld: newSsWorld(t, emu, r), skillAddr: map[*creature.Creature][spNumSkill]uint32{}}
	for _, fn := range []string{"_ZN6TSkill3GetEv", "_ZN6TSkill11GetProgressEv", "_Z18GetInventoryWeightm",
		"_Z14MayOpenChannelm", "_Z19GetNumberOfChannelsv", "_Z16ChannelAvailableim", "_Z14GetChannelNameim"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range w.players {
		var addrs [spNumSkill]uint32
		for nr := range addrs {
			a, err := emu.Alloc(spSkillLen, nil)
			if err != nil {
				t.Fatal(err)
			}
			addrs[nr] = a
		}
		w.skillAddr[p] = addrs
	}
	return w
}

type spEnv struct {
	ssEnv
	w *spWorld
}

func (e spEnv) InventoryWeight(id uint32) int32 {
	e.w.sd.log.calls = append(e.w.sd.log.calls, canon(map[string]any{"fn": "GetInventoryWeight", "cr": id}))
	return e.w.weight[id]
}
func (e spEnv) Skill(p *creature.Creature, nr int32) encode.SkillView {
	if s := e.w.skills[p][nr]; s != nil {
		return s
	}
	return nil
}
func (e spEnv) MayOpenChannel(id uint32) bool { return e.w.mayOpen[id] }
func (e spEnv) NumberOfChannels() int32       { return e.w.nch }
func (e spEnv) ChannelAvailable(ch int32, id uint32) bool {
	return e.w.avail[fmt.Sprintf("%d:%d", ch, id)]
}
func (e spEnv) ChannelName(ch int32, id uint32) (string, bool) {
	n, ok := e.w.names[fmt.Sprintf("%d:%d", ch, id)]
	return n, ok
}

// spPrepare sorteia as habilidades, o peso, os canais e os nomes, e os
// escreve no emulador.
func (w *spWorld) spPrepare(r *rand.Rand) {
	w.ssPrepare(r)
	w.skills = map[*creature.Creature][spNumSkill]*spSkill{}
	w.weight, w.mayOpen = map[uint32]int32{}, map[uint32]bool{}
	w.avail, w.names = map[string]bool{}, map[string]string{}
	get, progress, weight, avail, names := map[string]any{}, map[string]any{}, map[string]any{}, []string{}, map[string]any{}
	var may []string
	w.nch = []int32{0, 1, 5, spChannels}[r.IntN(4)]
	for _, p := range w.players {
		var sk [spNumSkill]*spSkill
		mem := make([]byte, 4*spNumSkill)
		for nr := range sk {
			if r.IntN(10) == 0 {
				continue // a habilidade que não existe
			}
			v := func() int32 {
				return []int32{r.Int32N(200), r.Int32N(70000), -r.Int32N(3), 0x7fffffff, r.Int32()}[r.IntN(5)]
			}
			s := &spSkill{get: v(), progress: r.Int32N(101), max: v(), exp: v()}
			sk[nr] = s
			a := w.skillAddr[p][nr]
			binary.LittleEndian.PutUint32(mem[4*nr:], a)
			f := make([]byte, spSkillLen)
			binary.LittleEndian.PutUint32(f[spSkillMax:], uint32(s.max))
			binary.LittleEndian.PutUint32(f[spSkillExp:], uint32(s.exp))
			if err := w.sd.emu.Write(a, f); err != nil {
				w.sd.t.Fatal(err)
			}
			get[fmt.Sprint(a)], progress[fmt.Sprint(a)] = uint32(s.get), uint32(s.progress)
		}
		if err := w.sd.emu.Write(w.addr[p]+spSkills, mem); err != nil {
			w.sd.t.Fatal(err)
		}
		w.skills[p] = sk
		if r.IntN(3) == 0 { // ZERO_CAPACITY
			w.rights[fmt.Sprintf("%d:66", p.ID)] = true
		}
		w.weight[p.ID] = r.Int32N(spInvW)
		weight[fmt.Sprint(p.ID)] = uint32(w.weight[p.ID])
		if r.IntN(2) == 0 {
			w.mayOpen[p.ID], may = true, append(may, fmt.Sprint(p.ID))
		}
		for ch := int32(-1); ch <= spChannels; ch++ {
			k := fmt.Sprintf("%d:%d", ch, p.ID)
			if r.IntN(2) == 0 {
				w.avail[k], avail = true, append(avail, k)
			}
			if r.IntN(8) != 0 {
				w.names[k] = sdText(r)
				names[k] = w.names[k]
			}
		}
	}
	w.extra = map[string]any{"SkillGet": get, "SkillProgress": progress, "InventoryWeight": weight,
		"MayOpenChannel": may, "NumberOfChannels": w.nch, "ChannelAvailable": avail, "ChannelName": names}
	w.ssQM()
}

func (w *spWorld) spStep(r *rand.Rand, where string) {
	t, emu, enc := w.sd.t, w.sd.emu, w.sd.enc
	w.spPrepare(r)
	env := spEnv{ssEnv{w.ssWorld}, w}
	i := r.IntN(len(w.sd.bufs))
	conn, s := w.sd.addr[i], w.sink(i)
	var o emuclient.Result
	switch k := r.IntN(5); k {
	case 0:
		where += fmt.Sprintf(" SendPlayerData(%d)", i)
		o = call(t, emu, "_Z14SendPlayerDataP11TConnection", conn)
		enc.SendPlayerData(s, env)
	case 1:
		where += fmt.Sprintf(" SendPlayerSkills(%d)", i)
		o = call(t, emu, "_Z16SendPlayerSkillsP11TConnection", conn)
		enc.SendPlayerSkills(s, env)
	case 2:
		where += fmt.Sprintf(" SendChannels(%d)", i)
		o = call(t, emu, "_Z12SendChannelsP11TConnection", conn)
		enc.SendChannels(s, env)
	default:
		ch := r.Int32N(spChannels+3) - 1
		if r.IntN(6) == 0 {
			ch = 3
		}
		fn := []string{"_Z15SendOpenChannelP11TConnectioni", "_Z18SendOpenOwnChannelP11TConnectioni"}[k-3]
		where += fmt.Sprintf(" %s(%d, %d)", fn, i, ch)
		o = call(t, emu, fn, conn, ch)
		[]func(encode.Sink, int32, encode.PlayerEnv){enc.SendOpenChannel, enc.SendOpenOwnChannel}[k-3](s, ch, env)
	}
	w.sd.sdCompare(where, o)
}

func TestSendingPlayerAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 6, 400
	if testing.Short() {
		worlds, ops = 2, 100
	}
	inShards(t, 2, worlds, 10701, 163, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newSpWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.spStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
