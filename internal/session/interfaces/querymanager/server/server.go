// Package server: o lado servidor do protocolo do QueryManager, o inverso
// do cliente verificado (session/interfaces/querymanager): lê cada consulta,
// chama o caso de uso e escreve a resposta no formato que o cliente lê
// (specs/modules/queryserver.md).
//
// Módulo session, camada interfaces (3: tradução de formatos).
//
// Origem no binário original: (novo; o lado servidor do query.c, ADR-009).
package server

import (
	"errors"
	"sync"

	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/session/application/accounts"
	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
)

// Os comandos (os do cliente, query.c).
const (
	cmdLogin                = 0
	cmdCheckPassword        = 10
	cmdLoginAdmin           = 12
	cmdLoginGame            = 20
	cmdLogoutGame           = 21
	cmdSetNamelock          = 23
	cmdBanishAccount        = 25
	cmdSetNotation          = 26
	cmdReportStatement      = 27
	cmdBanishIPAddress      = 28
	cmdLogCharacterDeath    = 29
	cmdAddBuddy             = 30
	cmdRemoveBuddy          = 31
	cmdDecrementIsOnline    = 32
	cmdFinishAuctions       = 33
	cmdTransferHouses       = 35
	cmdEvictFreeAccounts    = 36
	cmdEvictDeleted         = 37
	cmdEvictExGuildleaders  = 38
	cmdInsertHouseOwner     = 39
	cmdUpdateHouseOwner     = 40
	cmdDeleteHouseOwner     = 41
	cmdGetHouseOwners       = 42
	cmdGetAuctions          = 43
	cmdStartAuction         = 44
	cmdInsertHouses         = 45
	cmdClearIsOnline        = 46
	cmdCreatePlayerlist     = 47
	cmdLogKilled            = 48
	cmdLoadPlayers          = 50
	cmdExcludeFromAuctions  = 51
	cmdCancelHouseTransfer  = 52
	cmdWorldConfig          = 53
	cmdGetKeptCharacters    = 200
	cmdGetDeleted           = 201
	cmdDeleteOldCharacter   = 202
	cmdGetHidden            = 203
	cmdCreateHighscores     = 204
	cmdCreateCensus         = 205
	cmdCreateKillStatistics = 206
	cmdGetPlayersOnline     = 207
	cmdGetWorlds            = 208
	cmdGetServerLoad        = 209
	cmdInsertPaymentOld     = 210
	cmdAddPaymentOld        = 211
	cmdCancelPaymentOld     = 212
	cmdInsertPaymentNew     = 213
	cmdAddPaymentNew        = 214
	cmdCancelPaymentNew     = 215

	maxText          = 0x10000 // o maior texto aceito num pedido
	noList           = 0xffff  // CreatePlayerlist sem lista
	serverLoadPoints = 600
	maxListBuddies   = 0xff
)

// errBadRequest é o pedido que não se lê (vira o resultado 3).
var errBadRequest = errors.New("pedido malformado")

// Session é uma conexão com o QueryManager: começa sem autenticação; o
// primeiro pacote tem de ser o 0.
type Session struct {
	svc           *accounts.Service
	mu            *sync.Mutex
	authenticated bool
}

// Server são as sessões sobre um serviço; o mutex serializa os comandos
// (o banco é um só).
type Server struct {
	Service *accounts.Service
	mu      sync.Mutex
}

// NewSession abre uma conexão.
func (s *Server) NewSession() *Session { return &Session{svc: s.Service, mu: &s.mu} }

// request lê os campos do pedido; o primeiro erro fica guardado.
type request struct {
	r   *stream.ReadBuffer
	err error
}

func (q *request) byte() byte {
	if q.err != nil {
		return 0
	}
	v, err := q.r.ReadByte()
	q.err = err
	return v
}

func (q *request) flag() bool { return q.byte() != 0 }

func (q *request) word() uint16 {
	if q.err != nil {
		return 0
	}
	v, err := q.r.ReadWord()
	q.err = err
	return v
}

func (q *request) quad() uint32 {
	if q.err != nil {
		return 0
	}
	v, err := q.r.ReadQuad()
	q.err = err
	return v
}

func (q *request) string() string {
	if q.err != nil {
		return ""
	}
	v, err := stream.ReadString(q.r, maxText)
	q.err = err
	return v
}

// penalty lê a punição: o gamemaster e o nome, o IP, o motivo e o
// comentário (setNotation(ulong, char*, char*, char*, char*, …) no query.c).
func (q *request) penalty() accounts.Penalty {
	return accounts.Penalty{Gamemaster: q.quad(), Name: q.string(), IP: q.string(), Reason: q.string(), Comment: q.string()}
}

// response é a resposta: o resultado e os campos.
type response struct{ w *stream.DynamicWriteBuffer }

func newResponse(r accounts.Result) *response {
	p := &response{w: stream.NewDynamicWriteBuffer(64)}
	p.byte(r.Code)
	if r.Code == accounts.Refused {
		p.byte(r.Reason)
	}
	return p
}

func (p *response) byte(v byte)   { _ = p.w.WriteByte(v) }
func (p *response) word(v uint16) { _ = p.w.WriteWord(v) }
func (p *response) quad(v uint32) { _ = p.w.WriteQuad(v) }
func (p *response) string(s string) {
	_ = stream.WriteString(p.w, s)
}
func (p *response) flag(b bool) {
	if b {
		p.byte(1)
	} else {
		p.byte(0)
	}
}

// Handle responde a um pedido (o comando e os campos, sem o tamanho) com a
// resposta (o resultado e os campos, sem o tamanho).
func (s *Session) Handle(req []byte) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := &request{r: stream.NewReadBuffer(req)}
	cmd := q.byte()
	if q.err != nil {
		return []byte{accounts.Failed}
	}
	if !s.authenticated {
		if cmd != cmdLogin {
			return []byte{accounts.Failed}
		}
		app := q.byte()
		pw := q.string()
		data := ""
		if app == 1 {
			data = q.string()
		}
		if q.err != nil {
			return []byte{accounts.Failed}
		}
		r := s.svc.Authenticate(app, pw, data)
		s.authenticated = r.Code == accounts.OK
		return newResponse(r).w.Bytes()
	}
	p := s.dispatch(cmd, q)
	if q.err != nil {
		return []byte{accounts.Failed}
	}
	return p.w.Bytes()
}

// rejected é a resposta de um comando cujo pedido não se leu (o resultado
// é trocado por 3 em Handle).
var rejected = newResponse(accounts.Result{Code: accounts.Failed})

func (s *Session) dispatch(cmd byte, q *request) *response {
	svc := s.svc
	switch cmd {
	case cmdCheckPassword:
		n, pw, ip := q.quad(), q.string(), q.string()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.CheckAccountPassword(n, pw, ip))
	case cmdLoginAdmin:
		q.quad()
		q.byte()
		return newResponse(accounts.Result{Code: accounts.Refused, Reason: 1})
	case cmdLoginGame:
		return s.loginGame(q)
	case cmdLogoutGame:
		id, level, prof, res, last, tutor := q.quad(), q.word(), q.string(), q.string(), q.quad(), q.word()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.LogoutGame(id, int32(level), prof, res, int64(int32(last)), int32(tutor)))
	case cmdSetNamelock:
		p := q.penalty()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.SetNamelock(p))
	case cmdBanishAccount:
		p, final := q.penalty(), q.flag()
		if q.err != nil {
			return rejected
		}
		b, r := svc.BanishAccount(p, final)
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.quad(b.Number)
			out.byte(daysByte(b.Days))
			out.flag(b.FinalWarning)
		}
		return out
	case cmdSetNotation:
		p := q.penalty()
		if q.err != nil {
			return rejected
		}
		n, r := svc.SetNotation(p)
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.quad(n)
		}
		return out
	case cmdReportStatement:
		return s.reportStatement(q)
	case cmdBanishIPAddress:
		p := q.penalty()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.BanishIPAddress(p))
	case cmdLogCharacterDeath:
		d := port.Death{Character: q.quad(), Level: int32(q.word()), Killer: q.quad(), KillerName: q.string(),
			Unjustified: q.flag(), Time: int64(q.quad())}
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.LogCharacterDeath(d))
	case cmdAddBuddy, cmdRemoveBuddy:
		acc, buddy := q.quad(), q.quad()
		if q.err != nil {
			return rejected
		}
		if cmd == cmdAddBuddy {
			return newResponse(svc.AddBuddy(acc, buddy))
		}
		return newResponse(svc.RemoveBuddy(acc, buddy))
	case cmdDecrementIsOnline:
		id := q.quad()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.DecrementIsOnline(id))
	}
	if out := s.houses(cmd, q); out != nil {
		return out
	}
	if out := s.world(cmd, q); out != nil {
		return out
	}
	return s.admin(cmd, q)
}

func daysByte(days int) byte {
	if days < 0 || days > 0xfe {
		return 0xff
	}
	return byte(days)
}

func (s *Session) loginGame(q *request) *response {
	acc, name, pw, ip := q.quad(), q.string(), q.string(), q.string()
	private := q.flag()
	q.flag() // o byte zero
	gm := q.flag()
	if q.err != nil {
		return rejected
	}
	l, r := s.svc.LoginGame(acc, name, pw, ip, private, gm)
	out := newResponse(r)
	if r.Code != accounts.OK {
		return out
	}
	out.quad(l.ID)
	out.string(l.Name)
	out.byte(byte(l.Sex))
	out.string(l.Guild)
	out.string(l.Rank)
	out.string(l.Title)
	n := min(len(l.Buddies), maxListBuddies)
	out.byte(byte(n))
	for _, b := range l.Buddies[:n] {
		out.quad(b.ID)
		out.string(b.Name)
	}
	out.byte(byte(len(l.Rights)))
	for _, right := range l.Rights {
		out.string(right)
	}
	out.flag(l.PremiumActivated)
	return out
}

// reportStatement lê a denúncia: reportStatement(ulong gamemaster, char*
// nome, char* motivo, char* comentário, ulong punição, ulong fala, int n,
// ulong* ids, ulong* horas, ulong* personagens, char (*)[30] canais,
// char (*)[256] textos) no query.c. As falas de número 0 não vêm (o
// cliente as pula), mas o n as conta: a leitura para no fim do pedido.
func (s *Session) reportStatement(q *request) *response {
	gm, name, reason, comment := q.quad(), q.string(), q.string(), q.string()
	number, statement := q.quad(), q.quad()
	n := int(q.word())
	var lines []port.StatementLine
	for i := 0; i < n && q.err == nil && q.r.Remaining() > 0; i++ {
		lines = append(lines, port.StatementLine{ID: q.quad(), Time: int64(q.quad()), Character: q.quad(),
			Channel: q.string(), Text: q.string()})
	}
	if q.err != nil {
		return rejected
	}
	return newResponse(s.svc.ReportStatement(gm, name, reason, comment, number, statement, lines))
}

func (s *Session) houses(cmd byte, q *request) *response {
	svc := s.svc
	switch cmd {
	case cmdFinishAuctions:
		as, r := svc.FinishAuctions()
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.word(uint16(len(as)))
			for _, a := range as {
				out.word(a.House)
				out.quad(a.Bidder)
				out.string(a.BidderName)
				out.quad(uint32(a.Bid))
			}
		}
		return out
	case cmdTransferHouses:
		ts, r := svc.TransferHouses()
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.word(uint16(len(ts)))
			for _, t := range ts {
				out.word(t.House)
				out.quad(t.NewOwner)
				out.string(t.Name)
				out.quad(uint32(t.Price))
			}
		}
		return out
	case cmdEvictFreeAccounts:
		os, r := svc.EvictFreeAccounts()
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.word(uint16(len(os)))
			for _, o := range os {
				out.word(o.House)
				out.quad(o.Owner)
			}
		}
		return out
	case cmdEvictDeleted:
		os, r := svc.EvictDeletedCharacters()
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.word(uint16(len(os)))
			for _, o := range os {
				out.word(o.House)
			}
		}
		return out
	case cmdEvictExGuildleaders:
		n := int(q.word())
		var hs []accounts.GuildHouse
		for i := 0; i < n && q.err == nil; i++ {
			hs = append(hs, accounts.GuildHouse{House: q.word(), Leader: q.quad()})
		}
		if q.err != nil {
			return rejected
		}
		ev, r := svc.EvictExGuildleaders(hs)
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.word(uint16(len(ev)))
			for _, h := range ev {
				out.word(h)
			}
		}
		return out
	case cmdInsertHouseOwner, cmdUpdateHouseOwner:
		h, owner, paid := q.word(), q.quad(), q.quad()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.SetHouseOwner(h, owner, int64(int32(paid))))
	case cmdDeleteHouseOwner:
		h := q.word()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.DeleteHouseOwner(h))
	case cmdGetHouseOwners:
		os, r := svc.GetHouseOwners()
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.word(uint16(len(os)))
			for _, o := range os {
				out.word(o.House)
				out.quad(o.Owner)
				out.string(o.OwnerName)
				out.quad(uint32(o.PaidUntil))
			}
		}
		return out
	case cmdGetAuctions:
		as, r := svc.GetAuctions()
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.word(uint16(len(as)))
			for _, a := range as {
				out.word(a.House)
			}
		}
		return out
	case cmdStartAuction:
		h := q.word()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.StartAuction(h))
	case cmdInsertHouses:
		n := int(q.word())
		var hs []port.House
		for i := 0; i < n && q.err == nil; i++ {
			hs = append(hs, port.House{ID: q.word(), Name: q.string(), Rent: int32(q.quad()), Description: q.string(),
				Size: int32(q.word()), X: int32(q.word()), Y: int32(q.word()), Z: int32(q.byte()), Town: q.string(),
				GuildHouse: q.flag()})
		}
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.InsertHouses(hs))
	case cmdExcludeFromAuctions:
		id := q.quad()
		q.flag()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.ExcludeFromAuctions(id))
	case cmdCancelHouseTransfer:
		h := q.word()
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.CancelHouseTransfer(h))
	}
	return nil
}

func (s *Session) world(cmd byte, q *request) *response {
	svc := s.svc
	switch cmd {
	case cmdClearIsOnline:
		n, r := svc.ClearIsOnline()
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.word(uint16(n))
		}
		return out
	case cmdCreatePlayerlist:
		n := q.word()
		var list []port.OnlineEntry
		if n != noList {
			for i := 0; i < int(n) && q.err == nil; i++ {
				list = append(list, port.OnlineEntry{Name: q.string(), Level: int32(q.word()), Profession: q.string()})
			}
		}
		if q.err != nil {
			return rejected
		}
		rec, r := svc.CreatePlayerlist(list, n == noList)
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.flag(rec)
		}
		return out
	case cmdLogKilled:
		n := int(q.word())
		var stats []port.KillStatistic
		for i := 0; i < n && q.err == nil; i++ {
			stats = append(stats, port.KillStatistic{Race: q.string(), Killed: int32(q.quad()), Killer: int32(q.quad())})
		}
		if q.err != nil {
			return rejected
		}
		return newResponse(svc.LogKilledCreatures(stats))
	case cmdLoadPlayers:
		from := q.quad()
		if q.err != nil {
			return rejected
		}
		cs, r := svc.LoadPlayers(from)
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.quad(uint32(len(cs)))
			for _, c := range cs {
				out.string(c.Name)
				out.quad(c.ID)
			}
		}
		return out
	case cmdWorldConfig:
		w, r := svc.LoadWorldConfig()
		out := newResponse(r)
		if r.Code == accounts.OK {
			out.byte(w.Type)
			out.byte(w.RebootHour)
			for _, b := range w.IP {
				out.byte(b)
			}
			out.word(w.Port)
			out.word(w.MaxPlayers)
			out.word(w.PremiumBuffer)
			out.word(w.MaxNewbies)
			out.word(w.PremiumNewbies)
		}
		return out
	}
	return nil
}

// admin são os comandos das ferramentas e do site (200 a 215): por
// enquanto, sem dados (specs/modules/queryserver.md, seção 5).
func (s *Session) admin(cmd byte, q *request) *response {
	ok := newResponse(accounts.Result{Code: accounts.OK})
	switch cmd {
	case cmdGetKeptCharacters, cmdGetDeleted, cmdGetHidden:
		q.quad()
		ok.quad(0)
		return ok
	case cmdDeleteOldCharacter:
		q.quad()
		return ok
	case cmdCreateHighscores, cmdCreateCensus, cmdCreateKillStatistics:
		return ok // o pedido é ignorado
	case cmdGetPlayersOnline:
		ok.byte(1)
		ok.string(s.svc.World)
		ok.word(0)
		return ok
	case cmdGetWorlds:
		ok.byte(1)
		ok.string(s.svc.World)
		return ok
	case cmdGetServerLoad:
		q.string()
		q.byte()
		for i := 0; i < serverLoadPoints; i++ {
			ok.word(0xffff)
		}
		return ok
	case cmdInsertPaymentOld, cmdAddPaymentOld, cmdCancelPaymentOld, cmdInsertPaymentNew, cmdAddPaymentNew,
		cmdCancelPaymentNew:
		return newResponse(accounts.Result{Code: accounts.Refused, Reason: 1})
	}
	return newResponse(accounts.Result{Code: accounts.Failed})
}
