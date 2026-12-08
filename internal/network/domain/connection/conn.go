package connection

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// A conexão de um cliente (connections.c): o estado (livre, com thread,
// conectada, no login, no jogo, morrendo, saindo, fechando), o pacote que
// chegou, o terminal, a janela de visão, o personagem e a tabela das
// criaturas que o cliente conhece.

// Os estados de uma conexão (TConnection::State).
const (
	StateFree         = 0 // FREE
	StateAssigned     = 1 // ASSIGNED: tem uma thread
	StateConnected    = 2 // CONNECTED: tem um socket
	StateLogin        = 3 // LOGIN: esperando o pacote de entrada
	StateGame         = 4 // GAME
	StateDead         = 5 // DEAD: o personagem morreu
	StateLogout       = 6 // LOGOUT: o personagem está saindo
	StateDisconnected = 7 // DISCONNECTED: a thread vai fechar o socket
)

const (
	// MaxConnections é o tamanho do vetor de conexões (Connections[1100]).
	MaxConnections = 1100
	// KnownCreatures é o tamanho da tabela das criaturas conhecidas.
	KnownCreatures = 150
	// InDataSize é o tamanho do buffer de entrada.
	InDataSize = 0x7fe

	sigHUP = 1

	// os comandos que não contam como ação para o relógio de inatividade
	cmdStop          = 0x69
	cmdCancel        = 0xbe
	cmdRefreshField  = 0xc9
	cmdRefreshContnr = 0xca
	cmdPing          = 0x1e
	pingWindow       = 0x4f // segundos
	pingBack         = 100
	unknownIP        = "Unknown"
)

// KnownCreature é uma entrada da tabela das criaturas conhecidas: o estado
// (0 livre, 1 conhecida, 2 a atualizar), a criatura, a próxima entrada da
// lista de quem conhece essa criatura e a conexão dona da entrada.
//
// origin: KNOWNCREATURE (connections.c), 16 bytes
//
// O tipo é o do kernel, o mesmo da lista da criatura no jogo
// (TCreature::FirstKnowingConnection): Conn é a *Conn dona da entrada.
type KnownCreature = kernel.KnownCreature

// Conn é o TConnection.
//
// origin: TConnection (connections.c, 0x51f8 bytes): +0x0 (InHeader), +0x2
// (InData), +0x800 (InDataSize), +0x804 (WaitingForACK), +0x805 (o pacote pendente), +0x806 a +0x4828 (o
// OutBuffer), +0x481c (Random), +0x482c (IPAddress), +0x483c (a chave
// XTEA), +0x4850 (ConnectionIsOk), +0x4851 (ClosingIsDelayed), +0x4854
// (TimeStamp), +0x4858 (TimeStampAction), +0x485c (TerminalType), +0x4860
// (TerminalVersion), +0x4864 a +0x4870 (a janela: OffsetX, OffsetY, Width,
// Height), +0x4874 (CharacterID), +0x4878 (Name), +0x4898
// (KnownCreatureTable)
type Conn struct {
	OutBuffer
	InHeader                   [2]byte // +0x0: o tamanho de dentro do pacote criptografado
	InData                     [InDataSize]byte
	InDataSize                 int32
	WaitingForACK              bool // +0x804: o comando lido espera a thread do jogo
	DataPending                bool
	Random                     uint32
	IPAddress                  string
	Key                        [16]byte
	ConnectionIsOk             bool
	ClosingIsDelayed           bool
	TimeStamp, TimeStampAction uint32
	TerminalType               int32
	TerminalVersion            int32
	OffsetX, OffsetY           int32
	Width, Height              int32
	CharacterID                uint32
	Name                       string
	Known                      [KnownCreatures]KnownCreature

	handle any // a conexão vista de fora (a do jogo), para quem só tem a entrada
}

// SetHandle guarda a conexão vista de fora; Handle a devolve (nil: nenhuma).
func (c *Conn) SetHandle(h any) { c.handle = h }
func (c *Conn) Handle() any     { return c.handle }

// Env é o que a conexão pede de fora: o relógio, o personagem, o sistema
// operacional e o log.
type Env interface {
	Log
	Round() uint32                           // RoundNr
	PlayerExists(id uint32) bool             // GetPlayer(id) != NULL
	ClearConnection(id uint32)               // TPlayer::ClearConnection
	StartLogout(id uint32, force, flag bool) // TCreature::StartLogout
	PlayerPosition(id uint32) (x, y, z int32, ok bool)
	GetPID() int32                   // getpid
	PeerAddress(socket int32) string // getpeername e inet_ntoa
	Rand() uint32                    // rand
	Kill(pid, signal int32)
}

func (c *Conn) errorf(env Env, format string, args ...any) { env.Error(fmt.Sprintf(format, args...)) }

// NewConn é a conexão livre do começo do jogo.
//
// origin: TConnection::TConnection @0x080cace0 (connections.c)
func NewConn() *Conn { return &Conn{} }

func (c *Conn) playing() bool { return c.State == StateGame || c.State == StateDead }

// ResetTimer marca a hora do último pacote e, se o comando é uma ação (não
// parar, cancelar, pedir o campo ou o container de novo, nem o ping), a da
// última ação.
//
// origin: TConnection::ResetTimer @0x080cb0c0 (connections.c)
func (c *Conn) ResetTimer(cmd int32, env Env) {
	if !c.playing() {
		return
	}
	c.TimeStamp = env.Round()
	switch cmd {
	case cmdStop, cmdCancel, cmdRefreshField, cmdRefreshContnr, cmdPing:
		return
	}
	c.TimeStampAction = env.Round()
}

// EmergencyPing manda um ping ao cliente que está no jogo e, se o último
// pacote foi há menos de 80 segundos, finge que foi há 100.
//
// origin: TConnection::EmergencyPing @0x080cb120 (connections.c)
func (c *Conn) EmergencyPing(env Env, ping func(*Conn)) {
	if !c.playing() {
		return
	}
	if now := env.Round(); now-c.TimeStamp <= pingWindow {
		c.TimeStamp = now - pingBack
	}
	ping(c)
}

// GetPID é a thread da conexão (0 na livre, com o erro).
//
// origin: TConnection::GetPID @0x080cb170 (connections.c)
func (c *Conn) GetPID(env Env) int32 {
	if c.State == StateFree {
		c.errorf(env, "TConnection::GetPID: Verbindung ist nicht zugewiesen.\n")
		return 0
	}
	return c.PID
}

// GetSocket é o socket (−1 sem conexão, com o erro).
//
// origin: TConnection::GetSocket @0x080cb1a0 (connections.c)
func (c *Conn) GetSocket(env Env) int32 {
	if uint32(c.State) <= StateAssigned {
		c.errorf(env, "TConnection::GetSocket: Verbindung ist nicht angeschlossen.\n")
		return -1
	}
	return c.Socket
}

// GetIPAddress é o IP do cliente ("Unknown" sem conexão, com o erro).
//
// origin: TConnection::GetIPAddress @0x080cb1e0 (connections.c)
func (c *Conn) GetIPAddress(env Env) string {
	if uint32(c.State) <= StateAssigned {
		c.errorf(env, "TConnection::GetIPAddress: Verbindung ist nicht angeschlossen.\n")
		return unknownIP
	}
	return c.IPAddress
}

// Free libera a conexão.
//
// origin: TConnection::Free @0x080cb220 (connections.c)
func (c *Conn) Free() { c.State = StateFree }

// Assign dá a conexão à thread que a chamou.
//
// origin: TConnection::Assign @0x080cb230 (connections.c)
func (c *Conn) Assign(env Env) {
	if c.State != StateFree {
		c.errorf(env, "TConnection::Assign: Verbindung ist nicht frei.\n")
	}
	c.State, c.PID = StateAssigned, env.GetPID()
}

// Connect liga a conexão ao socket: o IP do cliente e o número aleatório
// do login.
//
// origin: TConnection::Connect @0x080cb280 (connections.c)
func (c *Conn) Connect(socket int32, env Env) {
	if c.State != StateAssigned {
		c.errorf(env, "TConnection::Connect: Verbindung ist keinem Thread zugewiesen .\n")
	}
	c.State, c.ConnectionIsOk, c.ClosingIsDelayed, c.Socket = StateConnected, true, true, socket
	c.IPAddress = env.PeerAddress(c.Socket)
	c.Random = env.Rand()
}

// Login passa ao estado do login.
// QUIRK: o erro do estado diz "TConnection::Connect".
//
// origin: TConnection::Login @0x080cb330 (connections.c)
func (c *Conn) Login(env Env) {
	if c.State != StateConnected {
		c.errorf(env, "TConnection::Connect: Ung\xfcltiger Verbindungs-Zustand %d.\n", c.State)
	}
	c.State = StateLogin
}

// EnterGame passa ao jogo.
//
// origin: TConnection::EnterGame @0x080cb6c0 (connections.c)
func (c *Conn) EnterGame(env Env) {
	if c.State != StateLogin {
		c.errorf(env, "TConnection::EnterGame: Ung\xfcltiger Verbindungszustand %d.\n", c.State)
	}
	c.State = StateGame
}

// Die marca a morte do personagem.
//
// origin: TConnection::Die @0x080cb700 (connections.c)
func (c *Conn) Die() {
	if c.State == StateGame {
		c.State = StateDead
	}
}

// Logout tira o personagem da conexão: ele começa a sair (flag: o de
// StartLogout) e a conexão fecha delay segundos depois.
//
// origin: TConnection::Logout @0x080cb720 (connections.c)
func (c *Conn) Logout(delay int32, flag bool, env Env) {
	if c.State < StateGame || c.State > StateLogout {
		c.errorf(env, "TConnection::Logout: Ung\xfcltiger Verbindungszustand %d.\n", c.State)
	}
	c.State = StateLogout
	if id := c.CharacterID; id != 0 && env.PlayerExists(id) {
		env.ClearConnection(id)
		env.StartLogout(id, false, flag)
	}
	c.CharacterID = 0
	c.TimeStamp = env.Round() + uint32(delay)
	c.ClosingIsDelayed = false
}

// Close fecha a conexão (a do login na hora; delayed: esperando o cliente).
//
// origin: TConnection::Close @0x080cb7e0 (connections.c)
func (c *Conn) Close(delayed bool, env Env) {
	if uint32(c.State) <= StateAssigned {
		c.errorf(env, "TConnection::Close: Ung\xfcltiger Verbindungszustand %d.\n", c.State)
	}
	c.ConnectionIsOk, c.ClosingIsDelayed = false, delayed
	if c.State == StateConnected {
		c.State = StateDisconnected
	}
}

// Disconnect corta a conexão: esquece as criaturas, marca o fim e acorda a
// thread com SIGHUP.
// QUIRK: o erro do estado diz "TConnection::Close".
//
// origin: TConnection::Disconnect @0x080cb850 (connections.c)
func (c *Conn) Disconnect(env Env, links Links) {
	if uint32(c.State) <= StateAssigned {
		c.errorf(env, "TConnection::Close: Ung\xfcltiger Verbindungszustand %d.\n", c.State)
	}
	c.ClearKnownCreatureTable(true, env, links)
	c.ConnectionIsOk = false
	c.State = StateDisconnected
	env.Kill(c.PID, sigHUP)
}

// GetPlayer é o personagem da conexão (0: nenhum; fora dos estados do jogo,
// o erro).
//
// origin: TConnection::GetPlayer @0x080cb900 (connections.c)
func (c *Conn) GetPlayer(env Env) uint32 {
	if c.State < StateLogin || c.State > StateLogout {
		c.errorf(env, "TConnection::GetPlayer: Ung\xfcltiger Verbindungszustand %d.\n", c.State)
		return 0
	}
	if c.CharacterID == 0 || !env.PlayerExists(c.CharacterID) {
		return 0
	}
	return c.CharacterID
}

// GetName é o nome do personagem ("" fora dos estados do jogo, com o erro).
//
// origin: TConnection::GetName @0x080cb950 (connections.c)
func (c *Conn) GetName(env Env) string {
	if c.State < StateLogin || c.State > StateLogout {
		c.errorf(env, "TConnection::GetName: Ung\xfcltiger Verbindungszustand %d.\n", c.State)
		return ""
	}
	return c.Name
}

// GetPosition é a posição do personagem (0, 0, 0 sem ele).
// QUIRK: o erro do estado é o de GetPlayer.
//
// origin: TConnection::GetPosition @0x080cb990 (connections.c)
func (c *Conn) GetPosition(env Env) (x, y, z int32) {
	if c.State < StateLogin || c.State > StateLogout {
		c.errorf(env, "TConnection::GetPlayer: Ung\xfcltiger Verbindungszustand %d.\n", c.State)
		return 0, 0, 0
	}
	if c.CharacterID == 0 {
		return 0, 0, 0
	}
	if x, y, z, ok := env.PlayerPosition(c.CharacterID); ok {
		return x, y, z
	}
	return 0, 0, 0
}

// IsVisible diz se o campo está na janela do cliente: na superfície só os
// andares da superfície; embaixo, até 2 andares acima ou abaixo; cada
// andar de diferença desloca a janela um campo na diagonal.
//
// origin: TConnection::IsVisible @0x080cba30 (connections.c)
func (c *Conn) IsVisible(x, y, z int32, env Env) bool {
	px, py, pz := c.GetPosition(env)
	if pz <= surface {
		if z > surface {
			return false
		}
	} else if uint32(z-pz+floorRange) > 2*floorRange {
		return false
	}
	d := pz - z
	sx := x + c.OffsetX - px - d
	sy := y + c.OffsetY - py - d
	return sx >= 0 && sx < c.Width && sy >= 0 && sy < c.Height
}

const (
	surface    = 7
	floorRange = 2
)

// RawSize é o cabeçalho e o InData juntos (+0x0 a +0x800).
const RawSize = 2 + InDataSize

// Raw é o cabeçalho e o InData juntos, como ReceiveCommand os lê.
func (c *Conn) Raw() (b [RawSize]byte) {
	copy(b[:2], c.InHeader[:])
	copy(b[2:], c.InData[:])
	return b
}

// SetRaw grava b no cabeçalho e no InData (a partir do +0x0).
func (c *Conn) SetRaw(b []byte) {
	copy(c.InHeader[:], b)
	if len(b) > 2 {
		copy(c.InData[:], b[2:])
	}
}
