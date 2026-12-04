package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os relatórios (receiving.c, fatia 5a): CBugReport, CErrorFileEntry e
// CRuleViolation, no mundo da fatia 1, com os logs (bugreport e
// client-error) comparados linha a linha, o relógio do emulador fixado e
// dois personagens denunciáveis no emulador (o id, o nome e o IP).

const (
	rrTerminal = 0x485c
	rrIP       = 0x37d
)

type rrWorld struct {
	*rvWorld
	targets  []*creature.Creature
	tAddr    []uint32
	ips      []string
	logs     []string
	now      int64
	tz       int
	connName string
	terminal [2]int32
	rights   map[string]bool
	ban      map[string]bool
	identify [2]int32 // código, alvo (-1: nenhum)
	charID   uint32
	charName string
	context  [3]int32
}

func newRrWorld(t *testing.T, emu *emuclient.Client) *rrWorld {
	t.Helper()
	w := &rrWorld{rvWorld: newRvWorld(t, emu)}
	for _, fn := range []string{"_ZN11TConnection7GetNameEv", "_Z11SendMessageP11TConnectioniPcz", "_Z10CheckRightm5RIGHT",
		"_Z20CheckBanishmentRightmii", "_Z14IdentifyPlayerPcbbRP7TPlayer", "_Z14GetCharacterIDPc",
		"_Z16GetCharacterNamePc", "_Z23GetCommunicationContextmmRiRP6vectorI18TReportedStatementE",
		"_Z15PunishmentOrderP9TCreaturePcS1_iiS1_iP6vectorI18TReportedStatementEmb"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	for k, n := range []string{"Bad Boy", "Gamemaster Gil"} {
		c := &creature.Creature{ID: uint32(0x40000600 + k), Name: n}
		ip := []string{"10.0.0.1", ""}[k]
		mem := make([]byte, 0x400)
		binary.LittleEndian.PutUint32(mem[smCrID:], c.ID)
		copy(mem[smCrName:], n)
		copy(mem[rrIP:], ip)
		a, err := emu.Alloc(len(mem), mem)
		if err != nil {
			t.Fatal(err)
		}
		w.targets, w.tAddr, w.ips = append(w.targets, c), append(w.tAddr, a), append(w.ips, ip)
	}
	return w
}

type rrEnv struct {
	rvEnv
	r *rrWorld
}

func (e rrEnv) Log(file, text string) { e.r.logs = append(e.r.logs, file+": "+text) }
func (e rrEnv) CTime() string {
	return time.Unix(e.r.now, 0).In(time.FixedZone("x", e.r.tz)).Format("Mon Jan _2 15:04:05 2006\n")
}
func (e rrEnv) ConnName(decode.Conn) string         { return e.r.connName }
func (e rrEnv) Terminal(decode.Conn) (int32, int32) { return e.r.terminal[0], e.r.terminal[1] }
func (e rrEnv) SendMessage(_ decode.Conn, mode int32, text string) {
	e.rec("SendMessage", map[string]any{"conn": e.w.conn, "mode": mode, "text": text})
}
func (e rrEnv) CheckRight(id uint32, right int32) bool {
	e.rec("CheckRight", map[string]any{"char": id, "right": right})
	return e.r.rights[fmt.Sprintf("%d:%d", id, right)]
}
func (e rrEnv) CheckBanishmentRight(id uint32, reason, action int32) bool {
	return e.r.ban[fmt.Sprintf("%d:%d:%d", id, reason, action)]
}
func (e rrEnv) IdentifyPlayer(name string, exact, ignoreGM bool) (int32, *creature.Creature) {
	e.rec("IdentifyPlayer", map[string]any{"name": name, "exact": b01(exact), "ignoreGM": b01(ignoreGM)})
	if e.r.identify[1] < 0 {
		return e.r.identify[0], nil
	}
	return e.r.identify[0], e.r.targets[e.r.identify[1]]
}
func (e rrEnv) PlayerIP(p *creature.Creature) string {
	for i, t := range e.r.targets {
		if t == p {
			return e.r.ips[i]
		}
	}
	return ""
}
func (e rrEnv) CharacterID(name string) uint32 {
	e.rec("GetCharacterID", map[string]any{"name": name})
	return e.r.charID
}
func (e rrEnv) CharacterName(name string) string {
	e.rec("GetCharacterName", map[string]any{"name": name})
	return e.r.charName
}
func (e rrEnv) CommunicationContext(id, statement uint32) (int32, int32, uint32) {
	e.rec("GetCommunicationContext", map[string]any{"char": id, "statement": statement})
	if c := e.r.context; c[0] != 0 {
		return c[0], 0, 0
	}
	return 0, e.r.context[1], uint32(e.r.context[2])
}
func (e rrEnv) PunishmentOrder(_ *creature.Creature, name string, ip *string, reason, action int32, comment string,
	count int32, ctx, statement uint32, ipBan bool) {
	var ipv any
	if ip != nil {
		ipv = *ip
	}
	e.rec("PunishmentOrder", map[string]any{"gm": e.w.pAddr, "name": name, "ip": ipv, "reason": reason,
		"action": action, "comment": comment, "number": count, "statements": ctx, "statement": statement,
		"ipban": b01(ipBan)})
}

// rrPrepare sorteia o relógio, a conexão, os direitos e o que os stubs
// devolvem.
func (w *rrWorld) rrPrepare(r *rand.Rand) {
	w.now = 1_100_000_000 + r.Int64N(200_000_000)
	w.tz = []int{0, 3600, -10800}[r.IntN(3)]
	if err := w.emu.SetTime(time.Unix(w.now, 0), w.tz); err != nil {
		w.t.Fatal(err)
	}
	w.connName = []string{"Ana", "Bob", ""}[r.IntN(3)]
	w.terminal = [2]int32{r.Int32N(3), 700 + r.Int32N(100)}
	term := make([]byte, 8)
	binary.LittleEndian.PutUint32(term, uint32(w.terminal[0]))
	binary.LittleEndian.PutUint32(term[4:], uint32(w.terminal[1]))
	if err := w.emu.Write(w.conn+rrTerminal, term); err != nil {
		w.t.Fatal(err)
	}
	w.rights, w.ban = map[string]bool{}, map[string]bool{}
	var rights, ban []string
	for _, id := range []uint32{w.player.ID, w.targets[0].ID, w.targets[1].ID} {
		for _, right := range []int32{6, 11, 14} {
			if r.IntN(2) == 0 {
				k := fmt.Sprintf("%d:%d", id, right)
				w.rights[k], rights = true, append(rights, k)
			}
		}
	}
	for reason := 0; reason < 32; reason++ {
		for action := 0; action <= 6; action++ {
			if r.IntN(4) != 0 {
				k := fmt.Sprintf("%d:%d:%d", w.player.ID, reason, action)
				w.ban[k], ban = true, append(ban, k)
			}
		}
	}
	code, target := []int32{0, 0, -1, -2}[r.IntN(4)], int32(-1)
	if code == 0 {
		target = r.Int32N(2)
	}
	w.identify = [2]int32{code, target}
	tAddr := uint32(0)
	if target >= 0 {
		tAddr = w.tAddr[target]
	}
	w.charID = []uint32{0, 0x40000700}[r.IntN(2)]
	w.charName = []string{"Some One", "X"}[r.IntN(2)]
	w.context = [3]int32{[]int32{0, 0, 1, 2, 3}[r.IntN(5)], r.Int32N(5), 1 + r.Int32N(1000)}
	w.extra = map[string]any{"ConnName": w.connName, "CheckRight": append([]string{}, rights...),
		"CheckBanishmentRight": append([]string{}, ban...), "IdentifyPlayer": [][2]uint32{{uint32(code), tAddr}},
		"GetCharacterID": []uint32{w.charID}, "GetCharacterName": []string{w.charName},
		"CommunicationContext": [][3]int32{w.context}}
	w.rvPrepare(r)
}

// rrText sorteia um texto de relatório: vazio, curto, com quebras de linha,
// com palavras longas, com espaços na coluna da quebra, com o fim que não se
// imprime, maior que o buffer.
func rrText(r *rand.Rand) string {
	words := []string{"a", "bug", "here", "the", "monster", "walks", "through", "walls", "", "\n",
		strings.Repeat("x", 80), strings.Repeat("y", 74)} // sem tabulação: no começo da linha longa, o original não termina
	switch r.IntN(6) {
	case 0:
		return ""
	case 1:
		return "short"
	case 2:
		return []string{"end\x01\x7f", "\x7f"}[r.IntN(2)] // às vezes só o que não se imprime
	}
	var b strings.Builder
	for n := r.IntN(60); n > 0; n-- {
		b.WriteString(words[r.IntN(len(words))])
		if r.IntN(4) != 0 {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func (w *rrWorld) rrStep(r *rand.Rand, where string) {
	t := w.t
	w.rrPrepare(r)
	env := rrEnv{rvEnv{w.rvWorld}, w}
	m := decode.Commands{Env: env, Report: env}
	var c decode.Conn = w.conn
	conn := w.conn
	if !w.hasConn {
		c, conn = nil, 0
	}
	str := func(b []byte, s string) []byte {
		b = binary.LittleEndian.AppendUint16(b, uint16(len(s)))
		return append(b, s...)
	}
	k := r.IntN(3)
	var pkt []byte
	switch k {
	case 0:
		pkt = str(nil, rrText(r))
	case 1:
		pkt = str(nil, []string{"", "Tibia Error", strings.Repeat("T", 70)}[r.IntN(3)])
		pkt = str(pkt, []string{"", "May 18 2006"}[r.IntN(2)])
		pkt = str(pkt, rrText(r))
		pkt = str(pkt, rrText(r))
	default:
		pkt = str(nil, []string{"  Bad Boy ", "Nobody", "", strings.Repeat("N", 40)}[r.IntN(4)])
		pkt = append(pkt, byte([]int{0, 5, 9, 20, 27, 28, 29, 31}[r.IntN(8)]), byte(r.IntN(7)))
		pkt = str(pkt, []string{"", "spam", strings.Repeat("c", 250)}[r.IntN(3)])
		pkt = binary.LittleEndian.AppendUint32(pkt, []uint32{0, 0, 77, 0x10000}[r.IntN(4)])
		pkt = append(pkt, byte(r.IntN(3)))
	}
	if r.IntN(10) == 0 && len(pkt) > 0 {
		pkt = pkt[:r.IntN(len(pkt))]
	}
	if err := w.emu.Write(w.data, append(pkt, make([]byte, 4)...)); err != nil {
		t.Fatal(err)
	}
	rbAddr := newEmuObject(t, w.emu, "_ZN11TReadBufferC1EPhi", w.data, len(pkt)).addr
	rb := stream.NewReadBuffer(pkt)
	fn := []string{"_Z10CBugReportP11TConnectionR11TReadBuffer", "_Z15CErrorFileEntryP11TConnectionR11TReadBuffer",
		"_Z14CRuleViolationP11TConnectionR11TReadBuffer"}[k]
	where += " " + fn
	o := call(t, w.emu, fn, conn, rbAddr)
	w.logs = nil
	var goErr error
	switch k {
	case 0:
		goErr = m.CBugReport(c, rb)
	case 1:
		goErr = m.CErrorFileEntry(c, rb)
	default:
		goErr = m.CRuleViolation(c, rb)
	}
	var logs []string
	for _, x := range o.Output {
		if strings.HasPrefix(x[0], "log:") {
			logs = append(logs, strings.TrimPrefix(x[0], "log:")+": "+x[1])
		}
	}
	if g, e := strings.Join(w.logs, ""), strings.Join(logs, ""); g != e {
		t.Fatalf("%s: logs\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	w.rvCompare(where, o, -1, false, goErr)
}

func TestReceivingReportsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1000
	if testing.Short() {
		worlds, ops = 2, 150
	}
	inShards(t, 2, worlds, 11401, 197, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		w := newRrWorld(t, emu)
		for k := lo; k < hi; k++ {
			for i := 0; i < ops; i++ {
				w.rrStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
