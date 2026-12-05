package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O cliente do QueryManager (query.c, fatia 1): a conexão (o login da
// aplicação em cada QueryManager da lista, a escrita e a leitura com as
// tentativas, os campos da consulta, executeQuery com a reconexão e as
// respostas grandes), o tipo da aplicação e o pool, com as funções de
// verdade e o socket como o modelo de libc.py. Os dados são sintéticos (os
// hosts, as portas, as senhas). O teste compara o retorno, as chamadas (os
// sockets, as conexões, as escritas, os fechamentos, as esperas), os
// erros, os prints, os campos da conexão e o começo do buffer.

const (
	qmServers   = 0x8131fc0
	qmServerLen = 0x58
	qmNumber    = 0x8131fbc
	qmAppType   = 0xeb44780
	qmLoginData = 0xeb44784
	qmCompare   = 0x300 // os bytes do buffer comparados
)

type qmWorld struct {
	t       *testing.T
	emu     *emuclient.Client
	cfg     querymanager.Config
	calls   []string
	errs    []string
	obj     uint32 // a conexão no emulador
	conn    *querymanager.Connection
	scratch uint32
	out     uint32 // as saídas das consultas (fatia 2)
	hosts   map[string][4]byte
	// o modelo do socket
	writes  [][2]int32
	reads   [][2]int32
	stream  []byte
	polls   []int32
	connect [][2]int32
	closes  [][2]int32
	sockFd  int32
}

func (w *qmWorld) rec(m map[string]any) { w.calls = append(w.calls, canon(m)) }

// qmEnv é o querymanager.Env e o querymanager.OS do lado Go.
type qmEnv struct{ w *qmWorld }

func (e qmEnv) Error(text string) { e.w.errs = append(e.w.errs, text) }
func (e qmEnv) Print(level int32, text string) {
	e.w.rec(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)})
}
func (e qmEnv) Resolve(host string) (uint32, bool) {
	var a [4]int
	n, err := fmt.Sscanf(host, "%d.%d.%d.%d", &a[0], &a[1], &a[2], &a[3])
	ok := err == nil && n == 4 && fmt.Sprintf("%d.%d.%d.%d", a[0], a[1], a[2], a[3]) == host
	for _, x := range a {
		ok = ok && x >= 0 && x < 256
	}
	if ok && host != "255.255.255.255" {
		return uint32(a[0]) | uint32(a[1])<<8 | uint32(a[2])<<16 | uint32(a[3])<<24, true
	}
	e.w.rec(map[string]any{"fn": "gethostbyname", "name": host})
	h, found := e.w.hosts[host]
	if !found {
		return 0, false
	}
	return binary.LittleEndian.Uint32(h[:]), true
}
func (e qmEnv) OpenTCP() int32 {
	e.w.rec(map[string]any{"fn": "socket", "domain": 2, "type": 1, "proto": 0})
	return e.w.sockFd
}
func (e qmEnv) Connect(fd int32, addr uint32, port int32) int32 {
	b := make([]byte, 16)
	b[0] = 2
	binary.BigEndian.PutUint16(b[2:], uint16(port))
	binary.LittleEndian.PutUint32(b[4:], addr)
	e.w.rec(map[string]any{"fn": "connect", "fd": fd, "addr": hex.EncodeToString(b)})
	r, _ := thPop(&e.w.connect)
	return r
}
func (e qmEnv) Close(fd int32) (int32, int32) {
	e.w.rec(map[string]any{"fn": "close", "fd": fd})
	return thPop(&e.w.closes)
}
func (e qmEnv) Write(fd int32, p []byte) (int32, int32) {
	ret, errno := int32(len(p)), int32(0)
	if len(e.w.writes) > 0 {
		ret, errno = e.w.writes[0][0], e.w.writes[0][1]
		e.w.writes = e.w.writes[1:]
	}
	if ret < 0 {
		return -1, errno
	}
	k := min(ret, int32(len(p)))
	e.w.rec(map[string]any{"fn": "write", "fd": fd, "hex": hex.EncodeToString(p[:k])})
	return k, errno
}
func (e qmEnv) Poll(fd, ms int32) int32 {
	if len(e.w.polls) > 0 {
		r := e.w.polls[0]
		e.w.polls = e.w.polls[1:]
		return r
	}
	return 1
}
func (e qmEnv) Read(fd int32, p []byte) (int32, int32) {
	limit, errno := int32(len(p)), int32(0)
	if len(e.w.reads) > 0 {
		limit, errno = e.w.reads[0][0], e.w.reads[0][1]
		e.w.reads = e.w.reads[1:]
	}
	if limit < 0 {
		return -1, errno
	}
	k := min(limit, int32(len(p)), int32(len(e.w.stream)))
	copy(p, e.w.stream[:k])
	e.w.stream = e.w.stream[k:]
	return k, errno
}
func (e qmEnv) DelayThread(s, ms int32) {
	e.w.rec(map[string]any{"fn": "DelayThread", "s": s, "ms": ms})
}

func (w *qmWorld) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *qmWorld) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *qmWorld) u32(a uint32) uint32 { return binary.LittleEndian.Uint32(w.get(a, 4)) }

// setConfig sorteia os QueryManagers (os hosts: IPs, nomes que resolvem e
// que não resolvem), o tipo da aplicação e o LoginData.
func (w *qmWorld) setConfig(r *rand.Rand) {
	w.cfg.Servers = nil
	w.hosts = map[string][4]byte{"qm.example": {10, 0, 0, 9}}
	n := 1 + r.IntN(3)
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(n))
	w.put(qmNumber, b)
	for i := 0; i < n; i++ {
		s := querymanager.Server{
			Host:     []string{"10.0.0.1", "10.0.0.2", "qm.example", "nowhere.example", "255.255.255.255"}[r.IntN(5)],
			Port:     7173 + r.Int32N(4),
			Password: []string{"synthetic", "", "pw-test"}[r.IntN(3)],
		}
		w.cfg.Servers = append(w.cfg.Servers, s)
		e := make([]byte, qmServerLen)
		copy(e, s.Host)
		binary.LittleEndian.PutUint32(e[0x34:], uint32(s.Port))
		copy(e[0x38:0x58-1], s.Password)
		w.put(qmServers+uint32(i*qmServerLen), e)
	}
	w.cfg.ApplicationType = []int32{1, 1, 2}[r.IntN(3)]
	w.cfg.LoginData = []string{"", "game-synthetic"}[r.IntN(2)]
	w.put(qmAppType, binary.LittleEndian.AppendUint32(nil, uint32(w.cfg.ApplicationType)))
	w.put(qmLoginData, append([]byte(w.cfg.LoginData), 0))
}

// response é uma resposta do QueryManager: o tamanho, o resultado e os dados.
func qmResponse(r *rand.Rand) []byte {
	status := []byte{0, 0, 0, 1, 3, 2}[r.IntN(6)]
	body := []byte{status}
	for n := r.IntN(40); n > 0; n-- {
		body = append(body, byte(r.IntN(256)))
	}
	out := binary.LittleEndian.AppendUint16(nil, uint16(len(body)))
	switch r.IntN(12) {
	case 0: // o tamanho em 4 bytes
		out = binary.LittleEndian.AppendUint16(nil, 0xffff)
		out = binary.LittleEndian.AppendUint32(out, uint32(len(body)))
	case 1:
		out = binary.LittleEndian.AppendUint16(nil, 0) // inválido
	case 2:
		out = binary.LittleEndian.AppendUint16(nil, 0xffff)
		out = binary.LittleEndian.AppendUint32(out, 0x80000000|uint32(r.IntN(16)))
	case 3:
		out = binary.LittleEndian.AppendUint16(nil, uint16(len(body)+10)) // mais do que chega
	case 4: // o tamanho de 4 bytes cortado
		return []byte{0xff, 0xff, 1, 0}
	}
	return append(out, body...)
}

func (w *qmWorld) prepare(r *rand.Rand) {
	w.stream = nil
	for n := r.IntN(4); n > 0; n-- {
		w.stream = append(w.stream, qmResponse(r)...)
	}
	w.writes, w.reads, w.polls, w.connect, w.closes = nil, nil, nil, nil, nil
	for n := r.IntN(3); n > 0; n-- {
		w.writes = append(w.writes, [][2]int32{{100000, 0}, {3, 0}, {-1, 11}, {-1, 32}, {0, 0}}[r.IntN(5)])
	}
	if r.IntN(8) == 0 { // o envio falha de novo (depois da reconexão)
		for n := 0; n < 4; n++ {
			w.writes = append(w.writes, [2]int32{-1, 32})
		}
	}
	if r.IntN(12) == 0 {
		for n := 0; n < 51; n++ {
			w.writes = append(w.writes, [2]int32{-1, 11})
		}
	}
	for n := r.IntN(4); n > 0; n-- {
		w.reads = append(w.reads, [][2]int32{{100000, 0}, {1, 0}, {-1, 4}, {-1, 11}, {-1, 104}, {0, 0}}[r.IntN(6)])
	}
	if r.IntN(10) == 0 { // um pedaço e depois EAGAIN até esgotar
		w.reads = append([][2]int32{{1, 0}}, w.reads...)
		for n := 0; n < 51; n++ {
			w.reads = append(w.reads, [2]int32{-1, 11})
		}
	}
	for n := r.IntN(3); n > 0; n-- {
		w.polls = append(w.polls, []int32{1, 1, 0, -1}[r.IntN(4)])
	}
	for n := r.IntN(3); n > 0; n-- {
		w.connect = append(w.connect, [][2]int32{{0, 0}, {-1, 111}}[r.IntN(2)])
	}
	for n := r.IntN(2); n > 0; n-- {
		w.closes = append(w.closes, [][2]int32{{0, 0}, {-1, 9}}[r.IntN(2)])
	}
	w.sockFd = []int32{30, 30, 30, -1}[r.IntN(4)]
	w.push()
}

// push manda o modelo do socket ao emulador.
func (w *qmWorld) push() {
	j := func(v [][2]int32) []any {
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = []int32{x[0], x[1]}
		}
		return out
	}
	polls := make([]any, len(w.polls))
	for i, p := range w.polls {
		polls[i] = []int32{p, 1}
	}
	hosts := map[string]any{}
	for h, a := range w.hosts {
		hosts[h] = []int{int(a[0]), int(a[1]), int(a[2]), int(a[3])}
	}
	if err := w.emu.QMData(map[string]any{
		"SocketWrite": j(w.writes), "SocketRead": j(w.reads), "SocketStream": hex.EncodeToString(w.stream),
		"PollSeq": polls, "Poll": []int{1, 1}, "ConnectRet": j(w.connect), "CloseRet": j(w.closes),
		"SocketFd": w.sockFd, "Hosts": hosts,
	}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *qmWorld) env() qmEnv { return qmEnv{w} }

// newConn cria a conexão dos dois lados.
func (w *qmWorld) newConn(r *rand.Rand) emuclient.Result {
	size := []int32{0, 100, 0x4000, 0x4100, 0x10100, 0x10100}[r.IntN(6)]
	var err error
	if w.obj, err = w.emu.Alloc(0x30, nil); err != nil {
		w.t.Fatal(err)
	}
	o := call(w.t, w.emu, "_ZN23TQueryManagerConnectionC1Ei", w.obj, size)
	w.conn = querymanager.NewConnection(size, &w.cfg, w.env(), w.env())
	return o
}

func (w *qmWorld) step(r *rand.Rand, where string) {
	t := w.t
	w.prepare(r)
	var o emuclient.Result
	var goRet, emuRet any
	q := w.conn
	switch k := r.IntN(22); {
	case k == 0:
		where += " (nova conexão)"
		if r.IntN(3) == 0 {
			w.setConfig(r)
			w.prepare(r)
		}
		d := call(t, w.emu, "_ZN23TQueryManagerConnectionD1Ev", w.obj) // o destrutor: as chamadas dele vão junto
		w.conn.Close()
		o = w.newConn(r)
		o.Output = append(d.Output, o.Output...)
	case k == 1:
		where += " connect"
		o = call(t, w.emu, "_ZN23TQueryManagerConnection7connectEv", w.obj)
		q.Connect()
	case k == 2:
		where += " disconnect"
		o = call(t, w.emu, "_ZN23TQueryManagerConnection10disconnectEv", w.obj)
		q.Disconnect()
	case k <= 4:
		cmd := byte(r.IntN(256))
		where += fmt.Sprintf(" prepareQuery(%d)", cmd)
		o = call(t, w.emu, "_ZN23TQueryManagerConnection12prepareQueryEi", w.obj, int32(cmd))
		q.PrepareQuery(cmd)
	case k <= 9:
		switch r.IntN(6) {
		case 0:
			v := byte(r.IntN(256))
			where += " sendByte"
			o = call(t, w.emu, "_ZN23TQueryManagerConnection8sendByteEh", w.obj, int32(v))
			q.SendByte(v)
		case 1:
			v := uint16(r.IntN(0x10000))
			where += " sendWord"
			o = call(t, w.emu, "_ZN23TQueryManagerConnection8sendWordEt", w.obj, int32(v))
			q.SendWord(v)
		case 2:
			v := r.Uint32()
			where += " sendQuad"
			o = call(t, w.emu, "_ZN23TQueryManagerConnection8sendQuadEm", w.obj, v)
			q.SendQuad(v)
		case 3:
			s := []string{"", "Ana", "a longer synthetic string"}[r.IntN(3)]
			if r.IntN(15) == 0 {
				s = strings.Repeat("x", 0x3000+r.IntN(0x2000)) // pode não caber
			}
			w.put(w.scratch, append([]byte(s), 0))
			where += fmt.Sprintf(" sendString(%d)", len(s))
			o = call(t, w.emu, "_ZN23TQueryManagerConnection10sendStringEPc", w.obj, w.scratch)
			q.SendString(s)
		case 4:
			n := []int{0, 3, 40, 0x3f00, 0x6000, 0xc000}[r.IntN(6)]
			if r.IntN(6) == 0 { // até o fim do buffer (ou quase: a consulta grande ainda cabe)
				n = max(0, len(q.Buffer)-int(q.WritePos)-[]int{0, 1, 2, 4, 9}[r.IntN(5)])
			}
			p := make([]byte, n)
			for i := range p {
				p[i] = byte(r.IntN(256))
			}
			w.put(w.scratch, p)
			where += fmt.Sprintf(" sendBytes(%d)", n)
			o = call(t, w.emu, "_ZN23TQueryManagerConnection9sendBytesEPhi", w.obj, w.scratch, int32(n))
			q.SendBytes(p)
		default:
			b := r.IntN(2) == 0
			where += " sendFlag"
			o = call(t, w.emu, "_ZN23TQueryManagerConnection8sendFlagEb", w.obj, b01(b))
			err := q.SendFlag(b)
			goRet, emuRet = fmt.Sprint(err), "<nil>"
			if o.Thrown != nil {
				emuRet = o.ThrownText()
				o.Thrown = nil
			}
		}
	case k <= 12:
		timeout := []int32{0, 1, 30}[r.IntN(3)]
		retry := r.IntN(2) == 0
		if r.IntN(8) == 0 { // o envio falha, a reconexão entra e o envio falha de novo
			w.writes = [][2]int32{{-1, 32}, {100000, 0}, {-1, 32}}
			w.stream = append([]byte{1, 0, 0}, w.stream...)
			w.reads, w.polls, w.connect, w.sockFd = nil, nil, nil, 30
			w.push()
		}
		where += fmt.Sprintf(" executeQuery(%d, %v) [%d bytes]", timeout, retry, q.WritePos)
		o = call(t, w.emu, "_ZN23TQueryManagerConnection12executeQueryEib", w.obj, timeout, b01(retry))
		goRet, emuRet = q.ExecuteQuery(timeout, retry), int32(o.EAX)
	case k <= 18:
		switch r.IntN(6) {
		case 0:
			where += " getFlag"
			o = call(t, w.emu, "_ZN23TQueryManagerConnection7getFlagEv", w.obj)
			goRet, emuRet = q.GetFlag(), o.EAX&0xff != 0
		case 1:
			where += " getByte"
			o = call(t, w.emu, "_ZN23TQueryManagerConnection7getByteEv", w.obj)
			goRet, emuRet = q.GetByte(), byte(o.EAX)
		case 2:
			where += " getWord"
			o = call(t, w.emu, "_ZN23TQueryManagerConnection7getWordEv", w.obj)
			goRet, emuRet = q.GetWord(), uint16(o.EAX)
		case 3:
			where += " getQuad"
			o = call(t, w.emu, "_ZN23TQueryManagerConnection7getQuadEv", w.obj)
			goRet, emuRet = q.GetQuad(), o.EAX
		case 4:
			max := []int32{1, 5, 30, 200}[r.IntN(4)]
			w.put(w.scratch, []byte("garbage!"))
			where += fmt.Sprintf(" getString(%d)", max)
			o = call(t, w.emu, "_ZN23TQueryManagerConnection9getStringEPci", w.obj, w.scratch, max)
			goRet, emuRet = q.GetString(max), cString(w.get(w.scratch, 256))
		default:
			n := []int{0, 2, 9, 50}[r.IntN(4)]
			p := []byte(strings.Repeat("\x55", n))
			w.put(w.scratch, p)
			where += fmt.Sprintf(" getBytes(%d)", n)
			o = call(t, w.emu, "_ZN23TQueryManagerConnection8getBytesEPhi", w.obj, w.scratch, int32(n))
			q.GetBytes(p)
			goRet, emuRet = hex.EncodeToString(p), hex.EncodeToString(w.get(w.scratch, n))
		}
	default:
		var data *string
		ptr := uint32(0)
		if r.IntN(4) != 0 {
			s := []string{"game-synthetic", "", strings.Repeat("L", 35), strings.Repeat("M", 30), strings.Repeat("N", 29)}[r.IntN(5)]
			data, ptr = &s, w.scratch
			w.put(w.scratch, append([]byte(s), 0))
		}
		typ := []int32{1, 2}[r.IntN(2)]
		where += " SetQueryManagerLoginData"
		o = call(t, w.emu, "_Z24SetQueryManagerLoginDataiPc", typ, ptr)
		w.cfg.SetLoginData(typ, data)
		got := w.get(qmLoginData, 30)
		if g, e := w.cfg.LoginData, string(bytes.SplitN(got, []byte{0}, 2)[0]); g != e || int32(w.u32(qmAppType)) != w.cfg.ApplicationType {
			t.Fatalf("%s: LoginData Go %q (%d), original %q (%d)", where, g, w.cfg.ApplicationType, e, int32(w.u32(qmAppType)))
		}
		// o strncpy de 30 sem terminador: o original lê além; o teste o refaz
		w.put(qmLoginData+30, []byte{0})
	}
	w.compare(where, o, goRet, emuRet)
}

func (w *qmWorld) compare(where string, o emuclient.Result, goRet, emuRet any) {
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
	if g, e := qmStack(strings.Join(w.errs, "")), qmStack(strings.Join(o.Errors(), "")); g != e {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.calls, w.errs = nil, nil
	if g, e := fmt.Sprint(goRet), fmt.Sprint(emuRet); g != e {
		t.Fatalf("%s: retorno Go %s, original %s", where, g, e)
	}
	q := w.conn
	h := w.get(w.obj, 0x30)
	f := func(off int) int32 { return int32(binary.LittleEndian.Uint32(h[off:])) }
	g := fmt.Sprint(len(q.Buffer), q.ReadSize, q.ReadPos, q.WritePos, q.Socket, q.QueryOk)
	e := fmt.Sprint(f(0), f(0x10), f(0x14), f(0x24), f(0x28), h[0x2c] != 0)
	if g != e {
		t.Fatalf("%s: tamanho, leitura (tamanho, posição), escrita, socket, QueryOk Go %s, original %s", where, g, e)
	}
	n := min(len(q.Buffer), qmCompare)
	if eb := w.get(uint32(f(4)), n); !bytes.Equal(q.Buffer[:n], eb) {
		t.Fatalf("%s: buffer\nGo:       % x\noriginal: % x", where, q.Buffer[:64], eb[:64])
	}
}

func TestQueryManagerConnectionAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 6, 4000
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 12301, 251, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_Z11DelayThreadii"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		// as funções de verdade no lugar do QueryManager falso do emulador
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
			w.setConfig(r)
			w.prepare(r)
			o := w.newConn(r)
			w.compare(fmt.Sprintf("mundo %d: a conexão", k), o, nil, nil)
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}

// qmSem é o semáforo do pool no Go: o emulador não conta (os stubs de
// Semaphore não fazem nada), então aqui também não.
type qmSem struct{}

func (qmSem) Down() {}
func (qmSem) Up()   {}

// O pool: o construtor (a quantidade inválida), init (cada conexão faz o
// login no QueryManager), as conexões emprestadas e devolvidas (pelo pool
// e por TQueryManagerPoolConnection) e exit.
func TestQueryManagerPoolAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 12, 300
	if testing.Short() {
		worlds, ops = 2, 60
	}
	inShards(t, 2, worlds, 12401, 257, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_Z11DelayThreadii", "_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv"} {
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
			w.setConfig(r)
			w.prepare(r)
			// as respostas do login de cada conexão (às vezes recusado)
			w.stream = nil
			for n := 0; n < 6; n++ {
				st := byte(0)
				if r.IntN(10) == 0 {
					st = 1
				}
				w.stream = append(w.stream, 1, 0, st)
			}
			w.writes, w.reads, w.polls, w.connect = nil, nil, nil, nil
			if err := emu.QMData(map[string]any{"SocketStream": hex.EncodeToString(w.stream), "SocketFd": 30, "Hosts": map[string]any{"qm.example": []int{10, 0, 0, 9}},
				"Poll": []int{1, 1}, "CloseRet": []any{}, "SocketWrite": []any{}, "SocketRead": []any{}}); err != nil {
				t.Fatal(err)
			}
			w.sockFd, w.closes = 30, nil
			count := []int32{0, 1, 2, 3, -1}[r.IntN(5)]
			obj, err := emu.Alloc(0xa4, nil)
			if err != nil {
				t.Fatal(err)
			}
			where := fmt.Sprintf("mundo %d: pool(%d)", k, count)
			o := call(t, emu, "_ZN27TQueryManagerConnectionPoolC1Ei", obj, count)
			p := querymanager.NewPool(count, w.env(), func(int32) querymanager.Semaphore { return qmSem{} }, func(int32) querymanager.Semaphore { return qmSem{} })
			w.compare2(where, o, nil, nil)
			o = call(t, emu, "_ZN27TQueryManagerConnectionPoolC1Ei", obj, count) // de novo: o init lê a quantidade
			o = call(t, emu, "_ZN27TQueryManagerConnectionPool4initEv", obj)
			err = p.Init(&w.cfg, w.env(), w.env())
			emuErr := "<nil>"
			if o.Thrown != nil {
				emuErr, o.Thrown = o.ThrownText(), nil
			}
			w.compare2(where+" init", o, fmt.Sprint(err), emuErr)
			if err != nil {
				continue // o original não solta nada: o pool fica assim
			}
			w.poolCompare(where+" init", obj, p)
			for i := 0; i < ops; i++ {
				where := fmt.Sprintf("mundo %d op %d", k, i)
				switch r.IntN(4) {
				case 0:
					where += " getConnection"
					o = call(t, emu, "_ZN27TQueryManagerConnectionPool13getConnectionEv", obj)
					c := p.GetConnection(w.env())
					w.compare2(where, o, w.connAddr(obj, p, c), o.EAX)
				case 1:
					i := r.IntN(int(p.Count) + 1)
					var c *querymanager.Connection
					a := uint32(0x1234)
					if i < int(p.Count) {
						c, a = p.Connections[i], w.u32(obj+4)+uint32(0x30*i)
					}
					where += fmt.Sprintf(" releaseConnection(%d)", i)
					o = call(t, emu, "_ZN27TQueryManagerConnectionPool17releaseConnectionEP23TQueryManagerConnection", obj, a)
					p.ReleaseConnection(c, w.env())
					w.compare2(where, o, nil, nil)
				case 2:
					pc, err := emu.Alloc(8, nil)
					if err != nil {
						t.Fatal(err)
					}
					arg := obj
					if r.IntN(10) == 0 {
						arg = 0
					}
					where += " TQueryManagerPoolConnection"
					o = call(t, emu, "_ZN27TQueryManagerPoolConnectionC1EP27TQueryManagerConnectionPool", pc, arg)
					var b *querymanager.PoolConnection
					if arg == 0 {
						b = querymanager.Borrow(nil, w.env())
					} else {
						b = querymanager.Borrow(p, w.env())
					}
					w.compare2(where, o, w.connAddr(obj, p, b.Conn), w.u32(pc+4))
					if r.IntN(3) != 0 {
						o = call(t, emu, "_ZN27TQueryManagerPoolConnectionD1Ev", pc)
						b.Release(w.env())
						w.compare2(where+" (fim)", o, nil, nil)
					}
				default:
					// a fila das conexões: a que caiu
					if r.IntN(5) == 0 {
						i := r.IntN(int(p.Count))
						where += fmt.Sprintf(" disconnect(%d)", i)
						o = call(t, emu, "_ZN23TQueryManagerConnection10disconnectEv", w.u32(obj+4)+uint32(0x30*i))
						p.Connections[i].Disconnect()
						w.compare2(where, o, nil, nil)
					}
				}
				w.poolCompare(where, obj, p)
			}
			o = call(t, emu, "_ZN27TQueryManagerConnectionPool4exitEv", obj)
			p.Exit()
			w.compare2(fmt.Sprintf("mundo %d exit", k), o, nil, nil)
		}
	})
}

// compare2 compara o retorno, as chamadas e os erros (sem a conexão da
// fatia).
func (w *qmWorld) compare2(where string, o emuclient.Result, goRet, emuRet any) {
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
}

func (w *qmWorld) connAddr(obj uint32, p *querymanager.Pool, c *querymanager.Connection) uint32 {
	if c == nil {
		return 0
	}
	for i, x := range p.Connections {
		if x == c {
			return w.u32(obj+4) + uint32(0x30*i)
		}
	}
	w.t.Fatal("conexão fora do pool")
	return 0
}

// poolCompare compara a quantidade, as livres e o socket de cada conexão.
func (w *qmWorld) poolCompare(where string, obj uint32, p *querymanager.Pool) {
	h := w.get(obj, 12)
	n := int32(binary.LittleEndian.Uint32(h))
	free := w.get(binary.LittleEndian.Uint32(h[8:]), int(n))
	conns := binary.LittleEndian.Uint32(h[4:])
	var g, e []string
	for i := int32(0); i < n; i++ {
		e = append(e, fmt.Sprint(free[i] != 0, int32(w.u32(conns+uint32(0x30*i)+0x28))))
	}
	for i := int32(0); i < p.Count; i++ {
		g = append(g, fmt.Sprint(p.Free[i], p.Connections[i].Socket))
	}
	if strings.Join(g, " ") != strings.Join(e, " ") {
		w.t.Fatalf("%s: pool (livre, socket) Go %v, original %v", where, g, e)
	}
}

// qmStackRe acha o código inválido de cancelPayment* logo depois do erro
// de getByte: o original mostra o que sobrou na pilha, o ponteiro do texto
// da exceção (um endereço do emulador).
var qmStackRe = regexp.MustCompile("(getByte: buffer empty\\.\\n[^\\n]*cancelPayment(Old|New): Ung.ltiger Fehlercode )-?[0-9]+")

func qmStack(s string) string { return qmStackRe.ReplaceAllString(s, "${1}<pilha>") }
