package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A thread de escrita (writer.c, fatia 2): as ordens (a saída, a lista dos
// jogadores, as mortes, a punição, a morte do personagem, os amigos, quem
// está online, a gravação e o fim), com as funções de verdade e a criatura
// na memória do emulador (o nível e a vocação são os stubs de TSkill::Get e
// de GetActiveProfession). O teste compara os erros, os ponteiros da fila e
// os dados da ordem (lidos da memória do original).

const wo2CrSize = 0x400

var wo2Starts = []int32{32097, 32360, 32369, 32595, 32649, 32732, 32957, 33194, 33213, 33217, 32000, 33218}

type wo2World struct {
	t     *testing.T
	emu   *emuclient.Client
	q     *filestore.Queues
	errs  []string
	cr    uint32 // a criatura
	pd    uint32 // o PlayerData
	skill uint32
	buf   uint32
	arr   uint32
	prevW int32
	now   time.Time
}

func (w *wo2World) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *wo2World) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *wo2World) u32(a uint32) uint32 { return binary.LittleEndian.Uint32(w.get(a, 4)) }

func (w *wo2World) str(a uint32, s *string) uint32 {
	if s == nil {
		return 0
	}
	w.put(a, append([]byte(*s), 0))
	return a
}

// creature sorteia a criatura e a grava no emulador.
func (w *wo2World) creature(r *rand.Rand) *filestore.Creature {
	c := &filestore.Creature{ID: 0x40000000 + r.Uint32N(1000), Name: cut29(qmName(r)),
		StartX: wo2Starts[r.IntN(len(wo2Starts))], StartY: 31000 + r.Int32N(1000), StartZ: r.Int32N(16),
		Type: []int32{0, 0, 0, 1, 2}[r.IntN(5)], Account: r.Uint32(), HasPlayerData: r.IntN(8) != 0,
		LastLogin: r.Int32(), TutorPoints: r.Int32N(100), Level: r.Int32N(300), Profession: []int32{0, 1, 2, 3, 4, 11, 14}[r.IntN(7)]}
	m := make([]byte, wo2CrSize)
	p := func(off int, v uint32) { binary.LittleEndian.PutUint32(m[off:], v) }
	p(0x4, w.skill)
	p(0x208, c.ID)
	copy(m[0x214:0x214+29], c.Name)
	p(0x264, uint32(c.StartX))
	p(0x268, uint32(c.StartY))
	p(0x26c, uint32(c.StartZ))
	p(0x28c, uint32(c.Type))
	p(0x31c, c.Account)
	if c.HasPlayerData {
		p(0x3ac, w.pd)
		w.put(w.pd+0x24, binary.LittleEndian.AppendUint32(nil, uint32(c.LastLogin)))
	}
	p(0x3cc, uint32(c.TutorPoints))
	w.put(w.cr, m)
	if err := w.emu.QMData(map[string]any{"SkillGet": map[string]any{fmt.Sprint(w.skill): c.Level},
		"Profession": map[string]any{fmt.Sprint(w.cr): c.Profession}}); err != nil {
		w.t.Fatal(err)
	}
	return c
}

func (w *wo2World) step(r *rand.Rand, where string) {
	t := w.t
	if r.IntN(10) == 0 {
		w.q.Running = !w.q.Running
		w.put(wrWriter, binary.LittleEndian.AppendUint32(nil, uint32(b01(w.q.Running))))
	}
	w.now = w.now.Add(time.Duration(r.IntN(1000)) * time.Second)
	if err := w.emu.SetTime(w.now, 0); err != nil {
		t.Fatal(err)
	}
	c := w.creature(r)
	crA := w.cr
	if r.IntN(15) == 0 {
		c, crA = nil, 0
	}
	var o emuclient.Result
	w.prevW = w.q.OrderWrite
	switch k := r.IntN(11); k {
	case 0:
		where += " TerminateWriterOrder"
		o = call(t, w.emu, "_Z20TerminateWriterOrderv")
		w.q.TerminateWriterOrder()
	case 1, 2:
		where += " LogoutOrder"
		o = call(t, w.emu, "_Z11LogoutOrderP7TPlayer", crA)
		w.q.LogoutOrder(c)
	case 3, 4:
		n := r.Int32N(4)
		names := make([]string, n)
		var nb []byte
		a1, a2 := make([]int32, n), make([]int32, n)
		var b1, b2 []uint32
		for i := range names {
			names[i] = cut29(qmName(r))
			b := make([]byte, 30)
			copy(b, names[i])
			nb = append(nb, b...)
			a1[i], a2[i] = r.Int32N(300), r.Int32N(15)
			b1, b2 = append(b1, uint32(a1[i])), append(b2, uint32(a2[i]))
		}
		pn, p1, p2 := w.arr, w.arr+0x200, w.arr+0x300
		w.put(pn, append(nb, 0))
		w.put(p1, u32bytes(b1))
		w.put(p2, u32bytes(b2))
		nulls := r.IntN(8)
		var gn []string = names
		g1, g2 := a1, a2
		if nulls == 0 {
			pn, gn = 0, nil
		} else if nulls == 1 {
			p1, g1 = 0, nil
		} else if nulls == 2 {
			p2, g2 = 0, nil
		}
		if gn != nil && len(gn) == 0 {
			gn = []string{}
		}
		if g1 != nil && len(g1) == 0 {
			g1 = []int32{}
		}
		if g2 != nil && len(g2) == 0 {
			g2 = []int32{}
		}
		if k == 3 {
			where += " PlayerlistOrder"
			o = call(t, w.emu, "_Z15PlayerlistOrderiPcPiS0_", n, pn, p1, p2)
			w.q.PlayerlistOrder(n, gn, g1, g2)
		} else {
			where += " KillStatisticsOrder"
			o = call(t, w.emu, "_Z19KillStatisticsOrderiPcPiS0_", n, pn, p1, p2)
			w.q.KillStatisticsOrder(n, gn, g1, g2)
		}
	case 5:
		where += " PunishmentOrder"
		name, ip, comment := cut29(qmName(r)), []string{"10.0.0.1", "255.255.255.255"}[r.IntN(2)], []string{"", "a comment", strings.Repeat("c", 199)}[r.IntN(3)]
		np, ipp, cp := &name, &ip, &comment
		if r.IntN(10) == 0 {
			np = nil
		}
		if r.IntN(5) == 0 {
			ipp = nil
		}
		if r.IntN(10) == 0 {
			cp = nil
		}
		reason, action, number, sid, ipb := r.Int32N(32), r.Int32N(7), r.Int32N(10), r.Uint32(), r.IntN(2) == 0
		vec := w.arr + 0x400
		o = call(t, w.emu, "_Z15PunishmentOrderP9TCreaturePcS1_iiS1_iP6vectorI18TReportedStatementEmb",
			crA, w.str(w.buf, np), w.str(w.buf+0x40, ipp), reason, action, w.str(w.buf+0x80, cp), number, vec, sid, b01(ipb))
		w.q.PunishmentOrder(c, np, ipp, reason, action, cp, number, vec, sid, ipb)
	case 6:
		where += " CharacterDeathOrder"
		remark := []string{"", "a dragon", strings.Repeat("r", 29)}[r.IntN(3)]
		rp := &remark
		if r.IntN(10) == 0 {
			rp = nil
		}
		level, off, unj := r.Int32N(300), r.Uint32(), r.IntN(2) == 0
		o = call(t, w.emu, "_Z19CharacterDeathOrderP9TCreatureimPcb", crA, level, off, w.str(w.buf, rp), b01(unj))
		w.q.CharacterDeathOrder(c, level, off, rp, unj, int32(w.now.Unix()))
	case 7, 8:
		b := r.Uint32()
		if k == 7 {
			where += " AddBuddyOrder"
			o = call(t, w.emu, "_Z13AddBuddyOrderP9TCreaturem", crA, b)
			w.q.AddBuddyOrder(c, b)
		} else {
			where += " RemoveBuddyOrder"
			o = call(t, w.emu, "_Z16RemoveBuddyOrderP9TCreaturem", crA, b)
			w.q.RemoveBuddyOrder(c, b)
		}
	case 9:
		id := r.Uint32()
		where += " DecrementIsOnlineOrder"
		o = call(t, w.emu, "_Z22DecrementIsOnlineOrderm", id)
		w.q.DecrementIsOnlineOrder(id)
	default:
		where += " SavePlayerDataOrder"
		o = call(t, w.emu, "_Z19SavePlayerDataOrderv")
		w.q.SavePlayerDataOrder()
	}
	w.compare(where, o)
	// a fila não enche: o teste a esvazia de vez em quando
	if w.q.OrderWrite-w.q.OrderRead > 1500 {
		w.q.OrderRead = w.q.OrderWrite
		w.put(wrProtoW+12, binary.LittleEndian.AppendUint32(nil, uint32(w.q.OrderRead)))
	}
}

func u32bytes(v []uint32) []byte {
	b := make([]byte, 4*len(v)+4)
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], x)
	}
	return b
}

// order lê a ordem i do anel do original (o tipo e os dados).
func (w *wo2World) order(i int32) string {
	ob := w.get(wrOrders+uint32(8*(i%2000)), 8)
	typ, p := int32(binary.LittleEndian.Uint32(ob)), binary.LittleEndian.Uint32(ob[4:])
	str := func(a uint32, n int) string { return cString(w.get(a, n)) }
	i32 := func(a uint32) int32 { return int32(w.u32(a)) }
	switch typ {
	case filestore.OrderLogout:
		return fmt.Sprint(typ, w.u32(p), i32(p+4), i32(p+8), i32(p+0xc), i32(p+0x10), str(p+0x14, 20))
	case filestore.OrderPlayerlist, filestore.OrderKillStatistics:
		n := i32(p)
		var names []string
		for j := int32(0); j < n; j++ {
			names = append(names, str(w.u32(p+4)+uint32(30*j), 30))
		}
		var a, b []int32
		for j := int32(0); j < n; j++ {
			a, b = append(a, i32(w.u32(p+8)+uint32(4*j))), append(b, i32(w.u32(p+12)+uint32(4*j)))
		}
		return fmt.Sprint(typ, n, names, a, b)
	case filestore.OrderPunishment:
		return fmt.Sprint(typ, w.u32(p), str(p+4, 30), str(p+0x22, 30), str(p+0x40, 16), i32(p+0x50), i32(p+0x54),
			str(p+0x58, 200), i32(p+0x120), w.u32(p+0x124), w.u32(p+0x128), w.get(p+0x12c, 1)[0] != 0)
	case filestore.OrderCharacterDeath:
		return fmt.Sprint(typ, w.u32(p), i32(p+4), w.u32(p+8), str(p+0xc, 30), w.get(p+0x2a, 1)[0] != 0, i32(p+0x2c))
	case filestore.OrderAddBuddy, filestore.OrderRemoveBuddy:
		return fmt.Sprint(typ, w.u32(p), w.u32(p+4))
	}
	return fmt.Sprint(typ, p)
}

func goOrder(o filestore.Order) string {
	switch d := o.Data.(type) {
	case *filestore.LogoutData:
		return fmt.Sprint(o.Type, d.CharacterID, d.Level, d.Profession, d.LastLogin, d.TutorPoints, d.Residence)
	case *filestore.ListData:
		var names []string
		var a, b []int32
		for j := int32(0); j < d.N; j++ {
			names, a, b = append(names, d.Names[j]), append(a, d.First[j]), append(b, d.Second[j])
		}
		return fmt.Sprint(o.Type, d.N, names, a, b)
	case *filestore.PunishmentData:
		return fmt.Sprint(o.Type, d.GamemasterID, d.Gamemaster, d.Name, d.IP, d.Reason, d.Action, d.Comment, d.Number,
			d.Statements, d.StatementID, d.IPBanishment)
	case *filestore.CharacterDeathData:
		return fmt.Sprint(o.Type, d.CharacterID, d.Level, d.Offender, d.Remark, d.Unjustified, d.Time)
	case *filestore.BuddyData:
		return fmt.Sprint(o.Type, d.Account, d.Buddy)
	case nil:
		return fmt.Sprint(o.Type, 0)
	}
	return fmt.Sprint(o.Type, o.Data)
}

func (w *wo2World) compare(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	for _, x := range o.Output {
		if x[0] == "call" {
			var m map[string]any
			_ = json.Unmarshal([]byte(x[1]), &m)
			t.Fatalf("%s: chamada inesperada %v", where, m)
		}
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.errs = nil
	ow, or := int32(w.u32(wrProtoW+8)), int32(w.u32(wrProtoW+12))
	if ow != w.q.OrderWrite || or != w.q.OrderRead {
		t.Fatalf("%s: a fila Go %d %d, original %d %d", where, w.q.OrderWrite, w.q.OrderRead, ow, or)
	}
	if w.q.OrderWrite > w.prevW { // a ordem desta operação (as outras guardam ponteiros já reaproveitados)
		i := w.q.OrderWrite - 1
		if g, e := goOrder(w.q.Orders[i%2000]), w.order(i); g != e {
			t.Fatalf("%s: ordem\nGo:       %s\noriginal: %s", where, g, e)
		}
	}
}

func TestWriterOrdersAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 2000
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 13001, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv", "_ZN6TSkill3GetEv", "_ZN7TPlayer19GetActiveProfessionEv"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := &wo2World{t: t, emu: emu, now: time.Unix(1147953600+r.Int64N(1e8), 0)}
			var err error
			for _, p := range []*uint32{&w.cr, &w.pd, &w.skill, &w.buf, &w.arr} {
				if *p, err = emu.Alloc(wo2CrSize+0x100, nil); err != nil {
					t.Fatal(err)
				}
			}
			w.put(wrWriter, make([]byte, 4))
			w.put(wrProtoW+8, make([]byte, 8))
			w.q = &filestore.Queues{OrderEmpty: wrSem{}, OrderFull: wrSem{}, Error: func(s string) { w.errs = append(w.errs, s) }}
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
