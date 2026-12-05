package differential

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O cliente do QueryManager (query.c, fatia 2): as consultas do login (a
// senha da conta, o login do admin, a configuração do mundo, a entrada e a
// saída do personagem), sobre a conexão da fatia 1. As respostas são
// sintéticas e bem formadas na maioria (os campos de cada consulta), às
// vezes cortadas, recusadas (com os motivos dentro e fora da faixa) ou com
// os direitos desconhecidos e os amigos demais. O teste compara o retorno,
// o que a consulta mandou, os erros e as saídas.

var qmRightNames = []string{"PREMIUM_ACCOUNT", "NOTATION", "KICK", "INVITED", "NO_LOGOUT_BLOCK",
	"CREATE_MONEY", "OPEN_NAMEDDOORS", "KEEP_CHARACTER", "UNKNOWN_RIGHT", "premium_account", "NO_STATISTICS"}

// qmBody monta a resposta: o resultado e os campos (às vezes cortados).
type qmBody struct {
	b []byte
	r *rand.Rand
}

func (q *qmBody) byte(v byte)   { q.b = append(q.b, v) }
func (q *qmBody) word(v uint16) { q.b = binary.LittleEndian.AppendUint16(q.b, v) }
func (q *qmBody) quad(v uint32) { q.b = binary.LittleEndian.AppendUint32(q.b, v) }
func (q *qmBody) str(s string) {
	n := len(s)
	if q.r.IntN(40) == 0 {
		n += 200 // o tamanho mentindo
	}
	q.word(uint16(n))
	q.b = append(q.b, s...)
}

func (q *qmBody) packet() []byte {
	b := q.b
	if q.r.IntN(15) == 0 && len(b) > 1 { // a resposta cortada
		b = b[:1+q.r.IntN(len(b)-1)]
	}
	return append(binary.LittleEndian.AppendUint16(nil, uint16(len(b))), b...)
}

func qmName(r *rand.Rand) string {
	return []string{"Ana", "Bob Smith", "", "A Very Long Character Name That Is Long"}[r.IntN(4)]
}

// answer é a resposta da consulta k: recusada, com erro ou com os campos.
func qmAnswer(r *rand.Rand, k int) []byte {
	q := &qmBody{r: r}
	switch r.IntN(8) {
	case 0:
		q.byte(1)
		q.byte(byte([]int{0, 1, 2, 4, 5, 15, 16}[r.IntN(7)]))
		return q.packet()
	case 1:
		q.byte([]byte{2, 3, 4}[r.IntN(3)])
		return q.packet()
	}
	q.byte(0)
	switch k {
	case 1: // loginAdmin
		n := []int{0, 1, 3}[r.IntN(3)]
		q.byte(byte(n))
		for i := 0; i < n; i++ {
			q.str(qmName(r))
			q.str([]string{"game.example", "10.0.0.1"}[r.IntN(2)])
			q.b = append(q.b, 10, 0, 0, byte(r.IntN(256)))
			q.word(uint16(7171 + r.IntN(5)))
		}
		q.word(uint16(r.IntN(0x10000)))
	case 2: // loadWorldConfig
		for i := 0; i < 6; i++ {
			q.byte(byte(r.IntN(256)))
		}
		for i := 0; i < 5; i++ {
			q.word(uint16(r.IntN(0x10000)))
		}
	case 3: // loginGame
		q.quad(0x40000000 + r.Uint32N(100))
		q.str(qmName(r))
		q.byte(byte(r.IntN(3)))
		q.str([]string{"", "Knights"}[r.IntN(2)])
		q.str([]string{"", "Leader"}[r.IntN(2)])
		q.str([]string{"", "the Brave"}[r.IntN(2)])
		nb := []int{0, 2, 100, 101, 103}[r.IntN(5)]
		q.byte(byte(nb))
		for i := 0; i < nb; i++ {
			q.quad(0x40000100 + uint32(i))
			q.str(fmt.Sprintf("Buddy %d", i))
		}
		nr := r.IntN(5)
		q.byte(byte(nr))
		for i := 0; i < nr; i++ {
			q.str(qmRightNames[r.IntN(len(qmRightNames))])
		}
		q.byte(byte(r.IntN(2)))
	}
	return q.packet()
}

func (w *qmWorld) step2(r *rand.Rand, where string) {
	t := w.t
	w.prepare(r)
	// a resposta da consulta (e, se a conexão cair, o login da reconexão)
	k := r.IntN(5)
	w.stream = append(qmAnswer(r, k), w.stream...)
	if r.IntN(6) == 0 {
		w.stream = append([]byte{1, 0, 0}, w.stream...)
	}
	w.writes, w.reads, w.polls = nil, nil, nil
	if r.IntN(8) == 0 {
		w.writes = [][2]int32{{-1, 32}}
	}
	w.push()
	q := w.conn
	out := w.out
	var o emuclient.Result
	var goRet, emuRet any
	str := func(a uint32, s string) uint32 { w.put(a, append([]byte(s), 0)); return a }
	switch k {
	case 0:
		acct, pw, ip := r.Uint32(), []string{"secret", ""}[r.IntN(2)], "10.0.0.7"
		where += " checkAccountPassword"
		o = call(t, w.emu, "_ZN23TQueryManagerConnection20checkAccountPasswordEmPcS0_", w.obj, acct, str(out, pw), str(out+0x40, ip))
		goRet, emuRet = q.CheckAccountPassword(acct, pw, ip), int32(o.EAX)
	case 1:
		acct, flag := r.Uint32(), r.IntN(2) == 0
		w.put(out, make([]byte, 0x4700)) // as saídas começam zeradas dos dois lados
		where += " loginAdmin"
		o = call(t, w.emu, "_ZN23TQueryManagerConnection10loginAdminEmbRiPA30_cS2_PA4_hPtRt",
			w.obj, acct, b01(flag), out, out+0x100, out+0x1100, out+0x2100, out+0x4100, out+0x4600)
		var n int32
		var last uint16
		worlds := make([]querymanager.AdminWorld, 255)
		ret := q.LoginAdmin(acct, flag, &n, worlds, &last)
		goRet, emuRet = ret, int32(o.EAX)
		if ret == 0 && int32(o.EAX) == 0 {
			var g []string
			for i := int32(0); i < n; i++ {
				x := worlds[i]
				g = append(g, fmt.Sprint(x.Name, "|", x.Host, "|", x.IP, "|", x.Port))
			}
			en := w.u32(out)
			goRet = fmt.Sprint(ret, g, n, last)
			emuRet = fmt.Sprint(int32(o.EAX), w.adminWorlds(out, en), int32(en), binary.LittleEndian.Uint16(w.get(out+0x4600, 2)))
		}
	case 2:
		where += " loadWorldConfig"
		o = call(t, w.emu, "_ZN23TQueryManagerConnection15loadWorldConfigERiS0_PiS0_S0_S0_S0_S0_",
			w.obj, out, out+4, out+8, out+0x18, out+0x1c, out+0x20, out+0x24, out+0x28)
		var c querymanager.WorldConfig
		ret := q.LoadWorldConfig(&c)
		goRet, emuRet = ret, int32(o.EAX)
		if ret == 0 && int32(o.EAX) == 0 {
			v := make([]int32, 11)
			b := w.get(out, 0x2c)
			for i := range v {
				v[i] = int32(binary.LittleEndian.Uint32(b[4*i:]))
			}
			goRet = fmt.Sprint(c.Type, c.RebootTime, c.Address, c.Port, c.MaxPlayers, c.PremiumBuffer, c.MaxNewbies, c.PremiumNewbies)
			emuRet = fmt.Sprint(v[0], v[1], v[2:6], v[6], v[7], v[8], v[9], v[10])
		}
	case 3:
		acct := r.Uint32()
		name, pw, ip := qmName(r), "secret", "10.0.0.7"
		priv, zero, gm := r.IntN(2) == 0, r.IntN(4) == 0, r.IntN(2) == 0
		rights := [12]byte{}
		for i := range rights {
			if r.IntN(4) == 0 {
				rights[i] = byte(r.IntN(256))
			}
		}
		w.put(out+0x1000, rights[:])
		where += fmt.Sprintf(" loginGame(%q)", name)
		o = call(t, w.emu, "_ZN23TQueryManagerConnection9loginGameEmPcS0_S0_bbbRmRiS0_S0_S0_S2_PmPA30_cPhRb",
			w.obj, acct, str(out+0x20, name), str(out+0x80, pw), str(out+0xc0, ip), b01(priv), b01(zero), b01(gm),
			out+0x100, out+0x104, out+0x110, out+0x130, out+0x150, out+0x170, out+0x200, out+0x400, out+0x1000, out+0x1010)
		g := querymanager.GameLogin{Rights: rights}
		ret := q.LoginGame(acct, &name, pw, ip, priv, zero, gm, &g)
		goRet, emuRet = ret, int32(o.EAX)
		if ret == 0 && int32(o.EAX) == 0 {
			var bg, be []string
			nb := int32(w.u32(out + 0x170))
			for i := int32(0); i < min(g.NumBuddies, 100); i++ {
				bg = append(bg, fmt.Sprint(g.BuddyIDs[i], g.BuddyNames[i]))
			}
			for i := int32(0); i < min(nb, 100); i++ {
				be = append(be, fmt.Sprint(w.u32(out+0x200+uint32(4*i)), cString(w.get(out+0x400+uint32(30*i), 30))))
			}
			goRet = fmt.Sprint(g.CharacterID, name, g.Sex, g.Guild, g.Rank, g.Title, g.NumBuddies, bg, hex.EncodeToString(g.Rights[:]), g.PremiumActivated)
			emuRet = fmt.Sprint(w.u32(out+0x100), cString(w.get(out+0x20, 30)), int32(w.u32(out+0x104)), cString(w.get(out+0x110, 30)),
				cString(w.get(out+0x130, 30)), cString(w.get(out+0x150, 30)), nb, be, hex.EncodeToString(w.get(out+0x1000, 12)), w.get(out+0x1010, 1)[0] != 0)
		}
	default:
		id, level := r.Uint32(), r.Int32N(300)
		prof, res := []string{"Knight", ""}[r.IntN(2)], []string{"Thais", "Venore"}[r.IntN(2)]
		login, online := r.Int32(), r.Int32N(0x10000)
		where += " logoutGame"
		o = call(t, w.emu, "_ZN23TQueryManagerConnection10logoutGameEmiPcS0_li", w.obj, id, level, str(out, prof), str(out+0x40, res), login, online)
		goRet, emuRet = q.LogoutGame(id, level, prof, res, login, online), int32(o.EAX)
	}
	w.compare(where, o, goRet, emuRet)
}

func (w *qmWorld) adminWorlds(out uint32, n uint32) []string {
	var e []string
	for i := uint32(0); i < n; i++ {
		ip := w.get(out+0x2100+4*i, 4)
		port := binary.LittleEndian.Uint16(w.get(out+0x4100+2*i, 2))
		e = append(e, fmt.Sprint(cString(w.get(out+0x100+30*i, 30)), "|", cString(w.get(out+0x1100+30*i, 30)), "|", [4]byte(ip), "|", port))
	}
	return e
}

func TestQueryManagerLoginAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 6, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 12501, 263, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_Z11DelayThreadii"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for _, fn := range []string{"_ZN23TQueryManagerConnectionC1Ei", "_ZN23TQueryManagerConnectionC2Ei",
			"_ZN23TQueryManagerConnectionD1Ev", "_ZN23TQueryManagerConnectionD2Ev"} {
			if err := emu.Restore(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := &qmWorld{t: t, emu: emu}
			var err error
			if w.scratch, err = emu.Alloc(0x12000, nil); err != nil {
				t.Fatal(err)
			}
			if w.out, err = emu.Alloc(0x5000, nil); err != nil {
				t.Fatal(err)
			}
			w.setConfig(r)
			w.prepare(r)
			w.stream = []byte{1, 0, 0} // o login da aplicação
			w.writes, w.reads, w.polls, w.connect, w.sockFd = nil, nil, nil, nil, 30
			w.push()
			if w.obj, err = emu.Alloc(0x30, nil); err != nil {
				t.Fatal(err)
			}
			o := call(t, emu, "_ZN23TQueryManagerConnectionC1Ei", w.obj, int32(0x4000))
			w.conn = querymanager.NewConnection(0x4000, &w.cfg, w.env(), w.env())
			w.compare(fmt.Sprintf("mundo %d: a conexão", k), o, nil, nil)
			for i := 0; i < ops; i++ {
				w.step2(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
