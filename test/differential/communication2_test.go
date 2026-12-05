package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/network/domain/communication"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/crypto"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A comunicação (communication.c, fatia 2): o socket do cliente (a escrita
// e a leitura com as tentativas, o pacote criptografado, a mensagem do
// login, os dois SendData, o aviso à thread do jogo, o poll e a leitura de
// um comando), sobre as 4 primeiras conexões do vetor Connections de
// verdade. O socket do emulador é o modelo de libc.py (SocketWrite,
// SocketStream, SocketRead, Poll); o lado Go tem o mesmo modelo. O teste
// compara o retorno, as chamadas (as escritas, os kill, as esperas, o
// alarm, o HandleLogin), os erros, os prints, os logs, os totais da carga,
// o que sobrou no socket e os campos das conexões (o pacote de entrada, os
// flags, o anel de saída e o Random).

const (
	ioConns      = 4
	ioInSize     = 0x800
	ioAck        = 0x804
	ioRing       = 0x806
	ioRead       = 0x4808
	ioKey        = 0x4840
	ioState      = 0x4820
	ioSockOff    = 0x4828
	ioBufSize    = 0x400
	ioTotalSend  = 0xeb423e8
	ioTotalRecv  = 0xeb423ec
	ioName       = 0x4878
	ioGameThread = 4321
)

type ioWorld struct {
	t     *testing.T
	emu   *emuclient.Client
	cm    *communication.Comm
	conns [ioConns]*connection.Conn
	keys  [ioConns]crypto.XTEAKey
	log   *sdLog
	logs  []string
	buf   uint32 // o buffer de WriteToSocket, ReadFromSocket e SendData
	msg   uint32 // o texto de SendLoginMessage
	round uint32
	sock  ioSocket
	game  bool
	kill  []int32
	login []int32
	tab   *connection.Table // a fatia 4: o vetor inteiro
	// loginEnter: o stub de HandleLogin faz o Login e o DataPending (a fatia 4)
	loginEnter bool
	masked     bool // SendData: os bytes de lixo da pilha do original
	maskN      int32
	maskK      [16]byte
}

// ioSocket é o modelo do socket (o mesmo de libc.py).
type ioSocket struct {
	w       *ioWorld
	writes  [][2]int32
	reads   [][2]int32
	stream  []byte
	poll    [2]int32
	pollSeq [][2]int32 // um por chamada; depois, poll
}

func (s *ioSocket) Write(fd int32, p []byte) (int32, int32) {
	ret, errno := int32(len(p)), int32(0)
	if len(s.writes) > 0 {
		ret, errno = s.writes[0][0], s.writes[0][1]
		s.writes = s.writes[1:]
	}
	if ret < 0 {
		return -1, errno
	}
	k := min(ret, int32(len(p)))
	s.w.rec(map[string]any{"fn": "write", "fd": fd, "hex": hex.EncodeToString(p[:k])})
	return k, errno
}

func (s *ioSocket) Read(fd int32, p []byte) (int32, int32) {
	limit, errno := int32(len(p)), int32(0)
	if len(s.reads) > 0 {
		limit, errno = s.reads[0][0], s.reads[0][1]
		s.reads = s.reads[1:]
	}
	if limit < 0 {
		return -1, errno
	}
	k := min(limit, int32(len(p)), int32(len(s.stream)))
	copy(p, s.stream[:k])
	s.stream = s.stream[k:]
	return k, errno
}

func (s *ioSocket) Poll(fd int32) (int32, bool) {
	p := s.poll
	if len(s.pollSeq) > 0 {
		p, s.pollSeq = s.pollSeq[0], s.pollSeq[1:]
	}
	return p[0], p[1]&1 != 0
}
func (s *ioSocket) Usleep(us int32) {}
func (s *ioSocket) Alarm(sec int32) { s.w.rec(map[string]any{"fn": "alarm", "s": sec}) }

// ioEnv é o communication.IOEnv do lado Go.
type ioEnv struct{ w *ioWorld }

func (e ioEnv) Round() uint32                           { return e.w.round }
func (e ioEnv) InitLog(name string)                     {}
func (e ioEnv) Log(file, text string)                   { e.w.logs = append(e.w.logs, file+": "+text) }
func (e ioEnv) Print(level int32, text string)          { e.w.log.Print(level, text) }
func (e ioEnv) Error(text string)                       { e.w.log.Error(text) }
func (e ioEnv) PlayersOnline() int32                    { return 0 }
func (e ioEnv) NewbiesOnline() int32                    { return 0 }
func (e ioEnv) OrderBufferSpace() int32                 { return 0 }
func (e ioEnv) PlayerExists(id uint32) bool             { return false }
func (e ioEnv) ClearConnection(id uint32)               {}
func (e ioEnv) StartLogout(id uint32, force, flag bool) {}
func (e ioEnv) PlayerPosition(id uint32) (int32, int32, int32, bool) {
	return 0, 0, 0, false
}
func (e ioEnv) GetPID() int32              { return 1000 }
func (e ioEnv) PeerAddress(s int32) string { return "" }
func (e ioEnv) Rand() uint32               { return 0 }
func (e ioEnv) Kill(pid, sig int32)        { e.w.t.Fatal("Kill inesperado") }
func (e ioEnv) RandR(seed *uint32) int32   { return glibcrand.RandR(seed) }
func (e ioEnv) GameRunning() bool          { return e.w.game }
func (e ioEnv) GameThreadPID() int32       { return ioGameThread }
func (e ioEnv) DelayThread(s, ms int32) {
	e.w.rec(map[string]any{"fn": "DelayThread", "s": s, "ms": ms})
}
func (e ioEnv) key(k *[16]byte) *crypto.XTEAKey {
	var x crypto.XTEAKey
	x.SetKey(k[:])
	return &x
}
func (e ioEnv) Encrypt(k *[16]byte, b []byte) { e.key(k).EncryptBlock(b) }
func (e ioEnv) Decrypt(k *[16]byte, b []byte) { e.key(k).DecryptBlock(b) }
func (e ioEnv) Signal(pid, sig int32) bool {
	e.w.rec(map[string]any{"fn": "kill", "pid": pid, "sig": sig})
	ret := int32(0)
	if len(e.w.kill) > 0 {
		ret, e.w.kill = e.w.kill[0], e.w.kill[1:]
	}
	return ret == 0
}
func (e ioEnv) HandleLogin(c *connection.Conn) bool {
	e.w.rec(map[string]any{"fn": "HandleLogin", "conn": e.w.addr(c)})
	ret := int32(1)
	if len(e.w.login) > 0 {
		ret, e.w.login = e.w.login[0], e.w.login[1:]
	}
	if ret&0xff != 0 && e.w.loginEnter {
		c.State, c.DataPending = connection.StateLogin, true
	}
	return ret&0xff != 0
}

func (w *ioWorld) rec(m map[string]any) { w.log.calls = append(w.log.calls, canon(m)) }

func (w *ioWorld) addr(c *connection.Conn) uint32 {
	for i, k := range w.conns {
		if k == c {
			return cnAddr(i)
		}
	}
	if w.tab != nil { // o vetor inteiro (a fatia 4)
		for i := range w.tab.Conns {
			if &w.tab.Conns[i] == c {
				return cnAddr(i)
			}
		}
	}
	w.t.Fatal("conexão fora do teste")
	return 0
}

func newIoWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *ioWorld {
	t.Helper()
	w := &ioWorld{t: t, emu: emu, cm: &communication.Comm{}, log: &sdLog{}}
	w.sock.w = w
	var err error
	if w.buf, err = emu.Alloc(ioBufSize, nil); err != nil {
		t.Fatal(err)
	}
	if w.msg, err = emu.Alloc(0x200, nil); err != nil {
		t.Fatal(err)
	}
	for i := range w.conns {
		w.conns[i] = &connection.Conn{}
		w.shuffle(r, i)
	}
	tot, err := emu.Read(ioTotalSend, 8)
	if err != nil {
		t.Fatal(err)
	}
	w.cm.TotalSend, w.cm.TotalRecv = int32(binary.LittleEndian.Uint32(tot)), int32(binary.LittleEndian.Uint32(tot[4:]))
	return w
}

// shuffle sorteia a conexão i: o estado, o socket, o Random, a chave, o
// pacote de entrada, os flags, o nome e o anel de saída.
func (w *ioWorld) shuffle(r *rand.Rand, i int) {
	c := w.conns[i]
	c.State = []int32{2, 2, 4, 4, 5, 3, 6, 1}[r.IntN(8)]
	c.Socket = 10 + r.Int32N(40)
	c.Random = r.Uint32()
	for j := range c.Key {
		c.Key[j] = byte(r.IntN(256))
	}
	c.InDataSize = r.Int32N(100)
	c.DataPending, c.WaitingForACK = r.IntN(2) == 0, r.IntN(2) == 0
	c.Name = []string{"Ana", "Bob Smith"}[r.IntN(2)]
	for j := range c.Data {
		c.Data[j] = byte(r.IntN(256))
	}
	c.Read = r.Int32N(0x8000)
	c.Commit = c.Read + []int32{0, 1, 7, 8, 9, 30, 200, 0x3ff0}[r.IntN(8)]
	if r.IntN(3) == 0 { // o pacote que dá a volta no anel
		c.Read = 0x4000*r.Int32N(3) + 0x4000 - r.Int32N(20)
		c.Commit = c.Read + r.Int32N(60)
	}
	raw := c.Raw()
	for j := range raw {
		raw[j] = byte(r.IntN(256))
	}
	c.SetRaw(raw[:])
	w.writeConn(i)
}

func (w *ioWorld) writeConn(i int) {
	c, a := w.conns[i], cnAddr(i)
	raw := c.Raw()
	w.put(a, raw[:])
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, uint32(c.InDataSize))
	b[4], b[5] = byte(b01(c.WaitingForACK)), byte(b01(c.DataPending))
	w.put(a+ioInSize, b[:6])
	w.put(a+ioRing, c.Data[:])
	w.u32(a+ioRead, uint32(c.Read))
	w.u32(a+ioRead+4, uint32(c.Commit))
	w.u32(a+cnRandom, c.Random)
	w.u32(a+ioState, uint32(c.State))
	w.u32(a+ioSockOff, uint32(c.Socket))
	w.put(a+ioKey, c.Key[:])
	w.put(a+ioName, append([]byte(c.Name), 0))
}

func (w *ioWorld) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *ioWorld) u32(a, v uint32) { w.put(a, binary.LittleEndian.AppendUint32(nil, v)) }

func (w *ioWorld) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

// prepare sorteia o socket (as escritas, o que chega, as leituras, o
// poll), o jogo, os kill e o HandleLogin, e os grava no emulador.
func (w *ioWorld) prepare(r *rand.Rand, stream []byte) {
	s := &w.sock
	s.writes, s.reads, s.stream = nil, nil, stream
	for n := r.IntN(4); n > 0; n-- {
		e := [][2]int32{{1000, 0}, {3, 0}, {-1, 4}, {-1, 11}, {-1, 11}, {-1, 104}, {-1, 32}, {-1, 9}, {0, 5}}[r.IntN(9)]
		s.writes = append(s.writes, e)
	}
	if r.IntN(6) == 0 { // EAGAIN até esgotar as 50 tentativas
		for n := 0; n < 51; n++ {
			s.writes = append(s.writes, [2]int32{-1, 11})
		}
	}
	for n := r.IntN(5); n > 0; n-- {
		e := [][2]int32{{1000, 0}, {1, 0}, {5, 0}, {-1, 4}, {-1, 11}, {-1, 9}, {0, 0}}[r.IntN(7)]
		s.reads = append(s.reads, e)
	}
	if r.IntN(10) == 0 {
		for n := 0; n < 52; n++ {
			s.reads = append(s.reads, [2]int32{-1, 11})
		}
	}
	s.poll = [2]int32{[]int32{0, 1, -1}[r.IntN(3)], []int32{0, 1, 4, 5}[r.IntN(4)]}
	w.game = r.IntN(4) != 0
	w.kill = []int32{[]int32{0, 0, -1}[r.IntN(3)]}
	w.login = []int32{[]int32{1, 1, 0}[r.IntN(3)], []int32{1, 0}[r.IntN(2)]}
	w.round = 1000 + r.Uint32N(1000)
	j := func(v [][2]int32) []any {
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = []int32{x[0], x[1]}
		}
		return out
	}
	if err := w.emu.QMData(map[string]any{
		"SocketWrite": j(s.writes), "SocketRead": j(s.reads), "SocketStream": hex.EncodeToString(stream),
		"Poll": []int32{s.poll[0], s.poll[1]}, "GameRunning": b01(w.game), "GameThreadPID": ioGameThread,
		"KillRet": w.kill, "HandleLoginRet": w.login,
	}); err != nil {
		w.t.Fatal(err)
	}
}

// packet é um comando do cliente: no login, aberto; no jogo, com o tamanho
// de dentro e criptografado com a chave da conexão.
func (w *ioWorld) packet(r *rand.Rand, c *connection.Conn) []byte {
	size := []int{0, 1, 5, 8, 30, 0x7fd, 0x7fe, 0x900, 0x1200}[r.IntN(9)]
	if r.IntN(2) == 0 {
		size = 1 + r.IntN(60)
	}
	body := make([]byte, size)
	for i := range body {
		body[i] = byte(r.IntN(256))
	}
	if c.State != connection.StateConnected && r.IntN(4) != 0 && size >= 2 {
		inner := []int{size - 2, 0, 0x7fe, r.IntN(size)}[r.IntN(4)]
		if r.IntN(3) != 0 { // múltiplo de 8
			size = (size + 7) &^ 7
			body = append(body, make([]byte, size-len(body))...)
		}
		binary.LittleEndian.PutUint16(body, uint16(inner))
		if size%8 == 0 {
			var k crypto.XTEAKey
			k.SetKey(c.Key[:])
			for i := 0; i < size; i += 8 {
				k.EncryptBlock(body[i : i+8])
			}
		}
	}
	out := binary.LittleEndian.AppendUint16(nil, uint16(size))
	if r.IntN(8) == 0 {
		out = binary.LittleEndian.AppendUint16(nil, uint16(r.IntN(0x10000)))
	}
	return append(out, body...)
}

func (w *ioWorld) step(r *rand.Rand, where string) {
	t := w.t
	if r.IntN(20) == 0 {
		w.shuffle(r, r.IntN(ioConns))
	}
	i := r.IntN(ioConns)
	c, a := w.conns[i], cnAddr(i)
	env := ioEnv{w}
	if r.IntN(60) == 0 { // a conexão NULL
		w.prepare(r, nil)
		var o emuclient.Result
		var g bool
		switch r.IntN(3) {
		case 0:
			where += " SendData(NULL)"
			o, g = call(t, w.emu, "_Z8SendDataP11TConnection", 0), w.cm.SendData(nil, env, &w.sock)
		case 1:
			where += " SendData(NULL, dados)"
			o, g = call(t, w.emu, "_Z8SendDataP11TConnectionPci", 0, w.buf, 4), w.cm.SendRaw(nil, []byte{1, 2, 3, 4}, env, &w.sock)
		default:
			where += " ReceiveCommand(NULL)"
			o, g = call(t, w.emu, "_Z14ReceiveCommandP11TConnection", 0), w.cm.ReceiveCommand(nil, env, &w.sock)
		}
		w.compare(where, o, g, o.EAX&0xff != 0)
		return
	}
	var stream []byte
	k := r.IntN(10)
	if k == 9 { // ReceiveCommand: um ou mais comandos (às vezes cortados)
		for n := 1 + r.IntN(3); n > 0; n-- {
			stream = append(stream, w.packet(r, c)...)
		}
		if r.IntN(4) == 0 && len(stream) > 0 {
			stream = stream[:r.IntN(len(stream))]
		}
	} else {
		for n := r.IntN(40); n > 0; n-- {
			stream = append(stream, byte(r.IntN(256)))
		}
	}
	w.prepare(r, stream)
	w.masked, w.maskN, w.maskK = false, 0, c.Key
	var o emuclient.Result
	var goRet, emuRet any
	retB := func() any { return o.EAX&0xff != 0 }
	switch k {
	case 0:
		n := []int32{0, 1, 7, 8, 9, 16, 100}[r.IntN(7)]
		data := make([]byte, n+2+8)
		for j := range data {
			data[j] = byte(r.IntN(256))
		}
		w.put(w.buf, data)
		where += fmt.Sprintf(" WriteToSocket(%d)", n)
		o = call(t, w.emu, "_Z13WriteToSocketP11TConnectionPhi", a, w.buf, n)
		goRet, emuRet = w.cm.WriteToSocket(c, data, n, env, &w.sock), retB()
		if !bytes.Equal(data[:n+2+7], w.get(w.buf, int(n)+2+7)) {
			t.Fatalf("%s: o buffer Go % x, original % x", where, data[:n+2+7], w.get(w.buf, int(n)+2+7))
		}
	case 1, 2:
		typ := []int32{0x13, 0x14, 0x15, 0x16, 0x16, 0x17}[r.IntN(6)]
		wait := []int32{-1, 0, 1, 30, 255, 256}[r.IntN(6)]
		text := []string{"", "Hi", "The server is overloaded.", strings.Repeat("x", 290), strings.Repeat("y", 291)}[r.IntN(5)]
		var msg *string
		ptr := w.msg
		if r.IntN(10) == 0 {
			ptr = 0
		} else {
			msg = &text
			w.put(w.msg, append([]byte(text), 0))
		}
		where += fmt.Sprintf(" SendLoginMessage(%#x, %q, %d)", typ, text, wait)
		o = call(t, w.emu, "_Z16SendLoginMessageP11TConnectioniPci", a, typ, ptr, wait)
		goRet, emuRet = w.cm.SendLoginMessage(c, typ, msg, wait, env, &w.sock), retB()
	case 3, 4:
		where += fmt.Sprintf(" SendData(%d..%d)", c.Read, c.Commit)
		w.masked, w.maskN = true, c.Commit-c.Read
		o = call(t, w.emu, "_Z8SendDataP11TConnection", a)
		goRet, emuRet = w.cm.SendData(c, env, &w.sock), retB()
	case 5:
		n := []int32{0, 1, 6, 30}[r.IntN(4)]
		data := make([]byte, n)
		for j := range data {
			data[j] = byte(r.IntN(256))
		}
		ptr := w.buf
		if r.IntN(8) == 0 {
			ptr, data = 0, nil
		} else {
			w.put(w.buf, data)
		}
		where += fmt.Sprintf(" SendData(dados %d)", n)
		w.masked, w.maskN = true, n+2
		o = call(t, w.emu, "_Z8SendDataP11TConnectionPci", a, ptr, n)
		goRet, emuRet = w.cm.SendRaw(c, data, env, &w.sock), retB()
	case 6:
		n := []int32{0, 1, 2, 10, 50}[r.IntN(5)]
		where += fmt.Sprintf(" ReadFromSocket(%d)", n)
		w.put(w.buf, make([]byte, 64))
		o = call(t, w.emu, "_Z14ReadFromSocketP11TConnectionPhi", a, w.buf, n)
		p := make([]byte, n)
		goRet, emuRet = communication.ReadFromSocket(c, p, env, &w.sock), int32(o.EAX)
		if g, e := p, w.get(w.buf, int(n)); !bytes.Equal(g, e) {
			t.Fatalf("%s: lido Go % x, original % x", where, g, e)
		}
	case 7:
		where += " CallGameThread"
		o = call(t, w.emu, "_Z14CallGameThreadP11TConnection", a)
		goRet, emuRet = w.cm.CallGameThread(c, env, &w.sock), retB()
	case 8:
		where += " CheckConnection"
		o = call(t, w.emu, "_Z15CheckConnectionP11TConnection", a)
		goRet, emuRet = communication.CheckConnection(c, env, &w.sock), retB()
	case 9:
		where += fmt.Sprintf(" ReceiveCommand(estado %d, % x)", c.State, stream[:min(len(stream), 8)])
		o = call(t, w.emu, "_Z14ReceiveCommandP11TConnection", a)
		goRet, emuRet = w.cm.ReceiveCommand(c, env, &w.sock), retB()
	}
	w.compare(where, o, goRet, emuRet)
}

func (w *ioWorld) compare(where string, o emuclient.Result, goRet, emuRet any) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls, logs []string
	for _, x := range o.Output {
		switch {
		case x[0] == "call":
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		case strings.HasPrefix(x[0], "log:"):
			logs = append(logs, strings.TrimPrefix(x[0], "log:")+": "+x[1])
		}
	}
	if w.masked {
		calls = w.unmask(calls)
		w.log.calls = w.unmask(w.log.calls)
	}
	if g, e := strings.Join(w.log.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.log.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.log.errs, o.Errors())
	}
	if g, e := strings.Join(w.logs, ""), strings.Join(logs, ""); g != e {
		t.Fatalf("%s: logs Go %q, original %q", where, g, e)
	}
	w.log.calls, w.log.errs, w.logs = nil, nil, nil
	if g, e := fmt.Sprint(goRet), fmt.Sprint(emuRet); g != e {
		t.Fatalf("%s: retorno Go %s, original %s", where, g, e)
	}
	tot := w.get(ioTotalSend, 8)
	if g, e := fmt.Sprint(w.cm.TotalSend, w.cm.TotalRecv), fmt.Sprint(int32(binary.LittleEndian.Uint32(tot)), int32(binary.LittleEndian.Uint32(tot[4:]))); g != e {
		t.Fatalf("%s: enviados e recebidos Go %s, original %s", where, g, e)
	}
	for i, c := range w.conns {
		a := cnAddr(i)
		raw := c.Raw()
		if e := w.get(a, ioInSize); !bytes.Equal(raw[:], e) {
			t.Fatalf("%s: conexão %d: o pacote de entrada difere\nGo:       % x\noriginal: % x", where, i, raw[:64], e[:64])
		}
		f := w.get(a+ioInSize, 6)
		g := fmt.Sprint(c.InDataSize, c.WaitingForACK, c.DataPending)
		e := fmt.Sprint(int32(binary.LittleEndian.Uint32(f)), f[4] != 0, f[5] != 0)
		if g != e {
			t.Fatalf("%s: conexão %d: o tamanho, o WaitingForACK e o DataPending Go %s, original %s", where, i, g, e)
		}
		if e := w.get(a+ioRing, connection.OutBufferSize); !bytes.Equal(c.Data[:], e) {
			t.Fatalf("%s: conexão %d: o anel de saída difere", where, i)
		}
		v := w.get(a+ioRead, 8)
		g = fmt.Sprint(c.Read, c.Commit, c.Random)
		e = fmt.Sprint(int32(binary.LittleEndian.Uint32(v)), int32(binary.LittleEndian.Uint32(v[4:])), binary.LittleEndian.Uint32(w.get(a+cnRandom, 4)))
		if g != e {
			t.Fatalf("%s: conexão %d: Read, Commit e Random Go %s, original %s", where, i, g, e)
		}
	}
}

// unmask junta as escritas do SendData numa só, decifrada, com os bytes
// entre o fim do pacote e o múltiplo de 8 zerados: no original eles são o
// lixo da pilha. O bloco incompleto (a escrita parcial) sai inteiro.
func (w *ioWorld) unmask(calls []string) []string {
	var out []string
	var all []byte
	at := -1
	for _, s := range calls {
		var m map[string]any
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			w.t.Fatal(err)
		}
		if m["fn"] != "write" {
			out = append(out, s)
			continue
		}
		if at < 0 {
			at = len(out)
			out = append(out, "")
		}
		b, err := hex.DecodeString(m["hex"].(string))
		if err != nil {
			w.t.Fatal(err)
		}
		all = append(all, b...)
	}
	if at < 0 {
		return out
	}
	if len(all) > 2 {
		all = all[:2+(len(all)-2)/8*8]
		var k crypto.XTEAKey
		k.SetKey(w.maskK[:])
		for i := 2; i < len(all); i += 8 {
			k.DecryptBlock(all[i : i+8])
		}
		n := int(w.maskN)
		padded := (n + 7) &^ 7
		for i := 4 + n; i < 4+padded && i < len(all); i++ {
			all[i] = 0
		}
	}
	out[at] = canon(map[string]any{"fn": "writes", "plain": hex.EncodeToString(all)})
	return out
}

func TestCommunicationSocketAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 2000
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 12001, 233, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv", "_Z11DelayThreadii",
			"_Z11GameRunningv", "_Z16GetGameThreadPIDv", "_Z11HandleLoginP11TConnection"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := newIoWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
