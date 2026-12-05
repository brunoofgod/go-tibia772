package querymanager

import "fmt"

// O pool das conexões com o QueryManager (query.c, fatia 1).

// Semaphore é o semáforo contador do original (a infraestrutura dá um
// canal ou um sync.Cond).
type Semaphore interface {
	Down()
	Up()
}

// Pool é o pool das conexões.
//
// origin: TQueryManagerConnectionPool (0xa4 bytes): +0x0 a quantidade, +0x4
// as conexões, +0x8 as livres, +0xc o semáforo das livres, +0x58 o
// semáforo da lista
type Pool struct {
	Count       int32
	Connections []*Connection
	Free        []bool
	FreeSem     Semaphore // começa em Count
	Mutex       Semaphore // começa em 1
}

// NewPool cria o pool (a quantidade inválida é o erro e 1).
//
// origin: TQueryManagerConnectionPool::TQueryManagerConnectionPool @0x080e8c80 (query.c)
func NewPool(count int32, env Env, free, mutex func(n int32) Semaphore) *Pool {
	p := &Pool{Mutex: mutex(1)}
	p.FreeSem = free(count)
	if count <= 0 {
		env.Error(fmt.Sprintf("TQueryManagerConnectionPool::TQueryManagerConnectionPool: Ung\xfcltige Verbindungsanzahl %d.\n", count))
		count = 1
	}
	p.Count = count
	return p
}

// Init abre as conexões (cada uma com 16 KiB); a que não conectou é o erro.
//
// origin: TQueryManagerConnectionPool::init @0x080e8dc0 (query.c)
func (p *Pool) Init(cfg *Config, env Env, osys OS) error {
	p.Connections = make([]*Connection, p.Count)
	for i := range p.Connections {
		p.Connections[i] = NewConnection(minBuffer, cfg, env, osys)
	}
	p.Free = make([]bool, p.Count)
	for i, c := range p.Connections {
		if c.Socket < 0 {
			env.Error("TQueryManagerConnectionPool::init: Kann nicht zum Query-Manager verbinden.\n")
			return fmt.Errorf("cannot connect to query manager")
		}
		p.Free[i] = true
	}
	return nil
}

// Exit espera todas as conexões voltarem e as fecha (da última para a
// primeira).
//
// origin: TQueryManagerConnectionPool::exit @0x080e8f10 (query.c)
func (p *Pool) Exit() {
	for i := int32(0); i < p.Count; i++ {
		p.FreeSem.Down()
	}
	for i := len(p.Connections) - 1; i >= 0; i-- {
		p.Connections[i].Close()
	}
	p.Connections, p.Free = nil, nil
}

// GetConnection dá a primeira conexão livre (nil: nenhuma, com o erro).
// QUIRK: sem conexão livre o semáforo das livres continua baixado.
//
// origin: TQueryManagerConnectionPool::getConnection @0x080e8f90 (query.c)
func (p *Pool) GetConnection(env Env) *Connection {
	p.FreeSem.Down()
	p.Mutex.Down()
	defer p.Mutex.Up()
	for i := int32(0); i < p.Count; i++ {
		if p.Free[i] {
			p.Free[i] = false
			return p.Connections[i]
		}
	}
	env.Error("TQueryManagerConnectionPool::getConnection: Keine freie Verbindung gefunden.\n")
	return nil
}

// ReleaseConnection devolve a conexão (sem o semáforo da lista).
//
// origin: TQueryManagerConnectionPool::releaseConnection @0x080e9000 (query.c)
func (p *Pool) ReleaseConnection(c *Connection, env Env) {
	for i := int32(0); i < p.Count; i++ {
		if p.Connections[i] == c {
			p.Free[i] = true
			p.FreeSem.Up()
			return
		}
	}
	env.Error("TQueryManagerConnectionPool::releaseConnection: Verbindung nicht gefunden.\n")
}

// PoolConnection é a conexão emprestada do pool pelo tempo de uma
// operação.
//
// origin: TQueryManagerPoolConnection {pool, conexão}
type PoolConnection struct {
	pool *Pool
	Conn *Connection // nil: nenhuma
}

// Borrow pega uma conexão do pool (o pool nil é o erro).
//
// origin: TQueryManagerPoolConnection::TQueryManagerPoolConnection @0x080e9050 (query.c)
func Borrow(p *Pool, env Env) *PoolConnection {
	if p == nil {
		env.Error("TQueryManagerPoolConnection::TQueryManagerPoolConnection: Pool ist NULL.\n")
		return &PoolConnection{}
	}
	return &PoolConnection{pool: p, Conn: p.GetConnection(env)}
}

// Release devolve a conexão ao pool.
//
// origin: TQueryManagerPoolConnection::~TQueryManagerPoolConnection @0x080e9190 (query.c)
func (pc *PoolConnection) Release(env Env) {
	if pc.Conn != nil {
		pc.pool.ReleaseConnection(pc.Conn, env)
	}
}
