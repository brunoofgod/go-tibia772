package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A thread de escrita (writer.c, fatia 3): o processamento das ordens (a
// saída, a lista dos jogadores, as mortes, a punição, a morte do
// personagem, os amigos, quem está online) e o laço da thread, com as
// consultas do QueryManager, GetBanishmentReason, SavePlayerPoolSlots,
// print e Log registrados no emulador. O teste compara as chamadas (em
// ordem), os erros e as respostas que voltam ao jogo.

const (
	wo3QM       = 0x8127950
	wo3StmtSize = 0x114
)

var wo3Residences = []string{"Thais", "Carlin", "Rookgaard", "Unknown", "Ab'Dendriel", ""}

var wo3Keys = map[string]int{ // as sequências das consultas e o intervalo dos valores
	"logoutGameRet": 3, "createPlayerlistRet": 3, "PlayerlistRecord": 2, "logKilledCreaturesRet": 3,
	"setNotationRet": 4, "NotationNumber": 1000, "setNamelockRet": 6, "banishAccountRet": 5,
	"BanishFinal": 2, "BanishDays": 40, "BanishNumber": 1000, "reportStatementRet": 4,
	"banishIPAddressRet": 4, "logCharacterDeathRet": 3, "addBuddyRet": 3, "removeBuddyRet": 3,
	"decrementIsOnlineRet": 3,
}

type wo3World struct {
	t     *testing.T
	emu   *emuclient.Client
	q     *filestore.Queues
	errs  []string
	calls []string
	seq   map[string][]int64
	stmts map[uint32][]filestore.Statement
	prevR int32
}

func (w *wo3World) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *wo3World) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *wo3World) u32(a uint32) uint32 { return binary.LittleEndian.Uint32(w.get(a, 4)) }

func (w *wo3World) alloc(b []byte) uint32 {
	a, err := w.emu.Alloc(len(b)+4, b)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func (w *wo3World) pop(key string) int64 {
	s := w.seq[key]
	if len(s) == 0 {
		return 0
	}
	w.seq[key] = s[1:]
	return s[0]
}

// l1runes leva os bytes a runas, como o emulador manda os textos no JSON.
func l1runes(s string) string {
	r := make([]rune, len(s))
	for i := 0; i < len(s); i++ {
		r[i] = rune(s[i])
	}
	return string(r)
}

func canonJSON(t *testing.T, b []byte) string {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(v)
	return string(out)
}

func (w *wo3World) rec(m map[string]any) {
	for k, v := range m {
		switch x := v.(type) {
		case string:
			m[k] = l1runes(x)
		case []string:
			if x != nil {
				y := make([]string, len(x))
				for i := range x {
					y[i] = l1runes(x[i])
				}
				m[k] = y
			}
		}
	}
	b, _ := json.Marshal(m)
	w.calls = append(w.calls, canonJSON(w.t, b))
}

// wo3QMFake é o QueryManager do lado Go: registra como o stub e devolve as
// mesmas sequências.
type wo3QMFake struct{ w *wo3World }

func i32s(v []uint32) []int32 {
	out := make([]int32, len(v))
	for i, x := range v {
		out[i] = int32(x)
	}
	return out
}

func (f wo3QMFake) LogoutGame(id uint32, level int32, prof, res string, login, tutor int32) int32 {
	f.w.rec(map[string]any{"fn": "logoutGame", "id": id, "level": level, "prof": prof, "res": res, "login": login, "tutor": tutor})
	return int32(f.w.pop("logoutGameRet"))
}

func (f wo3QMFake) CreatePlayerlist(n int32, names []string, levels []int32, profs []string, record *bool) int32 {
	f.w.rec(map[string]any{"fn": "createPlayerlist", "n": n, "names": names, "levels": levels, "profs": profs})
	*record = f.w.pop("PlayerlistRecord")&0xff != 0
	return int32(f.w.pop("createPlayerlistRet"))
}

func (f wo3QMFake) LogKilledCreatures(n int32, names []string, killed, killers []int32) int32 {
	f.w.rec(map[string]any{"fn": "logKilledCreatures", "n": n, "names": names, "killed": killed, "killers": killers})
	return int32(f.w.pop("logKilledCreaturesRet"))
}

func pun(fn string, gm uint32, name, ip, reason, comment string) map[string]any {
	return map[string]any{"fn": fn, "gm": gm, "name": name, "ip": ip, "reason": reason, "comment": comment}
}

func (f wo3QMFake) SetNotation(gm uint32, name, ip, reason, comment string, number *uint32) int32 {
	f.w.rec(pun("setNotation", gm, name, ip, reason, comment))
	*number = uint32(f.w.pop("NotationNumber"))
	return int32(f.w.pop("setNotationRet"))
}

func (f wo3QMFake) SetNamelock(gm uint32, name, ip, reason, comment string) int32 {
	f.w.rec(pun("setNamelock", gm, name, ip, reason, comment))
	return int32(f.w.pop("setNamelockRet"))
}

func (f wo3QMFake) BanishAccount(gm uint32, name, ip, reason, comment string, final *bool, days *int32, number *uint32) int32 {
	m := pun("banishAccount", gm, name, ip, reason, comment)
	m["final"] = b01(*final)
	f.w.rec(m)
	*final = f.w.pop("BanishFinal")&0xff != 0
	*days = int32(f.w.pop("BanishDays"))
	*number = uint32(f.w.pop("BanishNumber"))
	return int32(f.w.pop("banishAccountRet"))
}

func (f wo3QMFake) ReportStatement(gm uint32, name, reason, comment string, number, sid uint32, n int32,
	ids, times, chars []uint32, channels, texts []string) int32 {
	f.w.rec(map[string]any{"fn": "reportStatement", "gm": gm, "name": name, "reason": reason, "comment": comment,
		"number": number, "sid": sid, "n": n, "ids": i32s(ids), "times": i32s(times), "chars": i32s(chars),
		"channels": channels, "texts": texts})
	return int32(f.w.pop("reportStatementRet"))
}

func (f wo3QMFake) BanishIPAddress(gm uint32, name, ip, reason, comment string) int32 {
	f.w.rec(pun("banishIPAddress", gm, name, ip, reason, comment))
	return int32(f.w.pop("banishIPAddressRet"))
}

func (f wo3QMFake) LogCharacterDeath(id uint32, level int32, off uint32, remark string, unj bool, time int32) int32 {
	f.w.rec(map[string]any{"fn": "logCharacterDeath", "id": id, "level": level, "off": off, "remark": remark, "unj": b01(unj), "time": time})
	return int32(f.w.pop("logCharacterDeathRet"))
}

func (f wo3QMFake) AddBuddy(account, buddy uint32) int32 {
	f.w.rec(map[string]any{"fn": "addBuddy", "account": account, "buddy": buddy})
	return int32(f.w.pop("addBuddyRet"))
}

func (f wo3QMFake) RemoveBuddy(account, buddy uint32) int32 {
	f.w.rec(map[string]any{"fn": "removeBuddy", "account": account, "buddy": buddy})
	return int32(f.w.pop("removeBuddyRet"))
}

func (f wo3QMFake) DecrementIsOnline(id uint32) int32 {
	f.w.rec(map[string]any{"fn": "decrementIsOnline", "this": uint32(0), "id": id})
	return int32(f.w.pop("decrementIsOnlineRet"))
}

// wo3Env é o lado de fora do processamento.
type wo3Env struct{ w *wo3World }

func (e wo3Env) QueryManager() filestore.QueryManager { return wo3QMFake(e) }
func (e wo3Env) BanishmentReason(r int32) string      { return fmt.Sprintf("Reason %d", r) }
func (e wo3Env) Error(text string)                    { e.w.errs = append(e.w.errs, text) }
func (e wo3Env) ProfessionName(prof int32) string     { return player.ProfessionName(prof, false, true, e) }
func (e wo3Env) Log(file, text string) {
	e.w.rec(map[string]any{"fn": "Log", "file": file, "text": text})
}
func (e wo3Env) Print(level int32, text string) {
	e.w.rec(map[string]any{"fn": "print", "level": level, "text": text})
}
func (e wo3Env) SavePlayerPoolSlots() { e.w.rec(map[string]any{"fn": "SavePlayerPoolSlots"}) }

func w3le(vs ...uint32) []byte {
	b := make([]byte, 4*len(vs))
	for i, v := range vs {
		binary.LittleEndian.PutUint32(b[4*i:], v)
	}
	return b
}

func fixed(s string, n int) []byte {
	b := make([]byte, n)
	copy(b, s)
	return b
}

// order sorteia uma ordem: o tipo, o ponteiro no emulador e os dados Go.
func (w *wo3World) order(r *rand.Rand) (int32, uint32, any) {
	typ := []int32{1, 1, 2, 2, 3, 4, 4, 4, 4, 5, 6, 7, 8, 9, 12}[r.IntN(15)]
	switch typ {
	case filestore.OrderLogout:
		d := &filestore.LogoutData{CharacterID: r.Uint32(), Level: r.Int32N(300), Profession: r.Int32N(20) - 2,
			LastLogin: r.Int32(), TutorPoints: r.Int32N(4) * r.Int32N(50), Residence: wo3Residences[r.IntN(len(wo3Residences))]}
		b := w3le(d.CharacterID, uint32(d.Level), uint32(d.Profession), uint32(d.LastLogin), uint32(d.TutorPoints))
		return typ, w.alloc(append(b, fixed(d.Residence, 0x20)...)), d
	case filestore.OrderPlayerlist, filestore.OrderKillStatistics:
		n := r.Int32N(5) - 1
		d := &filestore.ListData{N: n, Names: []string{}, First: []int32{}, Second: []int32{}}
		var nb []byte
		var a, b []uint32
		for i := int32(0); i < n; i++ {
			name := cut29(qmName(r))
			x, y := r.Int32N(300), r.Int32N(20)-2
			d.Names, d.First, d.Second = append(d.Names, name), append(d.First, x), append(d.Second, y)
			nb, a, b = append(nb, fixed(name, 30)...), append(a, uint32(x)), append(b, uint32(y))
		}
		return typ, w.alloc(w3le(uint32(n), w.alloc(nb), w.alloc(w3le(a...)), w.alloc(w3le(b...)))), d
	case filestore.OrderPunishment:
		d := &filestore.PunishmentData{GamemasterID: []uint32{0, r.Uint32()}[r.IntN(2)], Gamemaster: cut29(qmName(r)),
			Name: cut29(qmName(r)), IP: []string{"", "10.0.0.1"}[r.IntN(2)], Reason: r.Int32N(32), Action: r.Int32N(8),
			Comment: []string{"", "a comment", strings.Repeat("c", 199)}[r.IntN(3)], Number: r.Int32N(4),
			StatementID: []uint32{0, r.Uint32()}[r.IntN(2)], IPBanishment: r.IntN(2) == 0}
		var vec uint32
		if r.IntN(6) != 0 {
			var sb []byte
			st := []filestore.Statement{}
			for i := int32(0); i < d.Number; i++ {
				s := filestore.Statement{ID: r.Uint32(), Time: r.Uint32(), Character: r.Uint32(), Mode: r.Int32N(14),
					Channel: r.Int32N(10), Text: []string{"", "hello", strings.Repeat("t", 255)}[r.IntN(3)]}
				st = append(st, s)
				sb = append(sb, w3le(s.ID, s.Time, s.Character, uint32(s.Mode), uint32(s.Channel))...)
				sb = append(sb, fixed(s.Text, 256)...)
			}
			vec = w.alloc(append(sb, make([]byte, wo3StmtSize)...))
			w.stmts[vec] = st
		}
		d.Statements = vec
		b := w3le(d.GamemasterID)
		b = append(b, fixed(d.Gamemaster, 30)...)
		b = append(b, fixed(d.Name, 30)...)
		b = append(b, fixed(d.IP, 16)...)
		b = append(b, w3le(uint32(d.Reason), uint32(d.Action))...)
		b = append(b, fixed(d.Comment, 200)...)
		b = append(b, w3le(uint32(d.Number), vec, d.StatementID, uint32(b01(d.IPBanishment)))...)
		return typ, w.alloc(b), d
	case filestore.OrderCharacterDeath:
		d := &filestore.CharacterDeathData{CharacterID: r.Uint32(), Level: r.Int32N(300), Offender: []uint32{0, r.Uint32()}[r.IntN(2)],
			Remark: []string{"", "a dragon", strings.Repeat("r", 29)}[r.IntN(3)], Unjustified: r.IntN(2) == 0, Time: r.Int32()}
		b := w3le(d.CharacterID, uint32(d.Level), d.Offender)
		b = append(b, fixed(d.Remark, 30)...)
		b = append(b, byte(b01(d.Unjustified)), 0)
		return typ, w.alloc(append(b, w3le(uint32(d.Time))...)), d
	case filestore.OrderAddBuddy, filestore.OrderRemoveBuddy:
		d := &filestore.BuddyData{Account: r.Uint32(), Buddy: r.Uint32()}
		return typ, w.alloc(w3le(d.Account, d.Buddy)), d
	case filestore.OrderDecrementOnline:
		id := r.Uint32()
		return typ, id, id
	}
	return typ, 0, nil
}

var wo3Fns = map[int32]string{
	filestore.OrderLogout: "_Z18ProcessLogoutOrderPv", filestore.OrderPlayerlist: "_Z22ProcessPlayerlistOrderPv",
	filestore.OrderKillStatistics: "_Z26ProcessKillStatisticsOrderPv", filestore.OrderPunishment: "_Z22ProcessPunishmentOrderPv",
	filestore.OrderCharacterDeath: "_Z26ProcessCharacterDeathOrderPv", filestore.OrderAddBuddy: "_Z20ProcessAddBuddyOrderPv",
	filestore.OrderRemoveBuddy: "_Z23ProcessRemoveBuddyOrderPv", filestore.OrderDecrementOnline: "_Z29ProcessDecrementIsOnlineOrderPv",
}

func (w *wo3World) process(typ int32, data any, env wo3Env) {
	q := w.q
	switch typ {
	case filestore.OrderLogout:
		d, _ := data.(*filestore.LogoutData)
		q.ProcessLogoutOrder(d, env)
	case filestore.OrderPlayerlist:
		d, _ := data.(*filestore.ListData)
		q.ProcessPlayerlistOrder(d, env)
	case filestore.OrderKillStatistics:
		d, _ := data.(*filestore.ListData)
		q.ProcessKillStatisticsOrder(d, env)
	case filestore.OrderPunishment:
		d, _ := data.(*filestore.PunishmentData)
		var st []filestore.Statement
		if d != nil {
			st = w.statements(d.Statements)
		}
		q.ProcessPunishmentOrder(d, st, env)
	case filestore.OrderCharacterDeath:
		d, _ := data.(*filestore.CharacterDeathData)
		q.ProcessCharacterDeathOrder(d, env)
	case filestore.OrderAddBuddy:
		d, _ := data.(*filestore.BuddyData)
		q.ProcessAddBuddyOrder(d, env)
	case filestore.OrderRemoveBuddy:
		d, _ := data.(*filestore.BuddyData)
		q.ProcessRemoveBuddyOrder(d, env)
	case filestore.OrderDecrementOnline:
		id, _ := data.(uint32)
		q.ProcessDecrementIsOnlineOrder(id, env)
	}
}

func (w *wo3World) statements(v any) []filestore.Statement {
	a, _ := v.(uint32)
	if a == 0 {
		return nil
	}
	return w.stmts[a]
}

func (w *wo3World) step(r *rand.Rand, where string) {
	t := w.t
	env := wo3Env{w}
	qd := map[string]any{}
	w.seq = map[string][]int64{}
	for k, n := range wo3Keys {
		var s []int64
		for i := 0; i < 8; i++ {
			v := int64(r.IntN(n))
			if k == "BanishDays" && v == 0 {
				v = -1
			}
			s = append(s, v)
		}
		qd[k], w.seq[k] = append([]int64(nil), s...), s
	}
	if err := w.emu.QMData(qd); err != nil {
		t.Fatal(err)
	}
	w.prevR = w.q.ReplyWrite
	var o emuclient.Result
	if r.IntN(4) != 0 {
		typ, p, data := w.order(r)
		fn, ok := wo3Fns[typ]
		if !ok {
			typ, p, data = filestore.OrderDecrementOnline, r.Uint32(), nil
			data = p
			fn = wo3Fns[typ]
		}
		if typ != filestore.OrderDecrementOnline && r.IntN(15) == 0 {
			p, data = 0, nil
		}
		where += " " + fn
		o = call(t, w.emu, fn, p)
		w.process(typ, data, env)
	} else {
		// o laço: algumas ordens e o fim
		where += " WriterThreadLoop"
		w.q.Running = true
		w.put(wrWriter, w3le(1))
		n := r.IntN(6)
		for i := 0; i <= n; i++ {
			typ, p, data := w.order(r)
			if i == n {
				typ, p, data = filestore.OrderTerminate, 0, nil
			}
			if oi := call(t, w.emu, "_Z11InsertOrder22TWriterThreadOrderTypePv", typ, p); len(oi.Errors()) > 0 {
				t.Fatalf("%s: InsertOrder %v", where, oi.Errors())
			}
			w.q.InsertOrder(typ, data)
		}
		o = call(t, w.emu, "_Z16WriterThreadLoopPv", uint32(0))
		w.q.WriterThreadLoop(env, w.statements)
	}
	w.compare(where, o)
}

func (w *wo3World) emuReply(typ int32, p uint32) string {
	switch typ {
	case filestore.ReplyDirect:
		return fmt.Sprint(typ, w.u32(p), "|", cString(w.get(p+4, 100)))
	case filestore.ReplyBroadcast, filestore.ReplyLogout:
		return fmt.Sprint(typ, cString(w.get(p, 300)))
	}
	return fmt.Sprint(typ, p)
}

func goReply(rp filestore.Reply) string {
	switch d := rp.Data.(type) {
	case *filestore.DirectReplyData:
		return fmt.Sprint(rp.Type, d.CharacterID, "|", d.Text)
	case string:
		return fmt.Sprint(rp.Type, d)
	}
	return fmt.Sprint(rp.Type, rp.Data)
}

func (w *wo3World) compare(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			calls = append(calls, canonJSON(t, []byte(l1runes(x[1]))))
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	w.calls = nil
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.errs = nil
	pb := w.get(wrProtoW+8, 16)
	ow, or := int32(binary.LittleEndian.Uint32(pb)), int32(binary.LittleEndian.Uint32(pb[4:]))
	rw, rr := int32(binary.LittleEndian.Uint32(pb[8:])), int32(binary.LittleEndian.Uint32(pb[12:]))
	if g, e := fmt.Sprint(w.q.OrderWrite, w.q.OrderRead, w.q.ReplyWrite, w.q.ReplyRead), fmt.Sprint(ow, or, rw, rr); g != e {
		t.Fatalf("%s: filas Go %s, original %s", where, g, e)
	}
	for i := w.prevR; i < w.q.ReplyWrite; i++ {
		rb := w.get(wrReplies+uint32(8*(i%100)), 8)
		e := w.emuReply(int32(binary.LittleEndian.Uint32(rb)), binary.LittleEndian.Uint32(rb[4:]))
		if g := goReply(w.q.Replies[i%100]); g != e {
			t.Fatalf("%s: resposta %d\nGo:       %q\noriginal: %q", where, i, g, e)
		}
	}
	// a fila das respostas não enche: o teste a esvazia de vez em quando
	if w.q.ReplyWrite-w.q.ReplyRead > 60 {
		w.q.ReplyRead = w.q.ReplyWrite
		w.put(wrProtoW+20, w3le(uint32(w.q.ReplyRead)))
	}
}

func TestWriterProcessAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 13101, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv", "_Z19GetBanishmentReasoni",
			"_Z19SavePlayerPoolSlotsv", "_Z5printiPcz", "_Z3LogPcS_z", "_ZN6vectorI18TReportedStatementEclEi",
			"_ZN23TQueryManagerConnection10logoutGameEmiPcS0_li", "_ZN23TQueryManagerConnection16createPlayerlistEiPPcPiPA30_cRb",
			"_ZN23TQueryManagerConnection18logKilledCreaturesEiPPcPiS2_", "_ZN23TQueryManagerConnection11setNotationEmPcS0_S0_S0_Rm",
			"_ZN23TQueryManagerConnection11setNamelockEmPcS0_S0_S0_", "_ZN23TQueryManagerConnection13banishAccountEmPcS0_S0_S0_RbRiRm",
			"_ZN23TQueryManagerConnection15reportStatementEmPcS0_S0_mmiPmS1_S1_PA30_cPA256_c",
			"_ZN23TQueryManagerConnection15banishIPAddressEmPcS0_S0_S0_", "_ZN23TQueryManagerConnection17logCharacterDeathEmimPcbl",
			"_ZN23TQueryManagerConnection8addBuddyEmm", "_ZN23TQueryManagerConnection11removeBuddyEmm",
			"_ZN23TQueryManagerConnection17decrementIsOnlineEm"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := &wo3World{t: t, emu: emu, stmts: map[uint32][]filestore.Statement{}}
			w.put(wo3QM, w3le(0))
			w.put(wrWriter, w3le(1))
			w.put(wrProtoW+8, make([]byte, 16))
			w.q = &filestore.Queues{Running: true, OrderEmpty: wrSem{}, OrderFull: wrSem{}, Error: func(s string) { w.errs = append(w.errs, s) }}
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
