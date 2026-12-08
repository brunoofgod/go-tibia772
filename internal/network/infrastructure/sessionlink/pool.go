// Package sessionlink: a ponte do login do jogo para o QueryManager: o pool
// de conexões (TQueryManagerConnectionPool) e a conexão emprestada que o
// communication.c usa (TQueryManagerPoolConnection).
//
// Módulo network, camada infrastructure (4: drivers e pontes entre módulos).
//
// Origem no binário original: query.c, communication.c.
package sessionlink

import (
	"github.com/brunoofgod/go-tibia772/internal/network/domain/communication"
	"github.com/brunoofgod/go-tibia772/internal/platform/threads"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
)

// PoolSize é o tamanho do pool do jogo: o construtor estático com 10
// (0x080dbac5).
const PoolSize = 10

// Link é o pool de conexões do jogo ao QueryManager.
type Link struct {
	Config *querymanager.Config
	Env    querymanager.Env
	OS     querymanager.OS
	pool   *querymanager.Pool
}

func semaphore(n int32) querymanager.Semaphore { return threads.NewSemaphore(n) }

// Init é o InitQueryManagerPool: o pool e as conexões (a que não conecta é o
// erro no log, como no original).
//
// origin: TQueryManagerConnectionPool::init (query.c)
func (l *Link) Init() {
	l.pool = querymanager.NewPool(PoolSize, l.Env, semaphore, semaphore)
	_ = l.pool.Init(l.Config, l.Env, l.OS)
}

// Exit é o ExitQueryManagerPool.
//
// origin: TQueryManagerConnectionPool::exit (query.c)
func (l *Link) Exit() {
	if l.pool != nil {
		l.pool.Exit()
	}
}

// Borrow é o TQueryManagerPoolConnection(&pool): a conexão emprestada até o
// Close.
func (l *Link) Borrow() communication.QueryManager {
	return &poolConn{pc: querymanager.Borrow(l.pool, l.Env), env: l.Env}
}

// poolConn é a conexão emprestada vista pelo login (communication.QueryManager).
type poolConn struct {
	pc  *querymanager.PoolConnection
	env querymanager.Env
}

func (p *poolConn) Connected() bool { return p.pc.Conn != nil && p.pc.Conn.Socket >= 0 }
func (p *poolConn) Close()          { p.pc.Release(p.env) } // origin: TQueryManagerPoolConnection::~TQueryManagerPoolConnection (query.c)

// LoginGame é o loginGame com o zero do original em falso.
func (p *poolConn) LoginGame(account uint32, name *string, password, ip string, private, gm bool) (int32, communication.LoginData) {
	var out querymanager.GameLogin
	code := p.pc.Conn.LoginGame(account, name, password, ip, private, false, gm, &out) // origin: TQueryManagerConnection::loginGame (query.c)
	d := communication.LoginData{CharacterID: out.CharacterID, Sex: out.Sex, Guild: out.Guild, Rank: out.Rank,
		Title: out.Title, Rights: out.Rights, PremiumActivated: out.PremiumActivated}
	for i := int32(0); i < min(out.NumBuddies, int32(len(out.BuddyIDs))); i++ {
		d.BuddyIDs = append(d.BuddyIDs, out.BuddyIDs[i])
		d.BuddyNames = append(d.BuddyNames, out.BuddyNames[i])
	}
	return code, d
}
func (p *poolConn) DecrementIsOnline(id uint32) { p.pc.Conn.DecrementIsOnline(id) } // origin: TQueryManagerConnection::decrementIsOnline (query.c)
