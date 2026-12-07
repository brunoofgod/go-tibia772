package filestore

import "fmt"

// As filas da thread de escrita (writer.c, fatia 1): as ordens que o jogo
// manda à thread (2.000) e as respostas que ela devolve ao jogo (100).

const (
	orderSize       = 2000
	replySize       = 100
	directReplyLen  = 100 // o texto da resposta direta (char[100])
	unlimitedOrders = 0x7fffffff
	// os tipos das respostas
	ReplyBroadcast = 0
	ReplyDirect    = 1
	ReplyLogout    = 2
)

// Semaphore é o semáforo contador (a infraestrutura dá um canal).
type Semaphore interface {
	Down()
	Up()
}

// Order é uma ordem para a thread de escrita: o tipo e os dados.
type Order struct {
	Type int32
	Data any
}

// Reply é uma resposta da thread de escrita: o tipo e os dados.
type Reply struct {
	Type int32
	Data any
}

// DirectReplyData é a resposta direta: o personagem e o texto.
type DirectReplyData struct {
	CharacterID uint32
	Text        string
}

// Queues são as filas da thread de escrita.
//
// origin: OrderBuffer[2000], OrderPointerWrite, OrderPointerRead,
// OrderBufferEmpty, OrderBufferFull, ReplyBuffer[100], ReplyPointerWrite,
// ReplyPointerRead, WriterThread (writer.c)
type Queues struct {
	Orders                [orderSize]Order
	OrderWrite, OrderRead int32
	OrderEmpty, OrderFull Semaphore
	Replies               [replySize]Reply
	ReplyWrite, ReplyRead int32
	Running               bool // a thread de escrita existe
	Error                 func(text string)
}

// OrderSize é o tamanho da fila das ordens (o semáforo das vagas começa
// nele).
const OrderSize = orderSize

func (q *Queues) errorf(format string, args ...any) { q.Error(fmt.Sprintf(format, args...)) }

// InitWriterBuffers esvazia as filas.
//
// origin: InitWriterBuffers @0x080692b0 (writer.c)
func (q *Queues) InitWriterBuffers() {
	q.OrderWrite, q.OrderRead, q.ReplyWrite, q.ReplyRead = 0, 0, 0, 0
}

// GetOrderBufferSpace é quanto cabe ainda na fila das ordens (sem a
// thread, sem limite).
//
// origin: GetOrderBufferSpace @0x080692e0 (writer.c)
func (q *Queues) GetOrderBufferSpace() int32 {
	if !q.Running {
		return unlimitedOrders
	}
	return orderSize - (q.OrderWrite - q.OrderRead)
}

// InsertOrder põe a ordem na fila (sem a thread, nada; a fila cheia é o
// erro e a ordem espera a vaga).
//
// origin: InsertOrder @0x08069310 (writer.c)
func (q *Queues) InsertOrder(typ int32, data any) {
	if !q.Running {
		return
	}
	if q.OrderWrite-q.OrderRead > orderSize-1 {
		q.errorf("InsertOrder (Writer): Order-Puffer ist voll => Vergr\xf6\xdfern.\n")
	}
	q.OrderEmpty.Down()
	q.Orders[q.OrderWrite%orderSize] = Order{typ, data}
	q.OrderWrite++
	q.OrderFull.Up()
}

// GetOrder tira a próxima ordem (espera uma).
//
// origin: GetOrder @0x080693c0 (writer.c)
func (q *Queues) GetOrder() (int32, any) {
	q.OrderFull.Down()
	o := q.Orders[q.OrderRead%orderSize]
	q.OrderRead++
	q.OrderEmpty.Up()
	return o.Type, o.Data
}

// insertReply põe a resposta na fila (cheia: o erro e ela se perde).
func (q *Queues) insertReply(typ int32, data any) {
	if q.ReplyWrite-q.ReplyRead > replySize-1 {
		q.errorf("InsertReply (Writer): Puffer ist voll; R\xfcckmeldung wird verworfen.\n")
		return
	}
	q.Replies[q.ReplyWrite%replySize] = Reply{typ, data}
	q.ReplyWrite++
}

// InsertReply põe a resposta na fila.
//
// origin: InsertReply @0x08069440 (writer.c)
func (q *Queues) InsertReply(typ int32, data any) { q.insertReply(typ, data) }

// DirectReply manda o texto (até 99 bytes) ao personagem pela fila (o
// personagem 0, nada; o texto nil, o erro).
//
// origin: DirectReply @0x080694d0 (writer.c)
func (q *Queues) DirectReply(id uint32, text *string) {
	if id == 0 {
		return
	}
	if text == nil {
		q.errorf("SendDirectReply: Kein Text angegeben.\n")
		return
	}
	q.insertReply(ReplyDirect, &DirectReplyData{id, (*text)[:min(len(*text), directReplyLen-1)]})
}

// LogoutReply manda o nome do personagem que deve sair pela fila.
//
// origin: LogoutReply @0x080695a0 (writer.c)
func (q *Queues) LogoutReply(name string) { q.insertReply(ReplyLogout, name) }

// GetReply tira a próxima resposta (falso: nenhuma).
//
// origin: GetReply @0x08069640 (writer.c)
func (q *Queues) GetReply() (int32, any, bool) {
	if q.ReplyRead == q.ReplyWrite {
		return 0, nil, false
	}
	r := q.Replies[q.ReplyRead%replySize]
	q.ReplyRead++
	return r.Type, r.Data, true
}
