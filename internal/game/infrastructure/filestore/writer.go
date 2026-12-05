package filestore

import (
	"errors"

	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
)

// As respostas, o início e o fim da thread de escrita (writer.c, fatia 4):
// o jogo processa o que a thread devolveu (as mensagens a todos, as
// mensagens diretas e as saídas forçadas) e liga e desliga as threads do
// protocolo e de escrita.

const (
	talkBroadcast   = 0x15 // a mensagem a todos
	talkDirect      = 0x16 // a mensagem do status ao jogador
	effectLogout    = 15   // o efeito da saída forçada
	qmMinBufferSize = 0x4000
	qmBytesPerSlot  = 66 // o buffer do QueryManager: 66 bytes por jogador + 2
)

// ReplyEnv é o lado do jogo das respostas. Os jogadores e as criaturas são
// opacos (o TPlayer e a conexão dele).
type ReplyEnv interface {
	// BroadcastMessage manda a todos; o texto é o formato (sem argumentos).
	BroadcastMessage(mode int32, format string)
	// PlayerConnection é a conexão do jogador online (GetPlayer(id)).
	PlayerConnection(id uint32) (conn any, ok bool)
	SendMessage(conn any, mode int32, text string)
	// PlayerByName é o jogador online pelo nome (GetPlayer(nome)).
	PlayerByName(name string) (cr any, ok bool)
	// GraphicalEffect mostra o efeito no objeto da criatura.
	GraphicalEffect(cr any, effect int32)
	StartLogout(cr any, force, stopFight bool)
}

// ProcessBroadcastReply manda a mensagem a todos (o texto vai como o
// formato).
//
// origin: ProcessBroadcastReply @0x0806b570 (writer.c)
func (q *Queues) ProcessBroadcastReply(data any, env ReplyEnv) {
	text, ok := data.(string)
	if !ok {
		q.errorf("ProcessBroadcastReply: Keine Daten \xfcbergeben.\n")
		return
	}
	env.BroadcastMessage(talkBroadcast, text)
}

// ProcessDirectReply manda o texto ao jogador, se ele está online.
//
// origin: ProcessDirectReply @0x0806b5c0 (writer.c)
func (q *Queues) ProcessDirectReply(data any, env ReplyEnv) {
	d, _ := data.(*DirectReplyData)
	if d == nil {
		q.errorf("ProcessDirectReply: Keine Daten \xfcbergeben.\n")
		return
	}
	if conn, ok := env.PlayerConnection(d.CharacterID); ok {
		env.SendMessage(conn, talkDirect, d.Text)
	}
}

// ProcessLogoutReply tira o jogador do jogo, se ele está online: o efeito
// e a saída forçada.
//
// origin: ProcessLogoutReply @0x0806b630 (writer.c)
func (q *Queues) ProcessLogoutReply(data any, env ReplyEnv) {
	name, ok := data.(string)
	if !ok {
		q.errorf("ProcessLogoutReply: Keine Daten \xfcbergeben.\n")
		return
	}
	if cr, ok := env.PlayerByName(name); ok {
		env.GraphicalEffect(cr, effectLogout)
		env.StartLogout(cr, true, true)
	}
}

// ProcessWriterThreadReplies processa todas as respostas na fila.
//
// origin: ProcessWriterThreadReplies @0x0806b6b0 (writer.c)
func (q *Queues) ProcessWriterThreadReplies(env ReplyEnv) {
	for {
		typ, data, ok := q.GetReply()
		if !ok {
			return
		}
		switch typ {
		case ReplyBroadcast:
			q.ProcessBroadcastReply(data, env)
		case ReplyDirect:
			q.ProcessDirectReply(data, env)
		case ReplyLogout:
			q.ProcessLogoutReply(data, env)
		default:
			q.errorf("ProcessWriterThreadReplies: Unbekannte R\xfcckmeldung %d.\n", typ)
		}
	}
}

// WriterConnection é a conexão da thread de escrita ao QueryManager.
type WriterConnection interface {
	QueryManager
	Connected() bool
	ClearIsOnline(n *int32) int32
	Close()
}

// As threads da escrita.
const (
	ThreadProtocol = iota // ProtocolThreadLoop
	ThreadWriter          // WriterThreadLoop
)

// WriterSystem é o que o início e o fim da escrita pedem ao sistema: a
// conexão ao QueryManager e as threads (o id 0 é a falha).
type WriterSystem interface {
	NewConnection(bufferSize int32) WriterConnection
	StartThread(which int) uint32
	JoinThread(id uint32)
	CancelThread(id uint32)
}

// Writer são as threads do protocolo e de escrita.
//
// origin: ProtocolThread, WriterThread, QueryManagerConnection (writer.c)
type Writer struct {
	Queues         *Queues
	Protocol       *logging.Protocol
	System         WriterSystem
	QM             WriterConnection
	ProtocolThread uint32
	WriterThread   uint32
}

func (w *Writer) setThreads(protocol, writer uint32) {
	w.ProtocolThread, w.WriterThread = protocol, writer
	w.Protocol.Thread, w.Queues.Running = protocol != 0, writer != 0
}

// ClearPlayers tira a marca de online de todos os personagens (os que
// estavam marcados são o erro).
//
// origin: ClearPlayers @0x0806b7e0 (writer.c)
func (w *Writer) ClearPlayers() {
	var n int32
	if w.QM.ClearIsOnline(&n) != 0 {
		w.Queues.errorf("ClearPlayers: Kann IsOnline-Flags nicht l\xf6schen.\n")
	} else if n != 0 {
		w.Queues.errorf("ClearPlayers: %d Spieler waren als eingeloggt markiert.\n", n)
	}
}

// InitWriter conecta ao QueryManager (o buffer pelo número de jogadores),
// limpa as marcas de online e liga as threads do protocolo e de escrita;
// as falhas são o erro (a exceção do original).
//
// origin: InitWriter @0x0806b830 (writer.c)
func (w *Writer) InitWriter(maxPlayers int32) error {
	w.QM = w.System.NewConnection(max(qmBytesPerSlot*maxPlayers+2, qmMinBufferSize))
	if !w.QM.Connected() {
		return errors.New("cannot connect to query manager")
	}
	w.ClearPlayers()
	w.Protocol.InitProtocol()
	w.setThreads(w.System.StartThread(ThreadProtocol), w.WriterThread)
	if w.ProtocolThread == 0 {
		return errors.New("cannot start protocol thread")
	}
	w.Queues.InitWriterBuffers()
	w.setThreads(w.ProtocolThread, w.System.StartThread(ThreadWriter))
	if w.WriterThread == 0 {
		return errors.New("cannot start writer thread")
	}
	return nil
}

// AbortWriter derruba a thread de escrita (o cancelamento vai ao id já
// zerado) e libera uma vaga na fila das ordens.
//
// origin: AbortWriter @0x0806ba00 (writer.c)
func (w *Writer) AbortWriter() {
	if w.WriterThread == 0 {
		return
	}
	w.setThreads(w.ProtocolThread, 0)
	w.System.CancelThread(0) // QUIRK: o id já foi zerado
	w.Queues.OrderEmpty.Up()
}

// ExitWriter termina a thread do protocolo (a linha vazia) e a de escrita
// (a ordem do fim), espera as duas e fecha a conexão.
//
// origin: ExitWriter @0x0806ba40 (writer.c)
func (w *Writer) ExitWriter() {
	if w.ProtocolThread != 0 {
		empty := ""
		w.Protocol.InsertProtocolOrder(&empty, &empty)
		w.System.JoinThread(w.ProtocolThread)
		w.setThreads(0, w.WriterThread)
	}
	if w.WriterThread != 0 {
		w.Queues.TerminateWriterOrder()
		w.System.JoinThread(w.WriterThread)
		w.setThreads(w.ProtocolThread, 0)
	}
	if w.QM != nil {
		w.QM.Close()
		w.QM = nil
	}
}
