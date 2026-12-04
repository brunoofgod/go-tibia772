package connection

// O vetor das conexões (connections.c): as 1.100 conexões, o iterador de
// GetFirstConnection/GetNextConnection e o semáforo de AssignFreeConnection.

// Table é o vetor global das conexões.
//
// origin: Connections[1100], ConnectionIterator, ConnectionMutex
// (connections.c)
type Table struct {
	Conns    [MaxConnections]Conn
	iterator int32
	Mutex    Locker     // ConnectionMutex (nil: sem trava)
	Queue    *SendQueue // FirstSendingConnection
}

// Locker é o semáforo (a infraestrutura dá um sync.Mutex).
type Locker interface {
	Lock()
	Unlock()
}

// InitConnections deixa todas as conexões livres e a fila de envio vazia.
//
// origin: InitConnections @0x080cbfd0 (connections.c)
func (t *Table) InitConnections() {
	for i := range t.Conns {
		t.Conns[i].State = StateFree
	}
	if t.Queue != nil {
		t.Queue.Head = nil
	}
}

// ExitConnections não faz nada.
//
// origin: ExitConnections @0x080cc000 (connections.c)
func (t *Table) ExitConnections() {}

// AssignFreeConnection dá a primeira conexão livre à thread que chama (nil:
// nenhuma livre).
//
// origin: AssignFreeConnection @0x080cbe50 (connections.c)
func (t *Table) AssignFreeConnection(env Env) *Conn {
	if t.Mutex != nil {
		t.Mutex.Lock()
		defer t.Mutex.Unlock()
	}
	for i := range t.Conns {
		if c := &t.Conns[i]; c.State == StateFree {
			c.State, c.PID = StateAssigned, env.GetPID()
			return c
		}
	}
	return nil
}

// next procura, a partir do iterador, a próxima conexão que não está livre.
func (t *Table) next() *Conn {
	for t.iterator < MaxConnections-1 {
		t.iterator++
		if c := &t.Conns[t.iterator]; c.State != StateFree {
			return c
		}
	}
	return nil
}

// GetFirstConnection é a primeira conexão que não está livre.
//
// origin: GetFirstConnection @0x080cbec0 (connections.c)
func (t *Table) GetFirstConnection() *Conn {
	t.iterator = -1
	return t.next()
}

// GetNextConnection é a próxima conexão que não está livre.
//
// origin: GetNextConnection @0x080cbf10 (connections.c)
func (t *Table) GetNextConnection() *Conn { return t.next() }
