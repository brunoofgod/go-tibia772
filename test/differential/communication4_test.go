package differential

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/network/domain/communication"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A comunicação (communication.c, fatia 4): as threads. A thread de um
// cliente (a máquina dos sinais), HandleConnection, a que aceita os
// clientes, o socket do servidor, o início e o fim, com as funções de
// verdade e as chamadas do sistema operacional como o modelo de libc.py
// (fcntl, sigwait, close, socket, setsockopt, bind, listen, accept, sleep)
// e StartThread, JoinThread, FileExists, o pool do QueryManager e o RSA
// como stubs. O teste compara o retorno (ou a exceção), as chamadas, os
// erros, os prints, as globais das threads e as conexões (as 4 primeiras
// do vetor de verdade, como na fatia 2).

const (
	tdTCPSocket   = 0xa67f9f0
	tdAcceptor    = 0xa67f9f4
	tdAcceptorPID = 0xa67f9f8
	tdOwnStacks   = 0xa67fa4c
	tdGamePort    = 0x8131c08
	tdGameAddress = 0x8131c20
	tdHandleConn  = 0x80de550
	tdAcceptLoop  = 0x80de8b0
)

type thWorld struct {
	*ioWorld
	tab      *connection.Table
	th       communication.Threads
	rng      *glibcrand.Source
	running  []bool // GameRunningSeq; depois, game
	fcntl    [][2]int32
	sigs     []int32
	closes   [][2]int32
	sleeps   int // quantos sleep ainda zeram as conexões ativas
	delay    *connection.Conn
	delays   int // quantas chamadas de DelayThread gravam o estado 7
	socketFd int32
	setsock  [][2]int32
	binds    [][2]int32
	listens  [][2]int32
	accepts  [][2]int32
	starts   []int32
	acceptor uint32
	exists   []int32
	peer     map[int32]string
}

type thEnv struct {
	ioEnv
	w *thWorld
}

func (e thEnv) GameRunning() bool {
	if len(e.w.running) > 0 {
		r := e.w.running[0]
		e.w.running = e.w.running[1:]
		return r
	}
	return e.w.game
}
func (e thEnv) Rand() uint32               { return uint32(e.w.rng.Int31()) }
func (e thEnv) PeerAddress(s int32) string { return e.w.peer[s] }
func (e thEnv) DelayThread(s, ms int32) {
	e.ioEnv.DelayThread(s, ms)
	if e.w.delay != nil && e.w.delays > 0 { // a ação do stub: o jogo solta a conexão
		e.w.delay.State = connection.StateDisconnected
		e.w.delays--
	}
}
func (e thEnv) StartConnection(fd int32) bool {
	e.w.rec(map[string]any{"fn": "StartThread", "func": tdHandleConn, "arg": fd, "stack": 0x10000, "detach": 1})
	ok := int32(1)
	if len(e.w.starts) > 0 {
		ok, e.w.starts = e.w.starts[0], e.w.starts[1:]
	}
	return ok != 0
}
func (e thEnv) StartAcceptor() uint32 {
	e.w.rec(map[string]any{"fn": "StartAcceptor", "func": tdAcceptLoop, "arg": 0, "detach": 0})
	return e.w.acceptor
}
func (e thEnv) JoinThread(id uint32) { e.w.rec(map[string]any{"fn": "JoinThread", "id": id}) }
func (e thEnv) FileExists(path string) bool {
	e.w.rec(map[string]any{"fn": "FileExists", "path": path})
	v := int32(0)
	if len(e.w.exists) > 0 {
		v, e.w.exists = e.w.exists[0], e.w.exists[1:]
	}
	return v != 0
}
func (e thEnv) InitQueryManagerPool() { e.w.rec(map[string]any{"fn": "QMPoolInit"}) }
func (e thEnv) ExitQueryManagerPool() { e.w.rec(map[string]any{"fn": "QMPoolExit"}) }
func (e thEnv) InitPrivateKey()       { e.w.rec(map[string]any{"fn": "RSAInit"}) }

// thOS é o communication.OS do lado Go (o mesmo modelo de libc.py).
type thOS struct{ w *thWorld }

func thPop(s *[][2]int32) (int32, int32) {
	if len(*s) == 0 {
		return 0, 0
	}
	v := (*s)[0]
	*s = (*s)[1:]
	return v[0], v[1]
}

func (o thOS) Fcntl(fd, cmd, arg int32) int32 {
	o.w.rec(map[string]any{"fn": "fcntl", "fd": fd, "cmd": cmd, "arg": arg})
	r, _ := thPop(&o.w.fcntl)
	return r
}
func (o thOS) BlockSignals() { o.w.rec(map[string]any{"fn": "sigprocmask", "how": 2}) }
func (o thOS) Sigwait() int32 {
	if len(o.w.sigs) == 0 {
		o.w.t.Fatal("sigwait sem sinais")
	}
	s := o.w.sigs[0]
	o.w.sigs = o.w.sigs[1:]
	return s
}
func (o thOS) Close(fd int32) (int32, int32) {
	o.w.rec(map[string]any{"fn": "close", "fd": fd})
	return thPop(&o.w.closes)
}
func (o thOS) Sleep(s int32) {
	o.w.rec(map[string]any{"fn": "sleep", "s": s})
	if o.w.sleeps > 0 {
		o.w.sleeps--
		if o.w.sleeps == 0 {
			o.w.cm.ActiveConnections = 0
		}
	}
}
func (o thOS) OpenTCP() int32 {
	o.w.rec(map[string]any{"fn": "socket", "domain": 2, "type": 1, "proto": 0})
	return o.w.socketFd
}
func (o thOS) SetLinger(fd int32) int32 {
	o.w.rec(map[string]any{"fn": "setsockopt", "fd": fd, "level": 1, "opt": 13, "val": "0000000000000000", "len": 8})
	r, _ := thPop(&o.w.setsock)
	return r
}

func thSockaddr(addr string, port int32) string {
	b := make([]byte, 16)
	b[0] = 2
	binary.BigEndian.PutUint16(b[2:], uint16(port))
	var a [4]byte
	if _, err := fmt.Sscanf(addr, "%d.%d.%d.%d", &a[0], &a[1], &a[2], &a[3]); err == nil {
		copy(b[4:], a[:])
	}
	return hex.EncodeToString(b)
}

func (o thOS) SetReuse(fd int32, addr string, port int32) (int32, int32) {
	o.w.rec(map[string]any{"fn": "setsockopt", "fd": fd, "level": 1, "opt": 2, "val": thSockaddr(addr, port), "len": 16})
	return thPop(&o.w.setsock)
}
func (o thOS) Bind(fd int32, addr string, port int32) (int32, int32) {
	o.w.rec(map[string]any{"fn": "bind", "fd": fd, "addr": thSockaddr(addr, port)})
	return thPop(&o.w.binds)
}
func (o thOS) Listen(fd, backlog int32) (int32, int32) {
	o.w.rec(map[string]any{"fn": "listen", "fd": fd, "backlog": backlog})
	return thPop(&o.w.listens)
}
func (o thOS) Accept(fd int32) (int32, int32) {
	o.w.rec(map[string]any{"fn": "accept", "fd": fd})
	return thPop(&o.w.accepts)
}

// thGame é o connection.GameEnv do ExitCommunication: as conexões do teste
// estão em estados em que Process não pergunta nada ao jogo.
type thGame struct{ cnGame }

func newThWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *thWorld {
	t.Helper()
	w := &thWorld{ioWorld: newIoWorld(t, emu, r), tab: &connection.Table{}, peer: map[int32]string{}}
	w.ioWorld.tab = w.tab
	for i := range w.conns {
		w.tab.Conns[i] = *w.conns[i]
		w.conns[i] = &w.tab.Conns[i]
		w.writeExtra(i)
	}
	w.th.TCPSocket = int32(binary.LittleEndian.Uint32(w.get(tdTCPSocket, 4)))
	v := w.get(tdAcceptor, 4)
	w.th.AcceptorThread = binary.LittleEndian.Uint32(v)
	w.th.AcceptorThreadPID = int32(binary.LittleEndian.Uint32(w.get(tdAcceptorPID, 4)))
	w.th.GamePort = 7100 + r.Int32N(100)
	w.th.BindAddress = []string{"10.0.0.1", "0.0.0.0"}[r.IntN(2)]
	w.u32(tdGamePort, uint32(w.th.GamePort))
	w.put(tdGameAddress, append([]byte(w.th.BindAddress), 0))
	a := w.get(cmActive, 4)
	w.cm.ActiveConnections = int32(binary.LittleEndian.Uint32(a))
	return w
}

func (w *thWorld) i32s(v [][2]int32) []any {
	out := make([]any, len(v))
	for i, x := range v {
		out[i] = []int32{x[0], x[1]}
	}
	return out
}

// thPrepare sorteia o sistema operacional e o jogo da operação.
func (w *thWorld) thPrepare(r *rand.Rand, stream []byte) {
	w.ioWorld.prepare(r, stream)
	w.sock.writes = nil
	seed := r.Uint32()
	w.rng = glibcrand.New(seed)
	if err := w.emu.Seed(seed); err != nil {
		w.t.Fatal(err)
	}
	f := func() [2]int32 { return [][2]int32{{0, 0}, {0, 0}, {0, 0}, {-1, 9}}[r.IntN(4)] }
	w.fcntl = [][2]int32{f(), f()}
	w.closes = [][2]int32{f(), f()}
	w.setsock = [][2]int32{f(), [][2]int32{{0, 0}, {0, 0}, {-1, 22}, {1, 0}}[r.IntN(4)]} // o SO_REUSEADDR falha com qualquer resultado não zero
	w.binds = nil
	if r.IntN(4) == 0 { // o bind falha e insiste
		for n := 1 + r.IntN(3); n > 0; n-- {
			w.binds = append(w.binds, [2]int32{-1, 98})
		}
	}
	w.listens = [][2]int32{f()}
	w.accepts = nil
	for n := r.IntN(5); n > 0; n-- {
		w.accepts = append(w.accepts, [][2]int32{{40 + r.Int32N(10), 0}, {-1, 11}}[r.IntN(2)])
	}
	w.starts = []int32{1, 1, 0}
	r.Shuffle(len(w.starts), func(i, j int) { w.starts[i], w.starts[j] = w.starts[j], w.starts[i] })
	w.socketFd = []int32{100, 100, -1}[r.IntN(3)]
	w.acceptor = []uint32{0x7777, 0x7777, 0}[r.IntN(3)]
	w.exists = []int32{[]int32{1, 1, 1, 0}[r.IntN(4)]}
	w.running = nil
	w.sigs = nil
	w.sleeps = 0
	w.delay = nil
	w.peer = map[int32]string{}
	w.loginEnter = r.IntN(3) == 0
}

func (w *thWorld) qm(extra map[string]any) {
	m := map[string]any{
		"SocketWrite": w.i32s(w.sock.writes), "SocketRead": w.i32s(w.sock.reads), "SocketStream": hex.EncodeToString(w.sock.stream),
		"Poll": []int32{w.sock.poll[0], w.sock.poll[1]}, "GameRunning": b01(w.game), "GameThreadPID": ioGameThread,
		"KillRet": w.kill, "HandleLoginRet": w.login,
		"FcntlRet": w.i32s(w.fcntl), "CloseRet": w.i32s(w.closes), "SetsockoptRet": w.i32s(w.setsock),
		"BindRet": w.i32s(w.binds), "ListenRet": w.i32s(w.listens), "Accept": w.i32s(w.accepts),
		"StartThreadRet": w.starts, "StartAcceptorRet": []uint32{w.acceptor}, "FileExists": w.exists,
		"SocketFd": w.socketFd, "HandleLoginEnter": b01(w.loginEnter),
	}
	var run []int
	for _, x := range w.running {
		run = append(run, b01(x))
	}
	m["GameRunningSeq"] = run
	m["Sigwait"] = w.sigs
	peer := map[string]any{}
	for s, ip := range w.peer {
		var a [4]int
		fmt.Sscanf(ip, "%d.%d.%d.%d", &a[0], &a[1], &a[2], &a[3])
		peer[fmt.Sprint(s)] = a[:]
	}
	m["PeerAddress"] = peer
	for k, v := range extra {
		m[k] = v
	}
	if err := w.emu.QMData(m); err != nil {
		w.t.Fatal(err)
	}
}

func (w *thWorld) thStep(r *rand.Rand, where string) {
	t := w.t
	if r.IntN(20) == 0 {
		i := r.IntN(ioConns)
		w.shuffle(r, i)
		w.writeExtra(i)
	}
	env := thEnv{ioEnv{w.ioWorld}, w}
	osys := thOS{w}
	var o emuclient.Result
	var goRet, emuRet any
	extra := map[string]any{}
	w.masked = false
	switch k := r.IntN(8); k {
	case 0, 1, 2: // a thread de um cliente
		w.put(tdOwnStacks, []byte{0})
		free := r.IntN(ioConns + 1)
		for i, c := range w.conns {
			if i == free {
				c.State = connection.StateFree
			} else if c.State == connection.StateFree {
				c.State = []int32{1, 4, 7}[r.IntN(3)]
			}
			// o anel vazio: o SendData do SIGUSR2 não leva o lixo da pilha
			// do original (a fatia 2 compara o SendData com o anel cheio)
			c.Commit = c.Read
			w.writeConn(i)
		}
		fd := 20 + r.Int32N(30)
		var stream []byte
		if r.IntN(2) == 0 { // o login: um pacote aberto
			stream = append(binary.LittleEndian.AppendUint16(nil, 5), 1, 2, 3, 4, 5)
		}
		w.thPrepare(r, stream)
		w.peer[fd] = fmt.Sprintf("10.0.%d.%d", r.IntN(256), 1+r.IntN(250))
		w.game = r.IntN(6) != 0
		for n := r.IntN(10); n > 0; n-- {
			w.sigs = append(w.sigs, []int32{1, 3, 10, 10, 10, 12, 13, 14, 29, 29, 29}[r.IntN(11)])
		}
		w.sigs = append(w.sigs, 1) // o SIGHUP fecha a conexão: o fim
		// sem dados ainda (EAGAIN): ReceiveCommand devolve verdadeiro e a
		// thread entra nos sinais; cada leitura seguinte pode ser outro EAGAIN
		w.sock.reads, w.sock.writes = nil, nil
		for n := r.IntN(6); n >= 0; n-- {
			w.sock.reads = append(w.sock.reads, [][2]int32{{-1, 11}, {-1, 11}, {1000, 0}}[r.IntN(3)])
		}
		if r.IntN(3) == 0 {
			w.sock.writes = [][2]int32{{-1, 32}}
		}
		// o jogo solta a conexão (DelayThread grava o estado 7)
		c := w.firstFree()
		w.delay, w.delays = &w.tab.Conns[c], 80
		acts := make([][][]uint32, w.delays)
		for j := range acts {
			acts[j] = [][]uint32{{cnAddr(c) + ioState, 7}}
		}
		extra["DelayThread"] = acts
		handle := r.IntN(2) == 0
		if handle {
			where += fmt.Sprintf(" HandleConnection(%d)", fd)
		} else {
			where += fmt.Sprintf(" CommunicationThread(%d)", fd)
		}
		w.qm(extra)
		if handle {
			o = call(t, w.emu, "_Z16HandleConnectionPv", fd)
			w.cm.HandleConnection(fd, w.tab, env, &w.sock, osys)
			goRet, emuRet = int32(0), int32(o.EAX)
		} else {
			o = call(t, w.emu, "_Z19CommunicationThreadi", fd)
			w.cm.CommunicationThread(fd, w.tab, env, &w.sock, osys)
		}
		w.delay, w.delays = nil, 0
	case 3:
		w.thPrepare(r, nil)
		w.put(tdOwnStacks, []byte{0})
		for n := r.IntN(4); n > 0; n-- {
			w.running = append(w.running, true)
		}
		w.game = false
		if r.IntN(3) == 0 {
			w.cm.ActiveConnections = 1 + r.Int32N(3)
			w.u32(cmActive, uint32(w.cm.ActiveConnections))
			w.sleeps = 1 + r.IntN(3)
			acts := make([][][]uint32, w.sleeps)
			acts[w.sleeps-1] = [][]uint32{{cmActive, 0}}
			for i := range acts[:w.sleeps-1] {
				acts[i] = [][]uint32{}
			}
			extra["Sleep"] = acts
		}
		if r.IntN(10) == 0 {
			w.cm.ActiveConnections = connection.MaxConnections - r.Int32N(2)
			w.u32(cmActive, uint32(w.cm.ActiveConnections))
		}
		if w.sleeps == 0 { // as threads que o stub "iniciou" acabam no primeiro sleep
			w.sleeps = 1
			extra["Sleep"] = [][][]uint32{{{cmActive, 0}}}
		}
		where += " AcceptorThreadLoop"
		w.qm(extra)
		o = call(t, w.emu, "_Z18AcceptorThreadLoopPv", 0)
		w.cm.AcceptorThreadLoop(&w.th, env, osys)
		goRet, emuRet = int32(0), int32(o.EAX)
	case 4:
		w.thPrepare(r, nil)
		where += " OpenSocket"
		if len(w.binds) > 0 {
			extra["Sleep"] = [][][]uint32{}
		}
		w.qm(extra)
		o = call(t, w.emu, "_Z10OpenSocketv")
		goRet, emuRet = w.th.OpenSocket(env, osys), o.EAX&0xff != 0
	case 5:
		w.thPrepare(r, nil)
		where += " InitCommunication"
		w.qm(extra)
		o = call(t, w.emu, "_Z17InitCommunicationv")
		err := w.cm.InitCommunication(&w.th, env, osys)
		w.put(tdOwnStacks, []byte{0}) // as pilhas próprias não existem no Go
		goRet = fmt.Sprint(err)
		emuRet = "<nil>"
		if o.Thrown != nil {
			emuRet = o.ThrownText()
			o.Thrown = nil
		}
	default:
		w.thPrepare(r, nil)
		for i, c := range w.conns { // estados em que Process não pergunta nada ao jogo
			if c.State == connection.StateLogin || c.State == connection.StateGame || c.State == connection.StateDead || c.State == connection.StateLogout {
				c.State = []int32{1, 2, 7}[r.IntN(3)]
				w.writeConn(i)
			}
		}
		if r.IntN(2) == 0 { // a thread que aceita os clientes ainda roda
			w.th.AcceptorThreadPID = 3000 + r.Int32N(10)
			w.u32(tdAcceptorPID, uint32(w.th.AcceptorThreadPID))
		}
		where += " ExitCommunication"
		w.qm(extra)
		o = call(t, w.emu, "_Z17ExitCommunicationv")
		w.cm.ExitCommunication(&w.th, w.tab, thGame{}, nil, env, osys)
	}
	w.compare(where, o, goRet, emuRet)
	w.thCompare(where)
}

// firstFree é a conexão que AssignFreeConnection vai dar.
func (w *thWorld) firstFree() int {
	for i := range w.tab.Conns {
		if w.tab.Conns[i].State == connection.StateFree {
			return i
		}
	}
	w.t.Fatal("nenhuma conexão livre")
	return -1
}

// thCompare compara as globais das threads e o estado das conexões.
func (w *thWorld) thCompare(where string) {
	t := w.t
	g := fmt.Sprint(w.th.TCPSocket, w.th.AcceptorThread, w.th.AcceptorThreadPID, w.cm.ActiveConnections)
	e := fmt.Sprint(int32(binary.LittleEndian.Uint32(w.get(tdTCPSocket, 4))), binary.LittleEndian.Uint32(w.get(tdAcceptor, 4)),
		int32(binary.LittleEndian.Uint32(w.get(tdAcceptorPID, 4))), int32(binary.LittleEndian.Uint32(w.get(cmActive, 4))))
	if g != e {
		t.Fatalf("%s: TCPSocket, AcceptorThread, AcceptorThreadPID, ActiveConnections Go %s, original %s", where, g, e)
	}
	for i, c := range w.conns {
		a := cnAddr(i)
		g := fmt.Sprint(c.State, c.Socket, c.ConnectionIsOk, c.ClosingIsDelayed, c.IPAddress)
		ok := w.get(a+0x4850, 2)
		e := fmt.Sprint(int32(binary.LittleEndian.Uint32(w.get(a+ioState, 4))), int32(binary.LittleEndian.Uint32(w.get(a+ioSockOff, 4))),
			ok[0] != 0, ok[1] != 0, cString(w.get(a+0x482c, 16)))
		if g != e {
			t.Fatalf("%s: conexão %d (estado, socket, ok, atrasado, IP) Go %s, original %s", where, i, g, e)
		}
	}
}

func TestCommunicationThreadsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 150
	}
	inShards(t, 2, worlds, 12201, 241, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z5printiPcz", "_ZN9Semaphore4downEv", "_ZN9Semaphore2upEv", "_Z11DelayThreadii",
			"_Z11GameRunningv", "_Z16GetGameThreadPIDv", "_Z11HandleLoginP11TConnection",
			"_Z11StartThreadPFiPvES_jb", "_Z11StartThreadPFiPvES_b", "_Z10JoinThreadm", "_Z10FileExistsPc",
			"_ZN27TQueryManagerConnectionPool4initEv", "_ZN27TQueryManagerConnectionPool4exitEv",
			"_ZN14TRSAPrivateKey4initEPKcS1_"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := newThWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.thStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}

// writeExtra grava o que a fatia 2 não grava: ConnectionIsOk,
// ClosingIsDelayed, o IP e o PID.
func (w *thWorld) writeExtra(i int) {
	c, a := w.conns[i], cnAddr(i)
	w.put(a+0x4850, []byte{byte(b01(c.ConnectionIsOk)), byte(b01(c.ClosingIsDelayed))})
	ip := make([]byte, 16)
	copy(ip, c.IPAddress)
	w.put(a+0x482c, ip)
	w.u32(a+0x4824, uint32(c.PID))
}
