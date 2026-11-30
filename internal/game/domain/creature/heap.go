package creature

// HeapEntry é uma entrada de um Heap: a chave e o dado.
type HeapEntry[T any] struct {
	Key  uint32
	Data T
}

// Heap é o priority_queue do original: um heap binário de mínimo, de 1 a
// N.
//
// origin: priority_queue (crmain.c)
type Heap[T any] struct {
	Entries []HeapEntry[T] // Entries[0] não é usada
	N       int
}

// QueueEntry é uma entrada da fila de tarefas: a hora (ms) e o ID.
type QueueEntry = HeapEntry[uint32]

// Queue é ToDoQueue, a fila das tarefas das criaturas.
//
// origin: priority_queue<unsigned long, unsigned long> (crmain.c)
type Queue = Heap[uint32]

func (q *Heap[T]) at(i int) *HeapEntry[T] {
	for len(q.Entries) <= i {
		q.Entries = append(q.Entries, HeapEntry[T]{})
	}
	return &q.Entries[i]
}

// Min é a primeira entrada (com N > 0).
func (q *Heap[T]) Min() HeapEntry[T] { return *q.at(1) }

// Insert põe a entrada e a sobe até o lugar.
//
// origin: priority_queue<unsigned long, TAttackWave*>::insert @0x080a67d0 (crmain.c),
// priority_queue<unsigned long, unsigned long>::insert @0x080c3df0 (cract.c)
func (q *Heap[T]) Insert(key uint32, data T) {
	q.N++
	*q.at(q.N) = HeapEntry[T]{Key: key, Data: data}
	for i := q.N; i != 1; {
		p := i / 2
		if q.at(i).Key >= q.at(p).Key {
			break
		}
		*q.at(i), *q.at(p) = *q.at(p), *q.at(i)
		i = p
	}
}

// DeleteMin tira a primeira entrada.
//
// QUIRK: a descida usa a contagem de antes, que ainda inclui a última
// entrada (já copiada para o topo).
//
// origin: priority_queue<unsigned long, unsigned long>::deleteMin @0x080a55e0 (crmain.c),
// priority_queue<unsigned long, TAttackWave*>::deleteMin @0x080a68e0 (crmain.c)
func (q *Heap[T]) DeleteMin(log Log) {
	if q.N == 0 {
		log.Error("priority_queue::deleteMin: Warteschlange ist leer.\n")
		return
	}
	if q.N > 1 {
		*q.at(1) = *q.at(q.N)
		for i := 1; ; {
			c := 2 * i
			if c > q.N {
				break
			}
			if c < q.N && q.at(c+1).Key < q.at(c).Key {
				c++
			}
			if q.at(i).Key <= q.at(c).Key {
				break
			}
			*q.at(i), *q.at(c) = *q.at(c), *q.at(i)
			i = c
		}
	}
	q.N--
}
