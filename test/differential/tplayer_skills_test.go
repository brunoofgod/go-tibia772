package differential

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Mais campos do TPlayer e da TPlayerData para a fatia 3b.
const (
	tpSkillBase   = 0x4
	tpPos         = 0x270
	tpRace        = 0x280
	tpDirection   = 0x284
	tpLogoutRound = 0x29c
	tpEarliest    = 0x2a4 // Yell, TradeChannel, Spell, Multiuse
	tpConn        = 0x318
	tpOldState    = 0x3bc
	pdEarliest    = 0x1d10 // Yell, TradeChannel, Spell, Multiuse
	pdTalkFull    = 0x1d20
	pdMuteEnd     = 0x1d24
	pdMutings     = 0x1dc8
)

type tpSkillWorld struct {
	*tpWorld
	skAddr map[*skill.Skill]uint32
	races  skillRaces
}

func newTPSkillWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tpSkillWorld {
	t.Helper()
	return newTPSkillWorldSrv(t, emu, r, mapObjectsSrv)
}

func newTPSkillWorldSrv(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv string) *tpSkillWorld {
	t.Helper()
	w := &tpSkillWorld{tpWorld: newTPWorldSrv(t, emu, r, srv), skAddr: map[*skill.Skill]uint32{}, races: skillRaces{}}
	w.skillRaceData = w.races
	for _, fn := range []string{"_Z14SendPlayerDataP11TConnection", "_Z16SendPlayerSkillsP11TConnection",
		"_Z11SendMessageP11TConnectioniPcz", "_Z23AnnounceChangedCreaturemi", "_Z15SendPlayerStateP11TConnectionh",
		"_Z22DecrementNewbiesOnlinev", "_ZN6vectorI10TSkillDataEclEi"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range w.players {
		a := w.addr[p]
		if r.IntN(6) != 0 {
			p.Connected = true
			w.conn[p] = 0x7000 + uint32(len(w.conn))*16
			w.write(a+tpConn, le32(int32(w.conn[p])))
		}
		p.EarliestLogoutRound = w.round - 5 + r.Uint32N(10)
		w.write(a+tpLogoutRound, le32(int32(p.EarliestLogoutRound)))
		p.OldState = r.Int32N(4)
		w.write(a+tpOldState, le32(p.OldState))
		p.Skills = &skill.Base{Log: w.plog}
		w.sameAll("TSkillBase", p, call(t, emu, "_ZN10TSkillBaseC1Ev", a+tpSkillBase))
		for nr := uint16(0); nr < skill.Count; nr++ {
			o := call(t, emu, "_ZN10TSkillBase8NewSkillEtP9TCreature", a+tpSkillBase, uint32(nr), a)
			p.Skills.NewSkill(nr, p.Owner())
			w.sameAll(fmt.Sprintf("NewSkill(%d)", nr), p, o)
			w.skAddr[p.Skills.Skills[nr]] = w.u32(a + tpSkillBase + 4*uint32(nr))
		}
		if r.IntN(3) == 0 { // os skills 23 e 24 (sem nome) não existem
			for _, nr := range []uint32{23, 24} {
				p.Skills.Skills[nr] = nil
				w.write(a+tpSkillBase+4*nr, le32(0))
			}
		}
	}
	return w
}

// compareSkills confere os 25 skills e a lista de temporizadores de p.
func (w *tpSkillWorld) compareSkills(where string, p *player.Player) {
	t := w.t
	t.Helper()
	a := w.addr[p]
	base, err := w.emu.Read(a+tpSkillBase, sbSize)
	if err != nil {
		t.Fatal(err)
	}
	ptr := func(s *skill.Skill) uint32 {
		if s == nil {
			return 0
		}
		return w.skAddr[s]
	}
	for i := 0; i < skill.Count; i++ {
		if g, e := binary.LittleEndian.Uint32(base[4*i:]), ptr(p.Skills.Skills[i]); g != e {
			t.Fatalf("%s: Skills[%d] Go %#x, original %#x", where, i, e, g)
		}
		if g, e := binary.LittleEndian.Uint32(base[100+4*i:]), ptr(p.Skills.Timers[i]); g != e {
			t.Fatalf("%s: TimerList[%d] Go %#x, original %#x", where, i, e, g)
		}
	}
	if g := binary.LittleEndian.Uint16(base[200:]); g != p.Skills.NTimer {
		t.Fatalf("%s: FirstFreeTimer Go %d, original %d", where, p.Skills.NTimer, g)
	}
	for _, s := range p.Skills.Skills {
		if s == nil {
			continue
		}
		b, err := w.emu.Read(w.skAddr[s], skSize)
		if err != nil {
			t.Fatal(err)
		}
		i := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
		if k := skillVtables[binary.LittleEndian.Uint32(b)]; k != s.Kind {
			t.Fatalf("%s: classe do skill %d Go %d, original %d", where, s.Nr, s.Kind, k)
		}
		got := [...]int32{i(4), i(8), i(20), i(24), i(28), i(32), i(36), i(40), i(44), i(48), i(52), i(56), i(60), i(64), i(68)}
		want := [...]int32{s.DAct, s.MDAct, s.Act, s.Max, s.Min, s.FactorPercent, s.LastLevel, s.NextLevel, s.Delta, s.Exp,
			s.Cycle, s.MaxCycle, s.Count, s.MaxCount, s.AddLevel}
		if got != want {
			t.Fatalf("%s: skill %d Go %v, original %v (DAct MDAct Act Max Min FP Last Next Delta Exp Cycle MaxCycle Count MaxCount AddLevel)",
				where, s.Nr, want, got)
		}
	}
	b, err := w.emu.Read(a, tpSize)
	if err != nil {
		t.Fatal(err)
	}
	u := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
	g := [...]int32{u(tpRace), u(tpDirection), u(tpPos), u(tpPos + 4), u(tpPos + 8), u(tpEarliest), u(tpEarliest + 4),
		u(tpEarliest + 8), u(tpEarliest + 12), u(tpOldState)}
	e := [...]int32{p.Race, p.Direction, p.Position.X, p.Position.Y, p.Position.Z, int32(p.EarliestYellRound),
		int32(p.EarliestTradeChannelRound), int32(p.EarliestSpellTime), int32(p.EarliestMultiuseTime), p.OldState}
	if g != e {
		t.Fatalf("%s: jogador Go %v, original %v (Race Direction Pos Earliest×4 OldState)", where, e, g)
	}
}

// randomSkillData sorteia o que um personagem tem gravado de um skill.
func randomSkillData(r *rand.Rand) player.Skill {
	if r.IntN(6) == 0 {
		return player.Skill{Minimum: player.SkillUnset, Actual: r.Int32N(50)}
	}
	act := r.Int32N(60)
	s := player.Skill{Actual: act, Maximum: []int32{math.MaxInt32, act + 20, act}[r.IntN(3)], Minimum: r.Int32N(4),
		DeltaAct: r.Int32N(5) - 2, MagicDeltaAct: r.Int32N(5) - 2, MaxCycle: r.Int32N(10), AddLevel: r.Int32N(30),
		Experience: r.Int32N(100000), FactorPercent: []int32{1000, 1100, 1500, 2000, 1050}[r.IntN(5)],
		NextLevel: r.Int32N(200000), Delta: []int32{50, 30, 1600, 1}[r.IntN(4)]}
	if r.IntN(3) == 0 {
		s.Cycle, s.Count, s.MaxCount = r.Int32N(12)-3, r.Int32N(3), r.Int32N(3)
	}
	return s
}

// load sorteia dados novos de p e chama LoadData dos dois lados.
func (w *tpSkillWorld) load(where string, p *player.Player) {
	t, r := w.t, w.r
	a := w.addr[p]
	d := &player.Data{Race: []int32{1, 2, 3, 0, 600}[r.IntN(5)],
		OriginalOutfit: player.Outfit{ID: 128 + r.Int32N(15), Colors: [4]byte{1, 2, 3, byte(r.IntN(100))}},
		CurrentOutfit:  player.Outfit{ID: r.Int32N(300) + 1, Colors: [4]byte{5, 6, 7, 8}},
		Profession:     []int32{0, 1, 2, 3, 4, 11, 14}[r.IntN(7)], PlayerkillerEnd: p.Data.PlayerkillerEnd,
		MurderTimestamps: p.Data.MurderTimestamps, EarliestYellRound: r.Uint32(), EarliestTradeChannelRound: r.Uint32(),
		EarliestSpellTime: r.Uint32(), EarliestMultiuseTime: r.Uint32(), TalkBufferFullTime: r.Uint32N(100000),
		MutingEndRound: w.round + r.Uint32N(100), NumberOfMutings: r.Int32N(5)}
	if r.IntN(3) != 0 {
		d.Start = world.Point{X: 32000 + r.Int32N(50), Y: 32000 + r.Int32N(50), Z: 7}
		switch r.IntN(4) { // só um dos dois zerado: vale o x
		case 0:
			d.Start.X = 0
		case 1:
			d.Start.Y = 0
		}
	}
	if r.IntN(3) != 0 {
		d.Position = world.Point{X: 32000 + r.Int32N(50), Y: 32000 + r.Int32N(50), Z: r.Int32N(16)}
	}
	for i := range d.SpellList {
		d.SpellList[i] = r.IntN(5) == 0
	}
	for i := range d.QuestValues {
		if r.IntN(20) == 0 {
			d.QuestValues[i] = r.Int32N(100)
		}
	}
	for i := range d.Skills {
		d.Skills[i] = randomSkillData(r)
		if p.Skills.Skills[i] == nil {
			d.Skills[i].Minimum = player.SkillUnset // o original cairia no skill NULL
		}
	}
	if r.IntN(2) == 0 { // a alma com um temporizador longo (a promoção o refaz)
		d.Skills[skill.NrSoulpoints] = player.Skill{Actual: 50, Maximum: 100, Cycle: 1 + r.Int32N(20), MaxCount: 15,
			Count: r.Int32N(16), FactorPercent: 1000, Delta: 1}
	}
	b := encodePlayerData(d)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
	for i, v := range []int32{d.Start.X, d.Start.Y, d.Start.Z, d.Position.X, d.Position.Y, d.Position.Z} {
		put(pdStart+4*i, uint32(v))
	}
	for i, k := range d.SpellList {
		if k {
			b[pdSpells+i] = 1
		}
	}
	for i, v := range []uint32{d.EarliestYellRound, d.EarliestTradeChannelRound, d.EarliestSpellTime, d.EarliestMultiuseTime} {
		put(pdEarliest+4*i, v)
	}
	put(pdTalkFull, d.TalkBufferFullTime)
	put(pdMuteEnd, d.MutingEndRound)
	put(pdMutings, uint32(d.NumberOfMutings))
	w.write(w.u32(a+tpData), b)
	p.Data = d
	w.raceSkills(d.Race)
	o := call(t, w.emu, "_ZN7TPlayer8LoadDataEv", a)
	p.LoadData(w.races)
	w.sameAll(where+" LoadData", p, o)
	w.compareSkills(where+" LoadData", p)
}

// raceSkills sorteia os skills da raça (de 1 a 511) nos dois lados.
func (w *tpSkillWorld) raceSkills(race int32) {
	t, r := w.t, w.r
	if uint32(race-1) <= 0x1fe { // os skills da raça
		var data []skill.SkillData
		for n := r.IntN(3); n > 0; n-- {
			data = append(data, skill.SkillData{Nr: r.Int32N(23), Actual: r.Int32N(50), Minimum: r.Int32N(3),
				Maximum: []int32{math.MaxInt32, 100}[r.IntN(2)], NextLevel: []int32{50, 100, 1 + r.Int32N(3000)}[r.IntN(3)],
				FactorPercent: []int32{1000, 1100, 1500}[r.IntN(3)], AddLevel: r.Int32N(20)})
		}
		buf := make([]byte, 28*len(data)+4)
		for i, sd := range data {
			for j, v := range []int32{sd.Nr, sd.Actual, sd.Minimum, sd.Maximum, sd.NextLevel, sd.FactorPercent, sd.AddLevel} {
				binary.LittleEndian.PutUint32(buf[28*i+4*j:], uint32(v))
			}
		}
		addr, err := w.emu.Alloc(len(buf), buf)
		if err != nil {
			t.Fatal(err)
		}
		rd := uint32(0x81c4768) + uint32(race)*0x150
		w.write(rd+0x70, le32(int32(len(data))))
		w.write(rd+0x74, le32(int32(addr)))
		w.races[race] = data
	}
}

// sameData confere a TPlayerData gravada por SaveData.
func (w *tpSkillWorld) sameData(where string, p *player.Player) {
	t := w.t
	t.Helper()
	da := w.u32(w.addr[p] + tpData)
	g := decodePlayerData(t, w.emu, da)
	e := *p.Data
	b, err := w.emu.Read(da, pdSize)
	if err != nil {
		t.Fatal(err)
	}
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	g.EarliestYellRound, g.EarliestTradeChannelRound, g.EarliestSpellTime, g.EarliestMultiuseTime =
		u(pdEarliest), u(pdEarliest+4), u(pdEarliest+8), u(pdEarliest+12)
	g.TalkBufferFullTime, g.MutingEndRound, g.NumberOfMutings = u(pdTalkFull), u(pdMuteEnd), int32(u(pdMutings))
	g.Name, g.CharacterID = e.Name, e.CharacterID // não gravados por SaveData
	for _, c := range []struct {
		what string
		g, e any
	}{{"roupas", [2]player.Outfit{g.OriginalOutfit, g.CurrentOutfit}, [2]player.Outfit{e.OriginalOutfit, e.CurrentOutfit}},
		{"posições", [2]world.Point{g.Start, g.Position}, [2]world.Point{e.Start, e.Position}},
		{"vocação", g.Profession, e.Profession}, {"magias", g.SpellList, e.SpellList}, {"quests", g.QuestValues, e.QuestValues},
		{"skills", g.Skills, e.Skills},
		{"tempos", [7]int64{int64(g.EarliestYellRound), int64(g.EarliestTradeChannelRound), int64(g.EarliestSpellTime),
			int64(g.EarliestMultiuseTime), int64(g.TalkBufferFullTime), int64(g.MutingEndRound), int64(g.NumberOfMutings)},
			[7]int64{int64(e.EarliestYellRound), int64(e.EarliestTradeChannelRound), int64(e.EarliestSpellTime),
				int64(e.EarliestMultiuseTime), int64(e.TalkBufferFullTime), int64(e.MutingEndRound), int64(e.NumberOfMutings)}},
	} {
		if fmt.Sprint(c.g) != fmt.Sprint(c.e) {
			t.Fatalf("%s: %s Go %v, original %v", where, c.what, c.e, c.g)
		}
	}
}

func (w *tpSkillWorld) op(r *rand.Rand, where string) {
	t := w.t
	p := w.players[r.IntN(len(w.players))]
	a := w.addr[p]
	switch r.IntN(8) {
	case 0, 1:
		w.load(where, p)
	case 2:
		if r.IntN(10) == 0 { // sem PlayerData
			da, d := w.u32(a+tpData), p.Data
			w.write(a+tpData, le32(0))
			p.Data = nil
			fn := []string{"_ZN7TPlayer8SaveDataEv", "_ZN7TPlayer8LoadDataEv"}[r.IntN(2)]
			o := call(t, w.emu, fn, a)
			if fn == "_ZN7TPlayer8SaveDataEv" {
				p.SaveData()
			} else {
				p.LoadData(w.races)
			}
			w.sameAll(where+" sem PlayerData", p, o)
			w.write(a+tpData, le32(int32(da)))
			p.Data = d
			return
		}
		o := call(t, w.emu, "_ZN7TPlayer8SaveDataEv", a)
		p.SaveData()
		w.sameAll(where+" SaveData", p, o)
		w.sameData(where+" SaveData", p)
	case 3: // um temporizador (veneno, fogo, energia, bebida, escudo, velocidade, alma)
		nr := []uint16{17, 18, 19, 20, 21, 4, 22, 15}[r.IntN(8)]
		c, n, m := r.Int32N(8)-2, r.Int32N(3), r.Int32N(3)
		o := call(t, w.emu, "_ZN10TSkillBase8SetTimerEtiiii", a+tpSkillBase, uint32(nr), int(c), int(n), int(m), -1)
		g := p.Skills.SetTimer(nr, c, n, m, -1)
		if (o.EAX&0xff != 0) != g {
			t.Fatalf("%s SetTimer(%d): Go %v, original %d", where, nr, g, o.EAX&0xff)
		}
		w.sameAll(fmt.Sprintf("%s SetTimer(%d,%d,%d,%d)", where, nr, c, n, m), p, o)
		w.compareSkills(where+" SetTimer", p)
	case 4: // o bônus de velocidade ou um valor (bebida, escudo)
		s := p.Skills.Skills[[]int{4, 20, 21}[r.IntN(3)]]
		v := r.Int32N(5) - 2
		if s.Nr == skill.NrGoStrength {
			o := call(t, w.emu, "_ZN6TSkill8SetMDActEi", w.skAddr[s], int(v))
			s.SetMDAct(v)
			w.sameAll(where+" SetMDAct", p, o)
		} else {
			s.Act = v
			w.write(w.skAddr[s]+20, le32(v))
		}
	case 5:
		if r.IntN(3) == 0 {
			p.EarliestLogoutRound = w.round - 2 + r.Uint32N(4)
			w.write(a+tpLogoutRound, le32(int32(p.EarliestLogoutRound)))
		}
		o := call(t, w.emu, "_ZN7TPlayer10CheckStateEv", a)
		p.CheckState()
		w.sameAll(where+" CheckState", p, o)
		w.compareSkills(where+" CheckState", p)
	case 6:
		if r.IntN(3) == 0 { // a vocação antes
			p.Profession = []uint8{0, 0, 1, 4, 9, 10, 11}[r.IntN(7)]
			w.write(a+tpProf, []byte{p.Profession})
		}
		if r.IntN(2) == 0 { // o temporizador da alma perto de 15
			soul := p.Skills.Skills[skill.NrSoulpoints]
			soul.Cycle, soul.MaxCount, soul.Count = 1+r.Int32N(2), 15, []int32{14, 15, 0, 1}[r.IntN(4)]
			sa := w.skAddr[soul]
			w.write(sa+52, le32(soul.Cycle))
			w.write(sa+60, le32(soul.Count))
			w.write(sa+64, le32(soul.MaxCount))
		}
		prof := []uint8{0, 1, 2, 3, 4, 5, 10, 10, 11, 255}[r.IntN(10)]
		o := call(t, w.emu, "_ZN7TPlayer13SetProfessionEh", a, int(prof))
		p.SetProfession(prof)
		w.sameAll(fmt.Sprintf("%s SetProfession(%d)", where, prof), p, o)
		w.compareSkills(where+" SetProfession", p)
	default:
		w.setRound(w.round + r.Uint32N(5))
		if r.IntN(2) == 0 { // os tempos mudam no jogo (a fala, as magias)
			p.EarliestYellRound, p.EarliestTradeChannelRound = r.Uint32(), r.Uint32()
			p.EarliestSpellTime, p.EarliestMultiuseTime = r.Uint32(), r.Uint32()
			for i, v := range []uint32{p.EarliestYellRound, p.EarliestTradeChannelRound, p.EarliestSpellTime, p.EarliestMultiuseTime} {
				w.write(a+tpEarliest+4*uint32(i), le32(int32(v)))
			}
		}
	}
}

func TestTPlayerSkillsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 4, worlds, 221, 222, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTPSkillWorld(t, emu, r)
			for n := 0; n < 150; n++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
