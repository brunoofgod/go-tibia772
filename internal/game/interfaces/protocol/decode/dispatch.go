package decode

import (
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// O despacho dos pacotes do cliente (receiving.c, fatia 5b).

// DispatchEnv é o que ReceiveData pede além dos comandos: o pacote da
// conexão, o login, o relógio de inatividade e o fim da conexão.
type DispatchEnv interface {
	InData(c Conn) (size int32, data []byte) // TConnection::InDataSize e InData
	JoinGame(c Conn, rb *stream.ReadBuffer) (bool, error)
	ResetTimer(c Conn, cmd int32)
	DecrementIsOnlineOrder(id uint32)
	Disconnect(c Conn)
	Log(file, text string)
	Connections() []Conn     // GetFirstConnection/GetNextConnection
	DataPending(c Conn) bool // TConnection::+0x805: chegou um pacote
	ClearDataPending(c Conn) // o byte volta a 0
	PID(c Conn) int32        // TConnection::GetPID: a thread da conexão
	Kill(pid, signal int32)  // kill
}

// Handlers são os comandos que ReceiveData chama (Commands os implementa).
type Handlers interface {
	CQuitGame(c Conn)
	CGoPath(c Conn, rb *stream.ReadBuffer) error
	CGoDirection(c Conn, dx, dy int32) error
	CStop(c Conn)
	CRotate(c Conn, direction int32) error
	CMoveObject(c Conn, rb *stream.ReadBuffer) error
	CTradeObject(c Conn, rb *stream.ReadBuffer) error
	CInspectTrade(c Conn, rb *stream.ReadBuffer) error
	CAcceptTrade(c Conn)
	CRejectTrade(c Conn)
	CUseObject(c Conn, rb *stream.ReadBuffer) error
	CUseTwoObjects(c Conn, rb *stream.ReadBuffer) error
	CUseOnCreature(c Conn, rb *stream.ReadBuffer) error
	CTurnObject(c Conn, rb *stream.ReadBuffer) error
	CCloseContainer(c Conn, rb *stream.ReadBuffer) error
	CUpContainer(c Conn, rb *stream.ReadBuffer) error
	CEditText(c Conn, rb *stream.ReadBuffer) error
	CEditList(c Conn, rb *stream.ReadBuffer) error
	CLookAtPoint(c Conn, rb *stream.ReadBuffer) error
	CTalk(c Conn, rb *stream.ReadBuffer) error
	CGetChannels(c Conn)
	CJoinChannel(c Conn, rb *stream.ReadBuffer) error
	CLeaveChannel(c Conn, rb *stream.ReadBuffer) error
	CPrivateChannel(c Conn, rb *stream.ReadBuffer) error
	CProcessRequest(c Conn, rb *stream.ReadBuffer) error
	CRemoveRequest(c Conn, rb *stream.ReadBuffer) error
	CCancelRequest(c Conn)
	CSetTactics(c Conn, rb *stream.ReadBuffer) error
	CAttack(c Conn, rb *stream.ReadBuffer, follow bool) error
	CInviteToParty(c Conn, rb *stream.ReadBuffer) error
	CJoinParty(c Conn, rb *stream.ReadBuffer) error
	CRevokeInvitation(c Conn, rb *stream.ReadBuffer) error
	CPassLeadership(c Conn, rb *stream.ReadBuffer) error
	CLeaveParty(c Conn)
	COpenChannel(c Conn) error
	CInviteToChannel(c Conn, rb *stream.ReadBuffer) error
	CExcludeFromChannel(c Conn, rb *stream.ReadBuffer) error
	CCancel(c Conn) error
	CRefreshField(c Conn, rb *stream.ReadBuffer) error
	CRefreshContainer(c Conn, rb *stream.ReadBuffer) error
	CGetOutfit(c Conn)
	CSetOutfit(c Conn, rb *stream.ReadBuffer) error
	CAddBuddy(c Conn, rb *stream.ReadBuffer) error
	CRemoveBuddy(c Conn, rb *stream.ReadBuffer) error
	CBugReport(c Conn, rb *stream.ReadBuffer) error
	CRuleViolation(c Conn, rb *stream.ReadBuffer) error
	CErrorFileEntry(c Conn, rb *stream.ReadBuffer) error
}

var _ Handlers = Commands{}

const (
	maxPacket       = 0x7fe
	stateLogin      = 3
	cmdLogin        = 0x0b
	resultLoginFail = 0x2d // An error occured while logging in.
)

// steps são os passos de CGoDirection (101–104: N, L, S, O; 106–109: NE,
// SE, SO, NO).
var steps = map[byte][2]int32{101: {0, -1}, 102: {1, 0}, 103: {0, 1}, 104: {-1, 0},
	106: {1, -1}, 107: {1, 1}, 108: {-1, 1}, 109: {-1, -1}}

// command roda o comando cmd; o erro é o de leitura do pacote; known é
// falso para o comando desconhecido.
func command(h Handlers, c Conn, cmd byte, rb *stream.ReadBuffer) (err error, known bool) {
	if d, ok := steps[cmd]; ok {
		return h.CGoDirection(c, d[0], d[1]), true
	}
	switch cmd {
	case cmdLogout:
		h.CQuitGame(c)
	case cmdPing:
	case 100:
		err = h.CGoPath(c, rb)
	case 105:
		h.CStop(c)
	case 111, 112, 113, 114:
		err = h.CRotate(c, int32(cmd-111))
	case 120:
		err = h.CMoveObject(c, rb)
	case 125:
		err = h.CTradeObject(c, rb)
	case 126:
		err = h.CInspectTrade(c, rb)
	case 127:
		h.CAcceptTrade(c)
	case 128:
		h.CRejectTrade(c)
	case 130:
		err = h.CUseObject(c, rb)
	case 131:
		err = h.CUseTwoObjects(c, rb)
	case 132:
		err = h.CUseOnCreature(c, rb)
	case 133:
		err = h.CTurnObject(c, rb)
	case 135:
		err = h.CCloseContainer(c, rb)
	case 136:
		err = h.CUpContainer(c, rb)
	case 137:
		err = h.CEditText(c, rb)
	case 138:
		err = h.CEditList(c, rb)
	case 140:
		err = h.CLookAtPoint(c, rb)
	case 150:
		err = h.CTalk(c, rb)
	case 151:
		h.CGetChannels(c)
	case 152:
		err = h.CJoinChannel(c, rb)
	case 153:
		err = h.CLeaveChannel(c, rb)
	case 154:
		err = h.CPrivateChannel(c, rb)
	case 155:
		err = h.CProcessRequest(c, rb)
	case 156:
		err = h.CRemoveRequest(c, rb)
	case 157:
		h.CCancelRequest(c)
	case 160:
		err = h.CSetTactics(c, rb)
	case 161, 162:
		err = h.CAttack(c, rb, cmd == 162)
	case 163:
		err = h.CInviteToParty(c, rb)
	case 164:
		err = h.CJoinParty(c, rb)
	case 165:
		err = h.CRevokeInvitation(c, rb)
	case 166:
		err = h.CPassLeadership(c, rb)
	case 167:
		h.CLeaveParty(c)
	case 170:
		err = h.COpenChannel(c)
	case 171:
		err = h.CInviteToChannel(c, rb)
	case 172:
		err = h.CExcludeFromChannel(c, rb)
	case 190:
		err = h.CCancel(c)
	case 201:
		err = h.CRefreshField(c, rb)
	case 202:
		err = h.CRefreshContainer(c, rb)
	case 210:
		h.CGetOutfit(c)
	case 211:
		err = h.CSetOutfit(c, rb)
	case 220:
		err = h.CAddBuddy(c, rb)
	case 221:
		err = h.CRemoveBuddy(c, rb)
	case 230:
		err = h.CBugReport(c, rb)
	case 231:
		err = h.CRuleViolation(c, rb)
	case 232:
		err = h.CErrorFileEntry(c, rb)
	default:
		return nil, false
	}
	return err, true
}

// ReceiveData lê o pacote que chegou na conexão e roda o comando: no
// login, só o 11 (JoinGame; se falha, o aviso, o RESULT 45 e o fim da
// conexão); no jogo, o comando permitido no estado, com o relógio de
// inatividade zerado. O erro de leitura do comando é o print; o do login
// sobe.
//
// origin: ReceiveData @0x080db210 (receiving.c)
func (m Commands) ReceiveData(c Conn, h Handlers) error {
	if c == nil {
		m.errorf("ReceiveData: Connection ist NULL.\n")
		return nil
	}
	size, data := m.Dispatch.InData(c)
	if size <= 0 {
		m.errorf("ReceiveData: Keine Daten vorhanden.\n")
		return nil
	}
	if size > maxPacket {
		m.errorf("ReceiveData: Zu gro\xdfe Paketl\xe4nge %d.\n", size)
		return nil
	}
	rb := stream.NewReadBuffer(data[:size])
	cmd, err := rb.ReadByte()
	if err != nil {
		m.errorf("ReceiveData: Fehler beim Auslesen des Kommandos (%s).\n", err)
		return nil
	}
	if m.Env.State(c) == stateLogin {
		if cmd != cmdLogin {
			m.errorf("ReceiveData: Falsches Login-Kommando %d.\n", cmd)
			return nil
		}
		ok, err := m.Dispatch.JoinGame(c, rb)
		if err != nil || ok {
			return err
		}
		m.Dispatch.Log("game", "Einloggen gescheitert.\n")
		m.Env.SendResult(c, resultLoginFail)
		if p := m.Env.Player(c); p != nil {
			m.Dispatch.DecrementIsOnlineOrder(p.ID)
		} else {
			m.errorf("ReceiveData: Einloggen gescheitert und keine Kreatur bekannt.\n")
		}
		m.Dispatch.Disconnect(c)
		return nil
	}
	if !m.CommandAllowed(c, uint16(cmd)) {
		return nil
	}
	m.Dispatch.ResetTimer(c, int32(cmd))
	err, known := command(h, c, cmd, rb)
	if !known {
		m.printf("Unbekanntes Kommando %d.\n", cmd)
		return nil
	}
	if err != nil {
		if _, ok := caught(err); ok {
			return err // um RESULT que escapou de um comando sobe como no original
		}
		m.printf("Fehler beim Auslesen der Daten f\xfcr Kommando %d (%s).\n", cmd, err)
	}
	return nil
}

const sigUSR1 = 10 // acorda a thread de leitura da conexão

// ReceiveAll roda, em cada conexão no jogo (os estados 3 a 6) com um pacote
// pendente, receive (o ReceiveData dela) e, se ela continua no jogo, acorda
// a thread dela para ler o próximo. O erro de receive sobe.
//
// origin: ReceiveData() @0x080db990 (receiving.c)
func (m Commands) ReceiveAll(receive func(c Conn) error) error {
	inGame := func(c Conn) bool {
		st := m.Env.State(c)
		return st >= stateLoggedIn && st <= stateDead
	}
	for _, c := range m.Dispatch.Connections() {
		if !inGame(c) || !m.Dispatch.DataPending(c) {
			continue
		}
		if err := receive(c); err != nil {
			return err
		}
		m.Dispatch.ClearDataPending(c)
		if inGame(c) {
			m.Dispatch.Kill(m.Dispatch.PID(c), sigUSR1)
		}
	}
	return nil
}
