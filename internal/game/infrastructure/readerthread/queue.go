// Package readerthread é a thread de leitura (reader.c): o jogo pede os
// setores do mapa e os dados dos personagens, a thread os carrega e
// devolve as respostas, que o jogo processa na sua vez.
package readerthread

import "fmt"

// As filas da thread de leitura (reader.c, fatia 1): as ordens que o jogo
// manda (200) e as respostas que ela devolve (200). Os ponteiros são
// inteiros soltos, como no original (a fila das respostas não tem
// semáforo: quem insere espera a vaga).

const (
	queueSize = 200
	// os tipos das ordens
	OrderTerminate     = 0
	OrderLoadSector    = 1
	OrderLoadCharacter = 2
	// os tipos das respostas
	ReplySector    = 0
	ReplyCharacter = 1
	// a espera pela vaga na fila das respostas: DelayThread(5, 0)
	replyDelaySeconds = 5
)

// Semaphore é o semáforo contador (a infraestrutura dá um canal).
type Semaphore interface {
	Down()
	Up()
}

// Order é uma ordem: o tipo, o setor e o personagem.
type Order struct {
	Type        int32
	X, Y, Z     int32
	CharacterID uint32
}

// Reply é uma resposta: o tipo, o setor, os dados e o tamanho (na do
// personagem, o tamanho leva o id).
type Reply struct {
	Type    int32
	X, Y, Z int32
	Data    []byte
	Size    int32
}

// Queues são as filas da thread de leitura.
//
// origin: OrderBuffer[200], OrderPointerWrite, OrderPointerRead,
// OrderBufferEmpty, OrderBufferFull, ReplyBuffer[200], ReplyPointerWrite,
// ReplyPointerRead (reader.c)
// QueueSize é o tamanho das filas (o semáforo das vagas começa nele).
const QueueSize = queueSize

type Queues struct {
	Orders                [queueSize]Order
	OrderWrite, OrderRead int32
	OrderEmpty, OrderFull Semaphore
	Replies               [queueSize]Reply
	ReplyWrite, ReplyRead int32
	Error                 func(text string)
	// Delay é o DelayThread(segundos, microssegundos) da espera pela vaga.
	Delay func(seconds, useconds int32)
}

func (q *Queues) errorf(format string, args ...any) { q.Error(fmt.Sprintf(format, args...)) }

// InitReaderBuffers esvazia as filas.
//
// origin: InitReaderBuffers @0x080df270 (reader.c)
func (q *Queues) InitReaderBuffers() {
	q.OrderWrite, q.OrderRead, q.ReplyWrite, q.ReplyRead = 0, 0, 0, 0
}

// InsertOrder põe a ordem na fila (cheia: o erro, e a ordem espera a
// vaga).
//
// origin: InsertOrder @0x080df2a0 (reader.c)
func (q *Queues) InsertOrder(typ, x, y, z int32, id uint32) {
	if q.OrderWrite-q.OrderRead > queueSize-1 {
		q.errorf("InsertOrder (Reader): Order-Puffer ist voll => Vergr\xf6\xdfern.\n")
	}
	q.OrderEmpty.Down()
	q.Orders[q.OrderWrite%queueSize] = Order{typ, x, y, z, id}
	q.OrderWrite++
	q.OrderFull.Up()
}

// GetOrder tira a próxima ordem (espera uma).
//
// origin: GetOrder @0x080df370 (reader.c)
func (q *Queues) GetOrder() Order {
	q.OrderFull.Down()
	o := q.Orders[q.OrderRead%queueSize]
	q.OrderRead++
	q.OrderEmpty.Up()
	return o
}

// InsertReply põe a resposta na fila; cheia, o erro e a espera, até
// abrir a vaga.
//
// origin: InsertReply @0x080df490 (reader.c)
func (q *Queues) InsertReply(typ, x, y, z int32, data []byte, size int32) {
	for q.ReplyWrite-q.ReplyRead > queueSize-1 {
		q.errorf("InsertReply (Reader): Puffer ist voll; warte...\n")
		q.Delay(replyDelaySeconds, 0)
	}
	q.Replies[q.ReplyWrite%queueSize] = Reply{typ, x, y, z, data, size}
	q.ReplyWrite++
}

// GetReply tira a próxima resposta (falso: nenhuma).
//
// origin: GetReply @0x080df560 (reader.c)
func (q *Queues) GetReply() (Reply, bool) {
	if q.ReplyRead == q.ReplyWrite {
		return Reply{}, false
	}
	r := q.Replies[q.ReplyRead%queueSize]
	q.ReplyRead++
	return r, true
}

// TerminateReaderOrder pede o fim da thread de leitura.
//
// origin: TerminateReaderOrder @0x080df670 (reader.c)
func (q *Queues) TerminateReaderOrder() { q.InsertOrder(OrderTerminate, 0, 0, 0, 0) }

// LoadSectorOrder pede o setor.
//
// origin: LoadSectorOrder @0x080df720 (reader.c)
func (q *Queues) LoadSectorOrder(x, y, z int32) { q.InsertOrder(OrderLoadSector, x, y, z, 0) }

// LoadCharacterOrder pede os dados do personagem.
//
// origin: LoadCharacterOrder @0x080df7f0 (reader.c)
func (q *Queues) LoadCharacterOrder(id uint32) { q.InsertOrder(OrderLoadCharacter, 0, 0, 0, id) }
