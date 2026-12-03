package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A tela de novo e o texto (sending.c, fatia 3c), no mundo do mapa com as
// cartas, os pergaminhos, os livros e as placas (os textos dinâmicos de
// verdade) e um jogador à parte com os TSkill no emulador.

type seWorld struct {
	*smWorld
	edits     []world.Object
	player    *creature.Creature
	playerA   uint32
	skillA    [spNumSkill]uint32
	skills    [spNumSkill]*spSkill
	noPlayer  bool
	rights    map[int32]bool
	weight    int32
	ambiente  [2]int32
	spellbook string
}

func newSeWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *seWorld {
	t.Helper()
	w := &seWorld{smWorld: newSmWorld(t, emu, r)}
	for _, fn := range []string{"_Z10CheckRightm5RIGHT", "_Z18GetInventoryWeightm", "_ZN6TSkill3GetEv",
		"_ZN6TSkill11GetProgressEv", "_Z11GetAmbienteRiS_", "_Z12GetSpellbookmPc"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// os textos: alguns objetos de cada tipo, com o texto e quem escreveu
	for n := 0; n < 24; n++ {
		tp := int32(194 + r.IntN(7))
		o := w.place(32000+r.Int32N(24), 32000+r.Int32N(20), 7, tp)
		for _, a := range []item.InstanceAttribute{item.InstanceTextString, item.InstanceEditor} {
			if r.IntN(3) == 0 {
				continue
			}
			w.setAttr(o, a, w.addText(seText(r)))
		}
		w.edits = append(w.edits, o)
		w.objs = append(w.objs, o)
	}
	// o jogador da conexão
	w.player = &creature.Creature{ID: 0x40000200}
	mem := make([]byte, smCrSize)
	binary.LittleEndian.PutUint32(mem[smCrID:], w.player.ID)
	a, err := emu.Alloc(len(mem), mem)
	if err != nil {
		t.Fatal(err)
	}
	w.playerA = a
	for nr := range w.skillA {
		if w.skillA[nr], err = emu.Alloc(spSkillLen, nil); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// seText sorteia um texto (às vezes vazio; até 3.000 bytes).
func seText(r *rand.Rand) string {
	n := []int{0, 1, 5, 40, 199, 200, 201, 3000}[r.IntN(8)]
	return strings.Repeat("abc de.", n/7+1)[:n]
}

// addText guarda o texto dinâmico dos dois lados.
func (w *seWorld) addText(text string) uint32 {
	o := call(w.t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str(text))
	if n := w.st.AddText(text); n != o.EAX {
		w.t.Fatalf("AddDynamicString: Go %d, original %d", n, o.EAX)
	}
	w.same("AddDynamicString", o)
	return o.EAX
}

type seEnv struct {
	smEnv
	w *seWorld
}

func (e seEnv) Player(encode.Sink) *creature.Creature {
	if e.w.noPlayer {
		return nil
	}
	return e.w.player
}
func (e seEnv) CheckRight(id uint32, right int32) bool {
	e.w.sd.log.calls = append(e.w.sd.log.calls, canon(map[string]any{"fn": "CheckRight", "char": id, "right": right}))
	return id == e.w.player.ID && e.w.rights[right]
}
func (e seEnv) InventoryWeight(id uint32) int32 {
	e.w.sd.log.calls = append(e.w.sd.log.calls, canon(map[string]any{"fn": "GetInventoryWeight", "cr": id}))
	return e.w.weight
}
func (e seEnv) Skill(p *creature.Creature, nr int32) encode.SkillView {
	if s := e.w.skills[nr]; p == e.w.player && s != nil {
		return s
	}
	return nil
}
func (e seEnv) MayOpenChannel(uint32) bool               { return false }
func (e seEnv) NumberOfChannels() int32                  { return 0 }
func (e seEnv) ChannelAvailable(int32, uint32) bool      { return false }
func (e seEnv) ChannelName(int32, uint32) (string, bool) { return "", false }
func (e seEnv) Ambiente() (int32, int32)                 { return e.w.ambiente[0], e.w.ambiente[1] }
func (e seEnv) Text(n uint32) (string, bool)             { return e.w.st.Text(n) }
func (e seEnv) Spellbook(uint32) string                  { return e.w.spellbook }
func (e seEnv) PlayerkillingMark(c *creature.Creature, v encode.Viewer) uint8 {
	if e.w.noPlayer {
		return 0
	}
	return e.smEnv.PlayerkillingMark(c, v)
}
func (e seEnv) PartyMark(c *creature.Creature, v encode.Viewer) uint8 {
	if e.w.noPlayer {
		return 0
	}
	return e.smEnv.PartyMark(c, v)
}

// sePrepare sorteia o mapa, o jogador, as habilidades, os direitos, o
// peso, a luz e o livro, e os escreve no emulador.
func (w *seWorld) sePrepare(r *rand.Rand) {
	w.smPrepare(r)
	w.noPlayer = r.IntN(8) == 0
	w.rights = map[int32]bool{66: r.IntN(4) == 0}
	w.weight = r.Int32N(spInvW)
	w.ambiente = [2]int32{r.Int32N(300), r.Int32N(300)}
	w.spellbook = seText(r)
	get, progress := map[string]any{}, map[string]any{}
	mem := make([]byte, 4*spNumSkill)
	for nr := range w.skills {
		w.skills[nr] = nil
		if r.IntN(10) == 0 {
			continue
		}
		v := func() int32 { return []int32{r.Int32N(200), r.Int32N(70000), -r.Int32N(3), r.Int32()}[r.IntN(4)] }
		s := &spSkill{get: v(), progress: r.Int32N(101), max: v(), exp: v()}
		w.skills[nr] = s
		a := w.skillA[nr]
		binary.LittleEndian.PutUint32(mem[4*nr:], a)
		f := make([]byte, spSkillLen)
		binary.LittleEndian.PutUint32(f[spSkillMax:], uint32(s.max))
		binary.LittleEndian.PutUint32(f[spSkillExp:], uint32(s.exp))
		if err := w.emu.Write(a, f); err != nil {
			w.t.Fatal(err)
		}
		get[fmt.Sprint(a)], progress[fmt.Sprint(a)] = uint32(s.get), uint32(s.progress)
	}
	if err := w.emu.Write(w.playerA+spSkills, mem); err != nil {
		w.t.Fatal(err)
	}
	player := w.playerA
	if w.noPlayer {
		player = 0
	}
	pk, party := map[string]any{}, map[string]any{}
	for _, c := range w.cr {
		k := fmt.Sprintf("%d:%d", w.crAddr[c], w.playerA)
		pk[k], party[k] = w.pk[c], w.party[c]
	}
	var rights []string
	if w.rights[66] {
		rights = append(rights, fmt.Sprintf("%d:66", w.player.ID))
	}
	w.smExtra(map[string]any{"ConnPlayer": map[string]any{fmt.Sprint(w.sd.addr[0]): player},
		"PKMark": pk, "PartyMark": party, "CheckRight": append([]string{}, rights...),
		"InventoryWeight": map[string]any{fmt.Sprint(w.player.ID): uint32(w.weight)},
		"SkillGet":        get, "SkillProgress": progress, "Ambiente": w.ambiente[:],
		"Spellbook": map[string]any{fmt.Sprint(w.player.ID): w.spellbook}})
}

func (w *seWorld) seStep(r *rand.Rand, where string) {
	t := w.t
	w.sePrepare(r)
	b := w.sd.bufs[0]
	v := smViewer{connection.Sender{OutBuffer: b, Queue: w.sd.queue}, w.smWorld}
	env := seEnv{smEnv{w.smWorld}, w}
	conn := w.sd.addr[0]
	var o emuclient.Result
	// os erros do mapa (getAttribute, GetDynamicString) na ordem dos outros
	w.log.to = &w.sd.log.errs
	defer func() { w.log.to = nil }()
	if r.IntN(4) == 0 {
		where += " SendRefresh"
		o = call(t, w.emu, "_Z11SendRefreshP11TConnection", conn)
		w.sd.enc.SendRefresh(v, env)
	} else {
		obj := w.edits[r.IntN(len(w.edits))]
		switch r.IntN(6) {
		case 0:
			obj = world.Object(12345678)
		case 1:
			obj = w.objs[r.IntN(len(w.objs))]
		}
		where += fmt.Sprintf(" SendEditText(%d)", obj)
		o = call(t, w.emu, "_Z12SendEditTextP11TConnection6Object", conn, w.objArg(obj))
		w.sd.enc.SendEditText(v, obj, env)
	}
	w.sd.sdCompare(where, o)
}

func TestSendingEditAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 6, 300
	if testing.Short() {
		worlds, ops = 2, 80
	}
	inShards(t, 2, worlds, 10801, 167, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newSeWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.seStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
