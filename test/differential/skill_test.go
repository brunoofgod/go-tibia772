package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Uma criatura falsa na memória do emulador: só os campos que crskill.c lê.
const (
	crSize   = 0x400
	crBase   = 0x4   // TSkillBase
	crCombat = 0xd0  // TCombat
	crID     = 0x208 // ID
	crName   = 0x214 // Name
	crType   = 0x28c // tipo (0 = jogador)
	crConn   = 0x318 // Connection
	skSize   = 72    // sizeof(TSkill)
	sbSize   = 204   // sizeof(TSkillBase)
)

// skillVtables leva o vptr (vtable + 8) à classe.
var skillVtables = map[uint32]skill.Kind{
	0x081282c8: skill.Plain, 0x08128268: skill.Level, 0x08128208: skill.Probe,
	0x08127f08: skill.Hitpoints, 0x08127ea8: skill.Mana, 0x08127de8: skill.GoStrength,
	0x08127d88: skill.CarryStrength, 0x08127e48: skill.Soulpoints, 0x08128028: skill.Fed,
	0x08127f68: skill.Light, 0x08127fc8: skill.Illusion, 0x08128148: skill.Poison,
	0x081280e8: skill.Burning, 0x08128088: skill.Energy,
}

// Os métodos virtuais, pelo deslocamento na vtable.
const (
	vSet = 0x8 + 4*iota
	vIncrease
	vDecrease
	vGetExpForLevel
	vAdvance
	vChangeSkill
	vProbeValue
	vProbe
	vProcess
	vSetTimer
	vDelTimer
	vTimerValue
	vJump
	vEvent
	vReset
)

type skillLog struct{ msgs []string }

func (l *skillLog) Error(text string) { l.msgs = append(l.msgs, text) }

// skillOwner é a criatura dos dois lados; sem dono (master = false), os
// skills têm Master NULL.
type skillOwner struct {
	w      *skillWorld
	base   *skill.Base
	addr   uint32 // a criatura no emulador
	master bool
	player bool
	name   string
	id     uint32
	conn   uint32
}

func (o *skillOwner) Skills() *skill.Base { return o.base }
func (o *skillOwner) IsPlayer() bool      { return o.player }
func (o *skillOwner) Name() string        { return o.name }
func (o *skillOwner) CheckState()         { o.w.rec("CheckState cr=%d", o.addr) }
func (o *skillOwner) SendPlayerData()     { o.w.rec("SendPlayerData conn=%d", o.conn) }
func (o *skillOwner) SendPlayerSkills()   { o.w.rec("SendPlayerSkills conn=%d", o.conn) }
func (o *skillOwner) SendMessage(mode int, text string) {
	o.w.rec("SendMessage conn=%d mode=%d text=%q", o.conn, mode, text)
}
func (o *skillOwner) AnnounceChanged(kind int) {
	o.w.rec("AnnounceChangedCreature id=%d kind=%d", o.id, kind)
}
func (o *skillOwner) CheckCombatValues() { o.w.rec("CheckCombatValues combat=%d", o.addr+crCombat) }

// owner é o Master dos skills (nil sem dono).
func (o *skillOwner) owner() skill.Owner {
	if !o.master {
		return nil
	}
	return o
}

type skillWorld struct {
	t      *testing.T
	emu    *emuclient.Client
	r      *rand.Rand
	rnd    *glibcrand.Source
	log    *skillLog
	calls  []string
	owners []*skillOwner
	addr   map[*skill.Skill]uint32
}

func (w *skillWorld) rec(format string, args ...any) {
	w.calls = append(w.calls, fmt.Sprintf(format, args...))
}

// origCalls traduz o stream "call" do original para o formato de rec.
func origCalls(t *testing.T, o emuclient.Result) []string {
	var out []string
	for _, x := range o.Output {
		if x[0] != "call" {
			continue
		}
		var c map[string]any
		if err := json.Unmarshal([]byte(x[1]), &c); err != nil {
			t.Fatal(err)
		}
		n := func(k string) int64 { return int64(c[k].(float64)) }
		switch c["fn"] {
		case "CheckState":
			out = append(out, fmt.Sprintf("CheckState cr=%d", n("cr")))
		case "SendPlayerData", "SendPlayerSkills":
			out = append(out, fmt.Sprintf("%s conn=%d", c["fn"], n("conn")))
		case "SendMessage":
			out = append(out, fmt.Sprintf("SendMessage conn=%d mode=%d text=%q", n("conn"), n("mode"), c["text"]))
		case "AnnounceChangedCreature":
			out = append(out, fmt.Sprintf("AnnounceChangedCreature id=%d kind=%d", n("id"), n("kind")))
		case "CheckCombatValues":
			out = append(out, fmt.Sprintf("CheckCombatValues combat=%d", n("combat")))
		default:
			t.Fatalf("chamada inesperada: %s", x[1])
		}
	}
	return out
}

func (w *skillWorld) read(addr uint32, n int) []byte {
	b, err := w.emu.Read(addr, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *skillWorld) write(addr uint32, b []byte) {
	if err := w.emu.Write(addr, b); err != nil {
		w.t.Fatal(err)
	}
}

// same compara as chamadas e os erros desde a última vez.
func (w *skillWorld) same(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	if got := origCalls(t, o); strings.Join(got, "|") != strings.Join(w.calls, "|") {
		t.Fatalf("%s: chamadas Go %q, original %q", where, w.calls, got)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.log.msgs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.log.msgs, o.Errors())
	}
	w.calls, w.log.msgs = nil, nil
}

// compareSkill confere os campos e a classe de s com o objeto do original.
func (w *skillWorld) compareSkill(where string, o *skillOwner, s *skill.Skill) {
	t := w.t
	t.Helper()
	b := w.read(w.addr[s], skSize)
	i := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
	if k, ok := skillVtables[binary.LittleEndian.Uint32(b)]; !ok || k != s.Kind {
		t.Fatalf("%s: classe Go %d, original vptr %#x", where, s.Kind, binary.LittleEndian.Uint32(b))
	}
	master := uint32(0)
	if s.Master != nil {
		master = o.addr
	}
	got := [...]int32{i(4), i(8), int32(binary.LittleEndian.Uint16(b[12:])), i(16), i(20), i(24), i(28), i(32), i(36),
		i(40), i(44), i(48), i(52), i(56), i(60), i(64), i(68)}
	want := [...]int32{s.DAct, s.MDAct, int32(s.Nr), int32(master), s.Act, s.Max, s.Min, s.FactorPercent, s.LastLevel,
		s.NextLevel, s.Delta, s.Exp, s.Cycle, s.MaxCycle, s.Count, s.MaxCount, s.AddLevel}
	if got != want {
		t.Fatalf("%s: skill %d Go %v, original %v (DAct MDAct Nr Master Act Max Min FP Last Next Delta Exp Cycle MaxCycle Count MaxCount AddLevel)",
			where, s.Nr, want, got)
	}
}

// compareBase confere os ponteiros dos skills e a lista de temporizadores.
func (w *skillWorld) compareBase(where string, o *skillOwner) {
	t := w.t
	t.Helper()
	b := w.read(o.addr+crBase, sbSize)
	ptr := func(s *skill.Skill) uint32 {
		if s == nil {
			return 0
		}
		return w.addr[s]
	}
	for i := 0; i < skill.Count; i++ {
		if g, e := binary.LittleEndian.Uint32(b[4*i:]), ptr(o.base.Skills[i]); g != e {
			t.Fatalf("%s: Skills[%d] Go %#x, original %#x", where, i, e, g)
		}
		if g, e := binary.LittleEndian.Uint32(b[100+4*i:]), ptr(o.base.Timers[i]); g != e {
			t.Fatalf("%s: TimerList[%d] Go %#x, original %#x", where, i, e, g)
		}
	}
	if g := binary.LittleEndian.Uint16(b[200:]); g != o.base.NTimer {
		t.Fatalf("%s: FirstFreeTimer Go %d, original %d", where, o.base.NTimer, g)
	}
}

func (w *skillWorld) compareAll(where string) {
	for _, o := range w.owners {
		w.compareBase(where, o)
		for _, s := range o.base.Skills {
			if s != nil {
				w.compareSkill(where, o, s)
			}
		}
	}
}

// newSkill cria (ou recria) o skill nr dos dois lados.
func (w *skillWorld) newSkill(o *skillOwner, nr uint16) {
	master := uint32(0)
	if o.master {
		master = o.addr
	}
	r := call(w.t, w.emu, "_ZN10TSkillBase8NewSkillEtP9TCreature", o.addr+crBase, uint32(nr), master)
	ok := o.base.NewSkill(nr, o.owner())
	where := fmt.Sprintf("NewSkill(%d)", nr)
	if (r.EAX&0xff != 0) != ok {
		w.t.Fatalf("%s: Go %v, original %d", where, ok, r.EAX)
	}
	w.same(where, r)
	if ok {
		w.addr[o.base.Skills[nr]] = binary.LittleEndian.Uint32(w.read(o.addr+crBase+4*uint32(nr), 4))
	}
}

func newSkillWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand, seed uint32) *skillWorld {
	t.Helper()
	if err := emu.Seed(seed); err != nil {
		t.Fatal(err)
	}
	w := &skillWorld{t: t, emu: emu, r: r, rnd: glibcrand.New(seed), log: &skillLog{}, addr: map[*skill.Skill]uint32{}}
	for k, kind := range []struct{ master, player bool }{{true, true}, {true, false}, {false, false}} {
		o := &skillOwner{w: w, master: kind.master, player: kind.player, base: &skill.Base{Log: w.log},
			name: []string{"Hagbard", "a rotworm", ""}[k] + skillWord(r), id: 0x40000000 + r.Uint32N(1000), conn: 0x7000 + uint32(k)*16}
		mem := make([]byte, crSize)
		binary.LittleEndian.PutUint32(mem[crID:], o.id)
		copy(mem[crName:crName+29], o.name)
		if !o.player {
			binary.LittleEndian.PutUint32(mem[crType:], 1)
		}
		binary.LittleEndian.PutUint32(mem[crConn:], o.conn)
		addr, err := emu.Alloc(crSize, mem)
		if err != nil {
			t.Fatal(err)
		}
		o.addr = addr
		w.same("TSkillBase", call(t, emu, "_ZN10TSkillBaseC1Ev", addr+crBase))
		for nr := uint16(0); nr < skill.Count; nr++ {
			w.newSkill(o, nr)
		}
		w.owners = append(w.owners, o)
		for _, s := range o.base.Skills { // AddLevel, Max etc. de todos
			w.load(s)
		}
	}
	w.compareAll("início")
	return w
}

func skillWord(r *rand.Rand) string {
	return []string{"", " Grim", " of Venore", "ä"}[r.IntN(4)]
}

// slice1 diz se todos os métodos virtuais da classe já estão portados (as
// outras sobrescrevem Set, SetTimer, Event etc., que são da fatia 2).
func slice1(k skill.Kind) bool { return k == skill.Plain || k == skill.Level || k == skill.Probe }

// setFree diz se Set é o de TSkill.
func setFree(k skill.Kind) bool {
	switch k {
	case skill.Hitpoints, skill.Mana, skill.CarryStrength, skill.Soulpoints:
		return false
	}
	return true
}

// virt chama o método virtual off do objeto s no original.
func (w *skillWorld) virt(s *skill.Skill, off uint32, args ...any) emuclient.Result {
	a := w.addr[s]
	fn := binary.LittleEndian.Uint32(w.read(binary.LittleEndian.Uint32(w.read(a, 4))+off, 4))
	return call(w.t, w.emu, fmt.Sprintf("0x%x", fn), append([]any{a}, args...)...)
}

// level é um nível razoável para a classe (os laços de Increase e Decrease
// andam um nível por vez).
func (w *skillWorld) level(s *skill.Skill) int32 {
	r := w.r
	switch s.Kind {
	case skill.Level:
		if r.IntN(20) == 0 {
			return 495 + r.Int32N(10)
		}
		return r.Int32N(120) - 1
	case skill.Probe:
		return s.Min - 2 + r.Int32N(120)
	}
	return []int32{0, 1, 5, 100, -3, math.MaxInt32, math.MinInt32, r.Int32()}[r.IntN(8)]
}

func (w *skillWorld) factor() int32 {
	r := w.r
	return []int32{1000, 1100, 1200, 1500, 2000, 1050, 1049, 1001, 1020, 999, 500, 3000, -7,
		1000 + r.Int32N(3000)}[r.IntN(14)]
}

func (w *skillWorld) delta() int32 {
	r := w.r
	return []int32{50, 1, 30, 1600, 400, 0, -5, 1 + r.Int32N(5000)}[r.IntN(8)]
}

// clone é uma cópia de s sem efeitos (para prever o que o original fará).
func clone(s *skill.Skill) *skill.Skill {
	c := *s
	c.Log = &skillLog{}
	if c.Master != nil {
		c.Master = nil
	}
	return &c
}

// safeAmount diz se Increase/Decrease(n) termina logo no original: a
// experiência alcançada fica a poucos níveis, e sem dono não chega ao
// estouro (que lê o nome do dono nulo).
func (w *skillWorld) safeAmount(s *skill.Skill, n int32, inc bool) bool {
	if s.Kind != skill.Level && s.Kind != skill.Probe {
		return true
	}
	if n < 0 {
		return true
	}
	c := clone(s)
	if c.Delta <= 0 || c.Act > 600 || c.Act < c.Min-3 {
		return false
	}
	if !inc {
		return c.Act-c.Min < 600
	}
	exp := c.Exp + n
	if exp < c.NextLevel { // não entra no laço
		return true
	}
	// a cada volta, NextLevel = GetExpForLevel(Act+k), k = 2, 3...
	for k := int32(2); k <= 61; k++ {
		g := c.GetExpForLevel(c.Act + k)
		if g < 0 {
			return s.Master != nil
		}
		if g > exp {
			return true
		}
	}
	return false
}

// amount é uma quantidade de experiência; muitas vezes a que falta para
// um ou alguns níveis.
func (w *skillWorld) amount(s *skill.Skill) int32 {
	r := w.r
	switch r.IntN(5) {
	case 2: // um pouco mais que a experiência (Decrease: "zu gross")
		return s.Exp + 1 + r.Int32N(1000)
	case 0:
		return s.NextLevel - s.Exp + r.Int32N(3) - 1
	case 1:
		return clone(s).GetExpForLevel(s.Act+1+r.Int32N(4)) - s.Exp
	}
	return []int32{0, 1, 2, 10, 100, 1000, 50000, -1, r.Int32N(10000000), 1 << 30}[r.IntN(10)]
}

// load põe valores sorteados pelo Load dos dois lados.
func (w *skillWorld) load(s *skill.Skill) {
	r := w.r
	min := int32(0)
	if s.Kind == skill.Probe && r.IntN(3) == 0 {
		min = []int32{10, 1, -2, 50}[r.IntN(4)]
	}
	tmp := clone(s)
	tmp.Min = min
	tmp.FactorPercent, tmp.Delta = w.factor(), w.delta()
	if r.IntN(10) == 0 {
		tmp.Delta = 1 + r.Int32N(100)
	}
	act := w.level(tmp)
	next := tmp.GetExpForLevel(act + 1)
	last := tmp.GetExpForLevel(act)
	exp := last
	if next > last {
		exp = last + int32(r.Int64N(int64(next-last)))
	}
	if r.IntN(8) == 0 {
		exp, next = r.Int32N(1<<20), r.Int32()
	}
	if r.IntN(12) == 0 { // o limite do "zu gross" e o Exp negativo do Decrease
		exp = []int32{100000, 100001, math.MinInt32 + r.Int32N(1000)}[r.IntN(3)]
	}
	max := []int32{math.MaxInt32, act + r.Int32N(50), act, 0}[r.IntN(4)]
	cycle, count, maxCount := int32(0), int32(0), int32(0)
	if slice1(s.Kind) && r.IntN(3) == 0 {
		cycle, count, maxCount = r.Int32N(12)-4, r.Int32N(3), r.Int32N(3)
	}
	args := []int32{act, max, min, r.Int32N(5) - 2, r.Int32N(5) - 2, cycle, r.Int32N(30), count, maxCount,
		r.Int32N(30), exp, tmp.FactorPercent, next, tmp.Delta}
	o := w.virtAddr(s, "_ZN6TSkill4LoadEiiiiiiiiiiiiii", args)
	s.Load(args[0], args[1], args[2], args[3], args[4], args[5], args[6], args[7], args[8], args[9], args[10],
		args[11], args[12], args[13])
	w.same(fmt.Sprintf("Load%v", args), o)
}

func (w *skillWorld) virtAddr(s *skill.Skill, fn string, args []int32) emuclient.Result {
	all := []any{w.addr[s]}
	for _, a := range args {
		all = append(all, a)
	}
	return call(w.t, w.emu, fn, all...)
}

// step faz uma operação sorteada num skill sorteado.
func (w *skillWorld) step(i int) {
	t, r := w.t, w.r
	o := w.owners[r.IntN(len(w.owners))]
	nr := uint16(r.IntN(skill.Count))
	if r.IntN(3) != 0 { // mais nível e skills de luta
		nr = []uint16{0, 0, 1, 6, 7, 8, 9, 10, 11, 13, 12, 20}[r.IntN(12)]
	}
	s := o.base.Skills[nr]
	k := s.Kind
	where := fmt.Sprintf("#%d %s skill %d", i, []string{"jogador", "monstro", "sem dono"}[w.ownerIndex(o)], nr)
	i32 := func(res emuclient.Result) int32 { return res.EAXI32 }
	b8 := func(res emuclient.Result) bool { return res.EAX&0xff != 0 }
	checkI := func(what string, g int32, res emuclient.Result) {
		t.Helper()
		if g != i32(res) {
			t.Fatalf("%s %s: Go %d, original %d", where, what, g, i32(res))
		}
		w.same(where+" "+what, res)
	}
	checkB := func(what string, g bool, res emuclient.Result) {
		t.Helper()
		if g != b8(res) {
			t.Fatalf("%s %s: Go %v, original %v", where, what, g, b8(res))
		}
		w.same(where+" "+what, res)
	}
	switch op := r.IntN(30); {
	case op < 4:
		w.load(s)
	case op == 4:
		outs := make([]any, 14)
		for j := range outs {
			outs[j] = emuclient.Out("i32")
		}
		res := call(t, w.emu, "_ZN6TSkill4SaveERiS0_S0_S0_S0_S0_S0_S0_S0_S0_S0_S0_S0_S0_", append([]any{w.addr[s]}, outs...)...)
		got := s.Save()
		for j := range got {
			if int64(got[j]) != res.OutInt(j) {
				t.Fatalf("%s Save[%d]: Go %d, original %d", where, j, got[j], res.OutInt(j))
			}
		}
		w.same(where+" Save", res)
	case op == 5 && k != skill.Poison:
		res := w.virt(s, vReset)
		s.Reset()
		w.same(where+" Reset", res)
	case op == 6:
		checkI("Get", s.Get(), call(t, w.emu, "_ZN6TSkill3GetEv", w.addr[s]))
	case op == 7:
		if r.IntN(3) == 0 { // Last qualquer, para os erros de GetProgress
			s.LastLevel = []int32{s.Exp + 1, s.NextLevel - 1, math.MinInt32, r.Int32()}[r.IntN(4)]
			w.write(w.addr[s]+36, le32(s.LastLevel))
		}
		checkI("GetProgress", s.GetProgress(), call(t, w.emu, "_ZN6TSkill11GetProgressEv", w.addr[s]))
	case op == 8:
		v := r.Int32N(7) - 3
		res := call(t, w.emu, "_ZN6TSkill8SetMDActEi", w.addr[s], v)
		s.SetMDAct(v)
		w.same(where+" SetMDAct", res)
	case op == 9 && setFree(k):
		v := w.level(s)
		res := w.virt(s, vSet, v)
		s.Set(v)
		w.same(fmt.Sprintf("%s Set(%d)", where, v), res)
	case op == 10 && setFree(k):
		d := r.Int32N(11) - 5
		if k != skill.Level && k != skill.Probe && r.IntN(4) == 0 {
			d = r.Int32()
		}
		res := call(t, w.emu, "_ZN6TSkill6ChangeEi", w.addr[s], d)
		s.Change(d)
		w.same(fmt.Sprintf("%s Change(%d)", where, d), res)
	case op == 11:
		res := call(t, w.emu, "_ZN6TSkill5CheckEv", w.addr[s])
		s.Check()
		w.same(where+" Check", res)
	case op == 12 && slice1(k):
		checkB("Process", s.Process(), w.virt(s, vProcess))
	case op == 13 && slice1(k):
		a, b, c, d := r.Int32N(12)-4, r.Int32N(4), r.Int32N(4), r.Int32()
		checkB(fmt.Sprintf("SetTimer(%d,%d,%d)", a, b, c), s.SetTimer(a, b, c, d), w.virt(s, vSetTimer, a, b, c, d))
	case op == 14:
		checkB("DelTimer", s.DelTimer(), w.virt(s, vDelTimer))
	case op == 15 && k != skill.Soulpoints:
		checkI("TimerValue", s.TimerValue(), w.virt(s, vTimerValue))
	case op == 16 && slice1(k):
		n := r.Int32N(3) - 1
		res := w.virt(s, vEvent, n)
		s.Event(n)
		w.same(where+" Event", res)
	case op == 17:
		n := r.Int32N(7) - 3
		checkB(fmt.Sprintf("Jump(%d)", n), s.Jump(n), w.virt(s, vJump, n))
	case op <= 20:
		inc := op != 20
		n := w.amount(s)
		if !inc && r.IntN(2) == 0 { // o limite do "zu gross" e o Exp negativo que estoura
			switch r.IntN(3) {
			case 0:
				s.Exp, n = 100000, 100001
			case 1:
				s.Exp, n = 100001, 100002
			default:
				s.Exp, n = math.MinInt32+r.Int32N(1000), 1<<30+r.Int32N(1<<30)
			}
			w.write(w.addr[s]+48, le32(s.Exp))
		}
		if !w.safeAmount(s, n, inc) {
			return
		}
		name, off := "Increase", uint32(vIncrease)
		if !inc {
			name, off = "Decrease", vDecrease
		}
		res := w.virt(s, off, n)
		if inc {
			s.Increase(n)
		} else {
			s.Decrease(n)
		}
		w.same(fmt.Sprintf("%s %s(%d)", where, name, n), res)
	case op == 21:
		l := w.level(s)
		if r.IntN(4) == 0 {
			l = []int32{0, -1, 501, 500, math.MaxInt32, math.MinInt32, r.Int32()}[r.IntN(7)]
		}
		checkI(fmt.Sprintf("GetExpForLevel(%d)", l), s.GetExpForLevel(l), w.virt(s, vGetExpForLevel, l))
	case op == 22:
		n := r.Int32N(7) - 3
		res := w.virt(s, vAdvance, n)
		s.Advance(n)
		w.same(fmt.Sprintf("%s Advance(%d)", where, n), res)
	case op == 23:
		fp, d := w.factor(), w.delta()
		if r.IntN(6) == 0 { // valor enorme: as potências estouram
			s.Act = []int32{r.Int32(), 20000, 1500, 3000, 9000, math.MaxInt32, -r.Int32()}[r.IntN(7)]
			w.write(w.addr[s]+20, le32(s.Act))
			if r.IntN(2) == 0 { // finito enorme vezes 0 é 0; infinito vezes 0 é NaN
				fp, d = 2000+r.Int32N(2000), 0
			}
		} else if r.IntN(6) == 0 {
			fp, d = r.Int32(), r.Int32()-r.Int32()
		}
		res := w.virt(s, vChangeSkill, fp, d)
		s.ChangeSkill(fp, d)
		w.same(fmt.Sprintf("%s ChangeSkill(%d,%d)", where, fp, d), res)
	case op == 24:
		v := []int32{0, 1, 7, 100, -20, r.Int32N(5000)}[r.IntN(6)]
		inc := r.IntN(2) == 0
		if inc && !w.safeAmount(s, 1, true) {
			return
		}
		checkI(fmt.Sprintf("ProbeValue(%d,%v)", v, inc), s.ProbeValue(w.rnd, v, inc), w.virt(s, vProbeValue, v, b2i(inc)))
	case op == 25:
		a := []int32{0, 1, 10, 100, s.Act + 1, -7, r.Int32N(200)}[r.IntN(7)]
		b := r.Int32N(120) - 10
		inc := r.IntN(2) == 0
		if inc && !w.safeAmount(s, 1, true) {
			return
		}
		checkB(fmt.Sprintf("Probe(%d,%d,%v)", a, b, inc), s.Probe(w.rnd, a, b, inc), w.virt(s, vProbe, a, b, b2i(inc)))
	case op == 26:
		n := nr
		if r.IntN(10) == 0 {
			n = uint16(skill.Count + r.IntN(3))
		}
		if n < skill.Count && !slice1(o.base.Skills[n].Kind) {
			return
		}
		a, b, c, d := r.Int32N(12)-4, r.Int32N(4), r.Int32N(4), r.Int32()
		res := call(t, w.emu, "_ZN10TSkillBase8SetTimerEtiiii", o.addr+crBase, uint32(n), a, b, c, d)
		checkB(fmt.Sprintf("TSkillBase::SetTimer(%d,%d,%d,%d)", n, a, b, c), o.base.SetTimer(n, a, b, c, d), res)
	case op == 27:
		n := nr
		if r.IntN(10) == 0 {
			n = uint16(skill.Count + r.IntN(3))
		}
		res := call(t, w.emu, "_ZN10TSkillBase8DelTimerEt", o.addr+crBase, uint32(n))
		o.base.DelTimer(n)
		w.same(fmt.Sprintf("%s TSkillBase::DelTimer(%d)", where, n), res)
	case op == 28:
		res := call(t, w.emu, "_ZN10TSkillBase13ProcessSkillsEv", o.addr+crBase)
		o.base.ProcessSkills()
		w.same(where+" ProcessSkills", res)
	case op == 29:
		n := nr
		if r.IntN(10) == 0 {
			n = uint16(skill.Count + r.IntN(3))
		}
		w.newSkill(o, n)
	default:
		return
	}
	w.compareBase(where, o)
	w.compareSkill(where, o, o.base.Skills[nr])
	if k == skill.Level { // o Jump do nível mexe em vida, mana, velocidade e capacidade
		for _, n := range []int{skill.NrHitpoints, skill.NrMana, skill.NrGoStrength, skill.NrCarry} {
			w.compareSkill(where, o, o.base.Skills[n])
		}
	}
}

func (w *skillWorld) ownerIndex(o *skillOwner) int {
	for i, x := range w.owners {
		if x == o {
			return i
		}
	}
	return -1
}

func b2i(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

func TestSkillsAgainstOriginal(t *testing.T) {
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(77, 78))
	for _, fn := range []string{"_ZN7TPlayer10CheckStateEv", "_Z14SendPlayerDataP11TConnection",
		"_Z16SendPlayerSkillsP11TConnection", "_Z11SendMessageP11TConnectioniPcz", "_Z23AnnounceChangedCreaturemi",
		"_ZN7TCombat17CheckCombatValuesEv"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("GetSkillByName", func(t *testing.T) {
		names := []string{"level", "magiclevel", "hitpoints", "mana", "gostrength", "carrystrength", "shielding",
			"distancefighting", "swordfighting", "clubfighting", "axefighting", "fistfighting", "magicdefense",
			"fishing", "eating", "shining", "illusion", "poison", "burning", "energy", "drunken", "manashield",
			"soulpoints", "Level", "", "levels", "leve", "soul", "MANA", "fist fighting", "poison\x01"}
		for _, n := range names {
			o := call(t, emu, "_Z14GetSkillByNamePc", emuclient.Str(n))
			if g := skill.GetSkillByName(n); int32(g) != o.EAXI32 {
				t.Fatalf("GetSkillByName(%q): Go %d, original %d", n, g, o.EAXI32)
			}
		}
	})

	t.Run("Skills", func(t *testing.T) {
		worlds, steps := 80, 150
		if testing.Short() {
			worlds = 8
		}
		for k := 0; k < worlds; k++ {
			w := newSkillWorld(t, emu, r, r.Uint32())
			for i := 0; i < steps; i++ {
				w.step(i)
			}
			w.compareAll(fmt.Sprintf("mundo %d", k))
			for _, o := range w.owners {
				res := call(t, emu, "_ZN10TSkillBaseD1Ev", o.addr+crBase)
				o.base.Destroy()
				w.same(fmt.Sprintf("mundo %d ~TSkillBase", k), res)
			}
		}
	})
}
