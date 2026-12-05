package differential

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A thread de escrita (writer.c, fatia 1): o anel do protocolo, os arquivos
// de log (InitLog, Log, WriteProtocol e a thread do protocolo) e as filas
// das ordens e das respostas, com as funções de verdade (Log e InitLog
// voltam no lugar das capturas do emulador) e os arquivos no sistema
// operacional falso. Os semáforos são stubs que não contam. O teste compara
// as chamadas, os erros, os prints, os arquivos, os anéis e os ponteiros.

const (
	wrProtocolBuf = 0x8178bc0
	wrProtoW      = 0x81c0380 // e Read, OrderW, OrderR, ReplyW, ReplyR
	wrThread      = 0x8127948
	wrWriter      = 0x812794c
	wrLogPath     = 0x812ac00
	wrOrders      = 0x81bc1e0
	wrReplies     = 0x81c0060
	wrPath        = "/srv/log"
)

var wrNames = []string{"game", "error", "bugreport", "client-error", "load", "netload", "nineteen-chars-name", ""}

type wrWorld struct {
	t        *testing.T
	emu      *emuclient.Client
	p        *logging.Protocol
	q        *filestore.Queues
	calls    []string
	errs     []string
	files    map[string]string
	closeE   int32
	openFail bool
	now      time.Time
	tz       int
	round    uint32
	buf      uint32
}

type wrSem struct{}

func (wrSem) Down() {}
func (wrSem) Up()   {}

// wrFiles é o FakeOS do lado Go.
type wrFiles struct{ w *wrWorld }

func (f wrFiles) Append(path, text string) (bool, int32) {
	if f.w.openFail {
		return false, 0
	}
	f.w.files[path] += text
	return true, f.w.closeE
}

// wrClock é a hora do emulador.
type wrClock struct{ w *wrWorld }

func (c wrClock) local() time.Time { return c.w.now.In(time.FixedZone("x", c.w.tz)) }
func (c wrClock) Local() (int32, int32, int32, int32, int32, int32) {
	d := c.local()
	return int32(d.Year() - 1900), int32(d.Month() - 1), int32(d.Day()), int32(d.Hour()), int32(d.Minute()), int32(d.Second())
}
func (c wrClock) CTime() string { return c.local().Format("Mon Jan _2 15:04:05 2006") + "\n" }
func (c wrClock) Round() uint32 { return c.w.round }

func (w *wrWorld) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *wrWorld) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *wrWorld) u32(a uint32) uint32 { return binary.LittleEndian.Uint32(w.get(a, 4)) }

func (w *wrWorld) str(a uint32, s *string) uint32 {
	if s == nil {
		return 0
	}
	w.put(a, append([]byte(*s), 0))
	return a
}

func wrText(r *rand.Rand) string {
	switch r.IntN(6) {
	case 0:
		return ""
	case 1:
		return "line with newline\n"
	case 2:
		return strings.Repeat("x", 240+r.IntN(40))
	case 3:
		return "J\xf6rg was here"
	}
	return fmt.Sprintf("synthetic text %d", r.IntN(1000))
}

func (w *wrWorld) step(r *rand.Rand, where string) {
	t := w.t
	// a hora, a rodada, a thread do protocolo e o fclose
	w.now = w.now.Add(time.Duration(r.IntN(100000)) * time.Second)
	w.round += r.Uint32N(5)
	if err := w.emu.SetTime(w.now, w.tz); err != nil {
		t.Fatal(err)
	}
	if err := w.emu.WriteGlobalU32("RoundNr", w.round); err != nil {
		t.Fatal(err)
	}
	if r.IntN(10) == 0 {
		w.p.Thread = !w.p.Thread
		w.put(wrThread, binary.LittleEndian.AppendUint32(nil, uint32(b01(w.p.Thread))))
	}
	if r.IntN(10) == 0 {
		w.q.Running = !w.q.Running
		w.put(wrWriter, binary.LittleEndian.AppendUint32(nil, uint32(b01(w.q.Running))))
	}
	w.closeE = []int32{0, 0, 0, 5}[r.IntN(4)]
	w.openFail = r.IntN(15) == 0
	if err := w.emu.OS(map[string]any{"fclose_errno": map[bool]any{true: w.closeE, false: nil}[w.closeE != 0], "fopen_fail": w.openFail}); err != nil {
		t.Fatal(err)
	}
	name := wrNames[r.IntN(len(wrNames))]
	np := &name
	if r.IntN(15) == 0 {
		np = nil
	}
	text := wrText(r)
	tp := &text
	if r.IntN(15) == 0 {
		tp = nil
	}
	var o emuclient.Result
	var goRet, emuRet any
	if r.IntN(400) == 0 { // as filas além do limite: o erro e a sobrescrita
		where += " (encher)"
		for w.q.Running && w.q.OrderWrite-w.q.OrderRead < 2003 {
			o := call(t, w.emu, "_Z11InsertOrder22TWriterThreadOrderTypePv", int32(2), w.q.OrderWrite)
			w.q.InsertOrder(2, uint32(w.q.OrderWrite))
			w.compare2(where, o)
		}
		for w.p.Write-w.p.Read < 1003 {
			nm, tx := "game", fmt.Sprint("fill ", w.p.Write)
			o := call(t, w.emu, "_Z19InsertProtocolOrderPcS_", w.str(w.buf, &nm), w.str(w.buf+0x40, &tx))
			w.p.InsertProtocolOrder(&nm, &tx)
			w.compare2(where, o)
		}
		w.compare(where, emuclient.Result{}, nil, nil)
		return
	}
	if r.IntN(40) == 0 { // muitas de uma vez: as filas e o anel enchem
		n := 60 + r.IntN(60)
		for i := 0; i < n; i++ {
			switch r.IntN(3) {
			case 0:
				o := call(t, w.emu, "_Z11InsertReply22TWriterThreadReplyTypePv", int32(3), uint32(i))
				w.q.InsertReply(3, uint32(i))
				w.compare(where+" (respostas)", o, nil, nil)
			case 1:
				if w.q.OrderWrite-w.q.OrderRead > 2010 {
					continue
				}
				o := call(t, w.emu, "_Z11InsertOrder22TWriterThreadOrderTypePv", int32(1), uint32(i))
				w.q.InsertOrder(1, uint32(i))
				w.compare(where+" (ordens)", o, nil, nil)
			default:
				if w.p.Write-w.p.Read > 1010 {
					continue
				}
				nm, tx := "game", fmt.Sprint("bulk ", i)
				o := call(t, w.emu, "_Z19InsertProtocolOrderPcS_", w.str(w.buf, &nm), w.str(w.buf+0x40, &tx))
				w.p.InsertProtocolOrder(&nm, &tx)
				w.compare(where+" (protocolo)", o, nil, nil)
			}
		}
		return
	}
	switch k := r.IntN(14); k {
	case 0:
		where += " InitProtocol"
		o = call(t, w.emu, "_Z12InitProtocolv")
		w.p.InitProtocol()
	case 1, 2:
		where += fmt.Sprintf(" InsertProtocolOrder(%v, %d)", np != nil, len(text))
		if w.p.Write-w.p.Read > 1010 { // o anel cheio passa por cima das linhas (dos dois lados)
			return
		}
		// o texto de mais de 255 bytes transborda para a entrada seguinte
		// (indefinido); o único chamador, Log, já corta
		text = text[:min(len(text), 255)]
		o = call(t, w.emu, "_Z19InsertProtocolOrderPcS_", w.str(w.buf, np), w.str(w.buf+0x40, tp))
		w.p.InsertProtocolOrder(np, tp)
	case 3:
		if w.p.Write == w.p.Read {
			return
		}
		where += " GetProtocolOrder"
		o = call(t, w.emu, "_Z16GetProtocolOrderPcS_", w.buf+0x200, w.buf+0x300)
		e := w.p.GetProtocolOrder()
		goRet, emuRet = fmt.Sprint(e.Name, "|", e.Text), fmt.Sprint(cString(w.get(w.buf+0x200, 64)), "|", cString(w.get(w.buf+0x300, 256)))
	case 4:
		where += " WriteProtocol"
		o = call(t, w.emu, "_Z13WriteProtocolPcS_", w.str(w.buf, &name), w.str(w.buf+0x40, &text))
		w.p.WriteProtocol(name, text)
	case 5:
		where += " ProtocolThreadLoop"
		end := ""
		o = call(t, w.emu, "_Z19InsertProtocolOrderPcS_", w.str(w.buf, &end), w.str(w.buf+0x40, &end))
		w.p.InsertProtocolOrder(&end, &end)
		w.compare(where+" (o fim)", o, nil, nil)
		o = call(t, w.emu, "_Z18ProtocolThreadLoopPv", 0)
		w.p.ProtocolThreadLoop()
	case 6:
		where += " InitLog"
		o = call(t, w.emu, "_Z7InitLogPc", w.str(w.buf, np))
		w.p.InitLog(np)
	case 7, 8:
		where += fmt.Sprintf(" Log(%q)", name)
		pct := strings.ReplaceAll(text, "%", "%%")
		o = call(t, w.emu, "_Z3LogPcS_z", w.str(w.buf, np), w.str(w.buf+0x40, &pct))
		w.p.Log(np, text)
	case 9:
		where += " InitWriterBuffers"
		o = call(t, w.emu, "_Z17InitWriterBuffersv")
		w.q.InitWriterBuffers()
	case 10:
		where += " GetOrderBufferSpace"
		o = call(t, w.emu, "_Z19GetOrderBufferSpacev")
		goRet, emuRet = w.q.GetOrderBufferSpace(), int32(o.EAX)
	case 11:
		if w.q.OrderWrite-w.q.OrderRead > 2010 {
			return
		}
		typ, data := r.Int32N(12), r.Uint32()
		where += " InsertOrder"
		o = call(t, w.emu, "_Z11InsertOrder22TWriterThreadOrderTypePv", typ, data)
		w.q.InsertOrder(typ, data)
	case 12:
		if w.q.OrderWrite == w.q.OrderRead {
			return
		}
		where += " GetOrder"
		o = call(t, w.emu, "_Z8GetOrderR22TWriterThreadOrderTypeRPv", w.buf+0x200, w.buf+0x204)
		typ, data := w.q.GetOrder()
		goRet, emuRet = fmt.Sprint(typ, data), fmt.Sprint(int32(w.u32(w.buf+0x200)), w.u32(w.buf+0x204))
	default:
		switch r.IntN(4) {
		case 0:
			typ, data := []int32{0, 3, 4}[r.IntN(3)], r.Uint32() // os tipos 1 e 2 levam ponteiros
			where += " InsertReply"
			o = call(t, w.emu, "_Z11InsertReply22TWriterThreadReplyTypePv", typ, data)
			w.q.InsertReply(typ, data)
		case 1:
			id := []uint32{0, 0x40000001, 0x40000002}[r.IntN(3)]
			where += " DirectReply"
			fmtS := "%s"
			fp := w.str(w.buf+0x100, &fmtS)
			if tp == nil {
				fp = 0
			}
			o = call(t, w.emu, "_Z11DirectReplymPcz", id, fp, w.str(w.buf+0x400, &text))
			if tp == nil {
				w.q.DirectReply(id, nil)
			} else {
				w.q.DirectReply(id, &text)
			}
		case 2:
			where += " LogoutReply"
			o = call(t, w.emu, "_Z11LogoutReplyPc", w.str(w.buf+0x40, &name))
			w.q.LogoutReply(name)
		default:
			where += " GetReply"
			o = call(t, w.emu, "_Z8GetReplyR22TWriterThreadReplyTypeRPv", w.buf+0x200, w.buf+0x204)
			typ, data, ok := w.q.GetReply()
			goRet = fmt.Sprint(ok, typ, w.replyData(typ, data))
			emuRet = fmt.Sprint(o.EAX&0xff != 0, 0, "")
			if o.EAX&0xff != 0 {
				et := int32(w.u32(w.buf + 0x200))
				emuRet = fmt.Sprint(true, et, w.emuReplyData(et, w.u32(w.buf+0x204)))
			}
		}
	}
	w.compare(where, o, goRet, emuRet)
}

func (w *wrWorld) replyData(typ int32, data any) string {
	switch d := data.(type) {
	case *filestore.DirectReplyData:
		return fmt.Sprint(d.CharacterID, "|", d.Text)
	case string:
		return d
	case nil:
		return ""
	}
	return fmt.Sprint(data)
}

func (w *wrWorld) emuReplyData(typ int32, p uint32) string {
	if p == 0 {
		return fmt.Sprint(p)
	}
	switch typ {
	case filestore.ReplyDirect:
		return fmt.Sprint(w.u32(p), "|", cString(w.get(p+4, 100)))
	case filestore.ReplyLogout:
		return cString(w.get(p, 300))
	}
	return fmt.Sprint(p)
}

func (w *wrWorld) compare(where string, o emuclient.Result, goRet, emuRet any) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.calls, w.errs = nil, nil
	if g, e := fmt.Sprint(goRet), fmt.Sprint(emuRet); g != e {
		t.Fatalf("%s: retorno Go %s, original %s", where, g, e)
	}
	// os arquivos
	st, err := w.emu.OSGet()
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for p := range w.files {
		paths = append(paths, p)
	}
	for p := range st.Files {
		if _, ok := w.files[p]; !ok {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		eb, _ := hex.DecodeString(st.Files[p])
		if g := w.files[p]; g != string(eb) {
			t.Fatalf("%s: arquivo %s\nGo:       %q\noriginal: %q", where, p, g, eb)
		}
	}
	// os ponteiros e os anéis
	ptr := make([]int32, 6)
	pb := w.get(wrProtoW, 24)
	for i := range ptr {
		ptr[i] = int32(binary.LittleEndian.Uint32(pb[4*i:]))
	}
	if g, e := fmt.Sprint(w.p.Write, w.p.Read, w.q.OrderWrite, w.q.OrderRead, w.q.ReplyWrite, w.q.ReplyRead), fmt.Sprint(ptr); "["+g+"]" != e {
		t.Fatalf("%s: ponteiros Go %s, original %s", where, g, e)
	}
	for i := max(w.p.Read, w.p.Write-64); i < w.p.Write; i++ { // as últimas
		ge := w.p.Entries[i%1000]
		b := w.get(wrProtocolBuf+uint32(0x114*(i%1000)), 0x114)
		if en, et := cString(b[:20]), cString(b[0x14:]); en != ge.Name || et != ge.Text {
			t.Fatalf("%s: protocolo %d Go %q %q, original %q %q", where, i, ge.Name, ge.Text, en, et)
		}
	}
	for i := max(w.q.OrderRead, w.q.OrderWrite-64); i < w.q.OrderWrite; i++ {
		ob := w.get(wrOrders+uint32(8*(i%2000)), 8)
		g := w.q.Orders[i%2000]
		if e := fmt.Sprint(int32(binary.LittleEndian.Uint32(ob)), binary.LittleEndian.Uint32(ob[4:])); fmt.Sprint(g.Type, g.Data) != e {
			t.Fatalf("%s: ordem %d Go %v, original %s", where, i, g, e)
		}
	}
}

func TestWriterProtocolAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 12901, 281, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for _, fn := range []string{"_Z3LogPcS_z", "_Z7InitLogPc"} {
			if err := emu.Restore(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := &wrWorld{t: t, emu: emu, files: map[string]string{}, now: time.Unix(1147953600+r.Int64N(1e8), 0), tz: []int{0, 3600, -10800}[r.IntN(3)]}
			var err error
			if w.buf, err = emu.Alloc(0x1000, nil); err != nil {
				t.Fatal(err)
			}
			if err := emu.OS(map[string]any{"clear": true}); err != nil {
				t.Fatal(err)
			}
			w.put(wrLogPath, append([]byte(wrPath), 0))
			w.put(wrThread, make([]byte, 4))
			w.put(wrWriter, make([]byte, 4))
			w.put(wrProtoW, make([]byte, 24))
			out := &logging.Logger{
				PrintFunc: func(level int32, text string) {
					w.calls = append(w.calls, canon(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)}))
				},
				ErrorFunc: func(text string) { w.errs = append(w.errs, text) },
			}
			w.p = &logging.Protocol{Mutex: wrSem{}, Empty: wrSem{}, Full: wrSem{}, Path: wrPath, Files: wrFiles{w}, Clock: wrClock{w}, Out: out}
			w.q = &filestore.Queues{OrderEmpty: wrSem{}, OrderFull: wrSem{}, Error: out.ErrorFunc}
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}

// compare2 só confere as chamadas e os erros (o enchimento).
func (w *wrWorld) compare2(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.calls, w.errs = nil, nil
}
