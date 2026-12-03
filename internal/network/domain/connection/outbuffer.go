package connection

import "fmt"

// O buffer de saída de uma conexão (sending.c): um anel de 16 KB em que
// cada pacote é escrito depois do último confirmado e só fica valendo
// (Commit) quando termina sem estourar; a fila das conexões com algo a
// mandar acorda a thread de envio de cada uma.

// OutBufferSize é o tamanho do anel.
const OutBufferSize = 0x4000

// Os estados em que a conexão manda pacotes (TConnection::State de 3 a 6;
// no 3 ainda não se começa um pacote).
const (
	firstOnlineState = 3
	lastOnlineState  = 6
	sigUSR2          = 12
)

// Log é o error e o print do original.
type Log interface {
	Error(text string)
	Print(level int32, text string)
}

// OutBuffer é a parte de saída do TConnection.
//
// origin: TConnection (communication.c) +0x806 (o anel), +0x4808 (Read, o
// que a thread de envio já mandou), +0x480c (Commit), +0x4810 (Write),
// +0x4814 (Overflow), +0x4815 (Queued), +0x4818 (Next), +0x4820 (State),
// +0x4824 (PID), +0x4828 (Socket)
type OutBuffer struct {
	Data                [OutBufferSize]byte
	Read, Commit, Write int32
	Overflow            bool // o pacote atual não coube
	Queued              bool // está na fila de SendAll
	Next                *OutBuffer
	State               int32
	PID                 int32 // a thread de envio
	Socket              int32
	Log                 Log
}

func (b *OutBuffer) online() bool { return b.State >= firstOnlineState && b.State <= lastOnlineState }

// at é a posição pos no anel.
func at(pos int32) int32 { return pos % OutBufferSize }

// Begin começa um pacote: falso se a conexão não manda pacotes ou se o anel
// está cheio.
//
// origin: BeginSendData @0x080cc0b0 (sending.c)
func (b *OutBuffer) Begin() bool {
	if b == nil || !b.online() || b.State == firstOnlineState {
		return false
	}
	if b.Commit == b.Read+OutBufferSize {
		b.Log.Print(2, fmt.Sprintf("BeginSendData: Puffer von Verbindung %d ist voll.\n", b.Socket))
		return false
	}
	b.Write = b.Commit
	b.Overflow = false
	return true
}

// Finish confirma o pacote (se coube) e põe a conexão na fila.
//
// origin: FinishSendData @0x080cc130 (sending.c)
func (b *OutBuffer) Finish(q *SendQueue) {
	switch {
	case b == nil:
		q.Log.Error("FinishSendData: Verbindung ist NULL.\n")
		return
	case !b.online():
		b.Log.Error("FinishSendData: Verbindung ist nicht online.\n")
		return
	case b.Overflow:
		b.Log.Print(2, "FinishSendData: Puffer ist voll. Paket wird nicht versandt.\n")
		return
	}
	b.Commit = b.Write
	if !b.Queued {
		b.Next, q.Head = q.Head, b
		b.Queued = true
	}
}

// Byte escreve um byte (ou marca o estouro).
func (b *OutBuffer) Byte(v byte) {
	if b.Write >= b.Read+OutBufferSize {
		b.Overflow = true
		return
	}
	b.Data[at(b.Write)] = v
	b.Write++
}

// Word escreve 2 bytes little-endian, só se os dois cabem.
func (b *OutBuffer) Word(v uint16) {
	if b.Write >= b.Read+OutBufferSize-1 {
		b.Overflow = true
		return
	}
	b.Data[at(b.Write)] = byte(v)
	b.Data[at(b.Write+1)] = byte(v >> 8)
	b.Write += 2
}

// Quad escreve 4 bytes little-endian, só se os quatro cabem.
func (b *OutBuffer) Quad(v uint32) {
	if b.Write >= b.Read+OutBufferSize-3 {
		b.Overflow = true
		return
	}
	for i := int32(0); i < 4; i++ {
		b.Data[at(b.Write+i)] = byte(v >> (8 * i))
	}
	b.Write += 4
}

// Text escreve os bytes de s, só se todos cabem.
//
// origin: SendText @0x080d6630 (sending.c)
func (b *OutBuffer) Text(s string) {
	n := int32(len(s))
	if n <= 0 {
		b.Log.Error(fmt.Sprintf("SendText: ung\xfcltige Textl\xe4nge %d.\n", n))
		return
	}
	if b.Write > b.Read+OutBufferSize-n {
		b.Overflow = true
		return
	}
	i := at(b.Write)
	k := copy(b.Data[i:], s)
	copy(b.Data[:], s[k:])
	b.Write += n
}

// SendQueue é a fila das conexões com pacotes confirmados.
//
// origin: FirstSendingConnection (sending.c)
type SendQueue struct {
	Head *OutBuffer
	Log  Log
}

// SendAll acorda (kill com SIGUSR2) a thread de envio de cada conexão da
// fila que ainda tem o que mandar e esvazia a fila.
//
// origin: SendAll @0x080cc1c0 (sending.c)
func (q *SendQueue) SendAll(kill func(pid, sig int32)) {
	for b := q.Head; b != nil; b = b.Next {
		if !b.Queued {
			q.Log.Error("SendAll: Verbindung ist nicht sendewillig.\n")
			continue
		}
		b.Queued = false
		if b.online() && b.Commit != b.Read {
			kill(b.PID, sigUSR2)
		}
	}
	q.Head = nil
}

// Sender é o buffer de uma conexão com a fila onde ela entra ao terminar
// um pacote: o encode.Sink do jogo.
type Sender struct {
	*OutBuffer
	Queue *SendQueue
}

// Finish confirma o pacote na fila do Sender.
func (s Sender) Finish() { s.OutBuffer.Finish(s.Queue) }
