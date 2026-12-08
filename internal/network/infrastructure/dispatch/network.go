package dispatch

import (
	"fmt"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"os"
	"sync"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/communication"
	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/crypto"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/sessionlink"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/tcpserver"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
)

// Game é o jogo como a rede o vê. O composition root dá o realm, que o
// implementa só com os tipos do protocolo do jogo e primitivos (a rede não
// importa o jogo, nem o jogo a rede).
type Game interface {
	// o relógio, os logs e o estado do jogo (main.c, writer.c)
	Round() uint32
	Error(text string)
	Print(level int32, text string)
	Log(file, text string)
	InitLog(name string)
	GameRunning() bool
	GameStarting() bool
	GameEnding() bool
	GameThreadPID() int32
	CheckRight(id uint32, right int32) bool
	Rand() uint32 // rand (glibc), o mesmo do jogo
	PlayersOnline() int32
	NewbiesOnline() int32
	OrderBufferSpace() int32
	// a configuração do mundo: os limites, o endereço e o mundo privado
	WorldLimits() (maxPlayers, premiumBuffer, maxNewbies, premiumNewbies int32)
	GameAddress() (addr string, port int32)
	PrivateWorld() bool
	// o pool dos personagens; o slot é opaco e implementa o
	// communication.Slot
	AssignPlayerPoolSlot(id uint32, dontWait bool) any
	IncreasePlayerPoolSlotSticky(slot any)
	DecreasePlayerPoolSlotSticky(slot any)
	DecreasePlayerPoolSlotStickyOf(id uint32)
	ReleasePlayerPoolSlot(slot any)
	IsPlayerOnline(name string) bool
	// o personagem e as criaturas
	PlayerExists(id uint32) bool
	PlayerState(id uint32) (ok, dying, loggingOut bool, name string, conn encode.Sink)
	PlayerPosition(id uint32) (x, y, z int32, ok bool)
	CreatureExists(id uint32) bool
	CreaturePosition(id uint32) (x, y, z int32)
	// KnowingHead e SetKnowingHead são o TCreature::FirstKnowingConnection
	// da criatura id: a lista de quem a conhece é a da criatura, a mesma
	// que o destrutor e o AnnounceChangedCreature percorrem.
	KnowingHead(id uint32) *kernel.KnownCreature
	SetKnowingHead(id uint32, k *kernel.KnownCreature)
	ClearConnection(id uint32)
	StartLogout(id uint32, force, flag bool)
	LogoutPossible(id uint32) int32
	DecrementIsOnlineOrder(id uint32)
	TakeOver(id uint32, conn encode.Sink)
	NewPlayer(conn encode.Sink, id uint32) (name string, ok bool)
	// o cliente (sending.c) e os comandos (receiving.c)
	SendPing(conn encode.Sink)
	SendMessage(conn encode.Sink, mode int32, text string)
	Commands() decode.Commands
}

// TerminalVersion é a versão mínima de cada tipo de terminal: 770 nos três
// (TERMINALVERSION, 0x081283c0).
var TerminalVersion = [3]int32{770, 770, 770}

// Network é a rede do jogo: as conexões (connections.c), as threads da
// comunicação (communication.c), o envio (sending.c) e o despacho dos
// pacotes (receiving.c). Implementa o realm.Network.
type Network struct {
	Game    Game
	K       *posix.Kernel
	Threads tcpserver.Threads
	QM      *sessionlink.Link
	Key     *crypto.RSAPrivateKey // a chave do operador (os primos não estão no repositório)
	// PortOverride troca a porta da configuração do mundo por Port (os
	// testes usam a 0, a livre).
	PortOverride bool
	Port         int32
	// Bind, se não vazio, troca o endereço em que o servidor escuta (o do
	// mundo continua o que o login server anuncia: no Docker o jogo escuta
	// em 0.0.0.0 e anuncia 127.0.0.1).
	Bind string

	comm  communication.Comm
	thr   communication.Threads
	conns connection.Table
	queue connection.SendQueue
	login communication.LoginConfig
	rsaMu sync.Mutex
	mu    sync.Mutex
	sinks map[*connection.Conn]*Sink
}

// Addr é o endereço em que o servidor escuta ("" sem o socket).
func (n *Network) Addr() string {
	if n.thr.TCPSocket < 0 {
		return ""
	}
	return n.K.Addr(n.thr.TCPSocket)
}

func (n *Network) os() tcpserver.OS { return tcpserver.OS{K: n.K, Threads: n.Threads} }

// sink é a conexão vista pelo jogo (uma por TConnection, sempre a mesma).
func (n *Network) sink(c *connection.Conn) *Sink {
	if c == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	s := n.sinks[c]
	if s == nil {
		s = &Sink{n: n, c: c, Sender: connection.Sender{OutBuffer: &c.OutBuffer, Queue: &n.queue}}
		n.sinks[c] = s
		c.SetHandle(s)
	}
	return s
}

// connOf é a TConnection de uma conexão do jogo (nil: nenhuma).
func connOf(s any) *connection.Conn {
	if k, ok := s.(*Sink); ok && k != nil {
		return k.c
	}
	return nil
}

// os módulos (main.c chama InitConnections, InitCommunication e os Exit)

// Init começa o módulo.
func (n *Network) Init(module string) error {
	switch module {
	case "InitConnections":
		n.sinks = map[*connection.Conn]*Sink{}
		n.conns.InitConnections() // origin: InitConnections (connections.c)
		n.queue.Log = n.Game
	case "InitCommunication":
		var c communication.Config
		c.MaxPlayers, c.PremiumPlayerBuffer, c.MaxNewbies, c.PremiumNewbieBuffer = n.Game.WorldLimits()
		n.comm.Config, n.comm.Mutex = c, &sync.Mutex{}
		n.thr.BindAddress, n.thr.GamePort = n.Game.GameAddress()
		if n.PortOverride {
			n.thr.GamePort = n.Port
		}
		if n.Bind != "" {
			n.thr.BindAddress = n.Bind
		}
		n.login = communication.LoginConfig{PrivateWorld: n.Game.PrivateWorld(), TerminalVersion: TerminalVersion}
		return n.comm.InitCommunication(&n.thr, ioEnv{n}, n.os()) // origin: InitCommunication (communication.c)
	}
	return nil
}

// Exit termina o módulo.
func (n *Network) Exit(module string) {
	switch module {
	case "ExitCommunication":
		n.comm.ExitCommunication(&n.thr, &n.conns, gameEnv{n}, links{n}, ioEnv{n}, n.os()) // origin: ExitCommunication (communication.c)
	case "ExitConnections":
		n.conns.ExitConnections() // origin: ExitConnections (connections.c)
	}
}

// a batida do jogo

// ReceiveData é o ReceiveData() do laço: o comando de cada conexão com um
// pacote pendente. O RESULT que escapa sobe.
func (n *Network) ReceiveData() error {
	cmds := n.Game.Commands()
	cmds.Dispatch = dispatchEnv{n}
	return cmds.ReceiveAll(func(c decode.Conn) error { return cmds.ReceiveData(c, cmds) }) // origin: ReceiveData (receiving.c)
}
func (n *Network) ProcessConnections() { n.conns.ProcessConnections(ioEnv{n}, gameEnv{n}, links{n}) } // origin: ProcessConnections (connections.c)
func (n *Network) NetLoadCheck() { // origin: NetLoadCheck (communication.c)
	n.comm.NetLoadCheck(ioEnv{n}, &n.conns, ioEnv{n}, func(c *connection.Conn) { n.Game.SendPing(n.sink(c)) })
}
func (n *Network) NetLoadSummary()   { n.comm.NetLoadSummary(ioEnv{n}) }                              // origin: NetLoadSummary (communication.c)
func (n *Network) SendAll()          { n.queue.SendAll(func(pid, sig int32) { n.K.Kill(pid, sig) }) } // origin: SendAll (sending.c)
func (n *Network) LagDetected() bool { return n.comm.LagDetected(ioEnv{n}) }                          // origin: LagDetected (communication.c)

// Connections são as conexões do GetFirstConnection e do GetNextConnection.
func (n *Network) Connections() []encode.Sink {
	var ss []encode.Sink
	for c := n.conns.GetFirstConnection(); c != nil; c = n.conns.GetNextConnection() {
		ss = append(ss, n.sink(c))
	}
	return ss
}

// a conexão de um jogador (TConnection)

func (n *Network) State(s encode.Sink) int32 {
	if c := connOf(s); c != nil {
		return c.State
	}
	return 0
}
func (n *Network) IPAddress(s encode.Sink) string { return connOf(s).GetIPAddress(ioEnv{n}) } // origin: TConnection::GetIPAddress (connections.c)
func (n *Network) EnterGame(s encode.Sink)        { connOf(s).EnterGame(ioEnv{n}) }           // origin: TConnection::EnterGame (connections.c)
func (n *Network) Logout(s encode.Sink, delay int32, flag bool) { // origin: TConnection::Logout (connections.c)
	connOf(s).Logout(delay, flag, ioEnv{n})
}
func (n *Network) Die(s encode.Sink)         { connOf(s).Die() }                    // origin: TConnection::Die (connections.c)
func (n *Network) Name(s encode.Sink) string { return connOf(s).GetName(ioEnv{n}) } // origin: TConnection::GetName (connections.c)
func (n *Network) Terminal(s encode.Sink) (typ, version int32) {
	c := connOf(s)
	return c.TerminalType, c.TerminalVersion
}

// Sink é a TConnection como o sending.c a vê: o buffer de saída e a janela
// de visão (encode.Viewer).
type Sink struct {
	connection.Sender
	n *Network
	c *connection.Conn
}

var _ encode.Viewer = (*Sink)(nil)

func (s *Sink) Position() (x, y, z int32) { return s.c.GetPosition(ioEnv{s.n}) } // origin: TConnection::GetPosition (connections.c)

// ViewOrigin é a distância do jogador ao canto da janela (o OffsetX/Y da
// TConnection, positivo: 8 e 6); o canto é a posição menos ela.
func (s *Sink) ViewOrigin() (dx, dy int32)              { return s.c.OffsetX, s.c.OffsetY }
func (s *Sink) ViewSize() (w, h int32)                  { return s.c.Width, s.c.Height }
func (s *Sink) KnownCreature(id uint32, upd bool) int32 { return s.c.KnownCreature(id, upd) } // origin: TConnection::KnownCreature (connections.c)
func (s *Sink) NewKnownCreature(id uint32) uint32 { // origin: TConnection::NewKnownCreature (connections.c)
	return s.c.NewKnownCreature(id, ioEnv{s.n}, links{s.n})
}
func (s *Sink) IsVisible(x, y, z int32) bool { return s.c.IsVisible(x, y, z, ioEnv{s.n}) } // origin: TConnection::IsVisible (connections.c)

// ioEnv: o lado de fora das threads da comunicação e das conexões
// (communication.ThreadEnv, LoginEnv e connection.Env).
type ioEnv struct{ n *Network }

var (
	_ communication.ThreadEnv = ioEnv{}
	_ communication.LoginEnv  = ioEnv{}
)

func (e ioEnv) Error(text string)              { e.n.Game.Error(text) }
func (e ioEnv) Print(level int32, text string) { e.n.Game.Print(level, text) }
func (e ioEnv) Round() uint32                  { return e.n.Game.Round() }
func (e ioEnv) InitLog(name string)            { e.n.Game.InitLog(name) }
func (e ioEnv) Log(file, text string)          { e.n.Game.Log(file, text) }
func (e ioEnv) PlayersOnline() int32           { return e.n.Game.PlayersOnline() }
func (e ioEnv) NewbiesOnline() int32           { return e.n.Game.NewbiesOnline() }
func (e ioEnv) OrderBufferSpace() int32        { return e.n.Game.OrderBufferSpace() }
func (e ioEnv) PlayerExists(id uint32) bool    { return e.n.Game.PlayerExists(id) }
func (e ioEnv) ClearConnection(id uint32)      { e.n.Game.ClearConnection(id) }
func (e ioEnv) StartLogout(id uint32, force, flag bool) {
	e.n.Game.StartLogout(id, force, flag)
}
func (e ioEnv) PlayerPosition(id uint32) (x, y, z int32, ok bool) { return e.n.Game.PlayerPosition(id) }
func (e ioEnv) GetPID() int32                                     { return e.n.Threads.Current().Pid() } // origin: getpid (libc)
func (e ioEnv) PeerAddress(socket int32) string                   { return e.n.K.PeerAddr(socket) }      // origin: getpeername e inet_ntoa (libc)
func (e ioEnv) Rand() uint32                                      { return e.n.Game.Rand() }
func (e ioEnv) Kill(pid, sig int32)                               { e.n.K.Kill(pid, sig) } // origin: kill (libc)

func (e ioEnv) Encrypt(key *[16]byte, block []byte) { // origin: TXTEASymmetricKey::encrypt (crypto.c)
	var k crypto.XTEAKey
	k.SetKey(key[:])
	k.EncryptBlock(block)
}
func (e ioEnv) Decrypt(key *[16]byte, block []byte) { // origin: TXTEASymmetricKey::decrypt (crypto.c)
	var k crypto.XTEAKey
	k.SetKey(key[:])
	k.DecryptBlock(block)
}
func (e ioEnv) RandR(seed *uint32) int32 { return glibcrand.RandR(seed) } // origin: rand_r (glibc)
func (e ioEnv) DelayThread(s, ms int32) { // origin: DelayThread (threads.c)
	time.Sleep(time.Duration(s)*time.Second + time.Duration(ms)*time.Millisecond)
}
func (e ioEnv) GameRunning() bool          { return e.n.Game.GameRunning() }
func (e ioEnv) GameStarting() bool         { return e.n.Game.GameStarting() }
func (e ioEnv) GameEnding() bool           { return e.n.Game.GameEnding() }
func (e ioEnv) GameThreadPID() int32       { return e.n.Game.GameThreadPID() }
func (e ioEnv) Signal(pid, sig int32) bool { return e.n.K.Kill(pid, sig) } // origin: kill (libc)
func (e ioEnv) HandleLogin(c *connection.Conn) bool { // origin: HandleLogin (communication.c)
	return e.n.comm.HandleLogin(c, &e.n.login, e, e.n.os())
}
func (e ioEnv) QueryManager() communication.QueryManager { return e.n.QM.Borrow() } // origin: TQueryManagerPoolConnection (query.c)
func (e ioEnv) AssignPlayerPoolSlot(id uint32, dontWait bool) communication.Slot { // origin: AssignPlayerPoolSlot (crplayer.c)
	if s, ok := e.n.Game.AssignPlayerPoolSlot(id, dontWait).(communication.Slot); ok {
		return s
	}
	return nil
}
func (e ioEnv) IncreasePlayerPoolSlotSticky(s communication.Slot) {
	e.n.Game.IncreasePlayerPoolSlotSticky(s)
}
func (e ioEnv) DecreasePlayerPoolSlotSticky(s communication.Slot) {
	e.n.Game.DecreasePlayerPoolSlotSticky(s)
}
func (e ioEnv) ReleasePlayerPoolSlot(s communication.Slot) { e.n.Game.ReleasePlayerPoolSlot(s) }
func (e ioEnv) IsPlayerOnline(name string) bool            { return e.n.Game.IsPlayerOnline(name) }

// RSADecrypt decifra o bloco com a chave do servidor (o RSAMutex).
func (e ioEnv) RSADecrypt(block []byte) error { // origin: TRSAPrivateKey::decrypt (crypto.c)
	e.n.rsaMu.Lock()
	defer e.n.rsaMu.Unlock()
	if e.n.Key == nil {
		return fmt.Errorf("no RSA key")
	}
	return e.n.Key.Decrypt(block)
}

func (e ioEnv) StartConnection(fd int32) bool { // origin: StartThread(HandleConnection) (threads.c)
	n := e.n
	return n.Threads.Start(func() { n.comm.HandleConnection(fd, &n.conns, e, n.os(), n.os()) }) != 0
}
func (e ioEnv) StartAcceptor() uint32 { // origin: StartThread(AcceptorThreadLoop) (threads.c)
	n := e.n
	return n.Threads.Start(func() { n.comm.AcceptorThreadLoop(&n.thr, e, n.os()) })
}
func (e ioEnv) JoinThread(id uint32)        { e.n.Threads.Join(id) } // origin: JoinThread (threads.c)
func (e ioEnv) FileExists(path string) bool { _, err := os.Stat(path); return err == nil }
func (e ioEnv) InitQueryManagerPool()       { e.n.QM.Init() }
func (e ioEnv) ExitQueryManagerPool()       { e.n.QM.Exit() }
func (e ioEnv) InitPrivateKey() { // origin: TRSAPrivateKey::init (crypto.c), com a chave do operador
	if e.n.Key == nil {
		e.Error("InitPrivateKey: Kein privater Schl\xfcssel.\n")
	}
}

// gameEnv: o jogo visto pelo processamento e pelo login das conexões
// (connection.GameEnv).
type gameEnv struct{ n *Network }

var _ connection.GameEnv = gameEnv{}

func (e gameEnv) GameRunning() bool                      { return e.n.Game.GameRunning() }
func (e gameEnv) CheckRight(id uint32, right int32) bool { return e.n.Game.CheckRight(id, right) }
func (e gameEnv) SendPing(c *connection.Conn)            { e.n.Game.SendPing(e.n.sink(c)) } // origin: SendPing (sending.c)
func (e gameEnv) SendMessage(c *connection.Conn, mode int32, text string) { // origin: SendMessage (sending.c)
	e.n.Game.SendMessage(e.n.sink(c), mode, text)
}
func (e gameEnv) Log(file, text string) { e.n.Game.Log(file, text) }
func (e gameEnv) Player(id uint32) (ok, dying, loggingOut bool, name string, conn *connection.Conn) {
	var s encode.Sink
	ok, dying, loggingOut, name, s = e.n.Game.PlayerState(id)
	return ok, dying, loggingOut, name, connOf(s)
}
func (e gameEnv) LogoutPossible(id uint32) int32 { return e.n.Game.LogoutPossible(id) }
func (e gameEnv) DecreasePlayerPoolSlotSticky(id uint32) {
	e.n.Game.DecreasePlayerPoolSlotStickyOf(id)
}
func (e gameEnv) DecrementIsOnlineOrder(id uint32)       { e.n.Game.DecrementIsOnlineOrder(id) }
func (e gameEnv) TakeOver(id uint32, c *connection.Conn) { e.n.Game.TakeOver(id, e.n.sink(c)) } // origin: TPlayer::TakeOver (crplayer.c)
func (e gameEnv) NewPlayer(c *connection.Conn, id uint32) (string, bool) { // origin: TPlayer::TPlayer (crplayer.c)
	return e.n.Game.NewPlayer(e.n.sink(c), id)
}

// links: a lista de quem conhece cada criatura (o FirstKnowingConnection
// do TCreature, que fica na criatura, no jogo).
type links struct{ n *Network }

var _ connection.Links = links{}

func (l links) Exists(id uint32) bool                    { return l.n.Game.CreatureExists(id) }
func (l links) Head(id uint32) *connection.KnownCreature { return l.n.Game.KnowingHead(id) }
func (l links) SetHead(id uint32, k *connection.KnownCreature) {
	l.n.Game.SetKnowingHead(id, k)
}
func (l links) Position(id uint32) (x, y, z int32) { return l.n.Game.CreaturePosition(id) }

// dispatchEnv: o despacho dos pacotes (decode.DispatchEnv).
type dispatchEnv struct{ n *Network }

var _ decode.DispatchEnv = dispatchEnv{}

func (e dispatchEnv) InData(c decode.Conn) (int32, []byte) {
	k := connOf(c)
	return k.InDataSize, k.InData[:]
}
func (e dispatchEnv) JoinGame(c decode.Conn, rb *stream.ReadBuffer) (bool, error) { // origin: TConnection::JoinGame (connections.c)
	return connOf(c).JoinGame(rb, ioEnv(e), gameEnv(e), links(e)), nil
}
func (e dispatchEnv) ResetTimer(c decode.Conn, cmd int32) { connOf(c).ResetTimer(cmd, ioEnv(e)) } // origin: TConnection::ResetTimer (connections.c)
func (e dispatchEnv) DecrementIsOnlineOrder(id uint32)    { e.n.Game.DecrementIsOnlineOrder(id) }
func (e dispatchEnv) Disconnect(c decode.Conn)            { connOf(c).Disconnect(ioEnv(e), links(e)) } // origin: TConnection::Disconnect (connections.c)
func (e dispatchEnv) Log(file, text string)               { e.n.Game.Log(file, text) }
func (e dispatchEnv) Connections() []decode.Conn {
	var cs []decode.Conn
	for _, s := range e.n.Connections() {
		cs = append(cs, s)
	}
	return cs
}
func (e dispatchEnv) DataPending(c decode.Conn) bool { return connOf(c).DataPending }
func (e dispatchEnv) ClearDataPending(c decode.Conn) { connOf(c).DataPending = false }
func (e dispatchEnv) PID(c decode.Conn) int32        { return connOf(c).GetPID(ioEnv(e)) } // origin: TConnection::GetPID (connections.c)
func (e dispatchEnv) Kill(pid, sig int32)            { e.n.K.Kill(pid, sig) }
