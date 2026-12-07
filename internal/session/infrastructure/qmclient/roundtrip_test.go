package qmclient

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
	"github.com/brunoofgod/go-tibia772/internal/session/application/accounts"
	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/punishment"
	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/accountdb"
	qm "github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager/server"
)

// A ida e volta: o cliente verificado do query.c (qm.Connection) fala com o
// QueryManager embutido pelo transporte local, e cada comando confere o
// que o cliente leu (specs/modules/queryserver.md).

const (
	world  = "Synthetica"
	qmPass = "synthqm"
	accA   = 111111
	accB   = 222222
	pwA    = "synthpwa"
	pwB    = "synthpwb"
	ipA    = "10.0.0.1"
)

type env struct{ errs []string }

func (e *env) Error(s string)      { e.errs = append(e.errs, s) }
func (e *env) Print(int32, string) {}

type fixture struct {
	store *accountdb.Store
	now   int64
	conn  *qm.Connection
	env   *env
	amy   uint32 // da conta A
	bob   uint32 // da conta A
	cid   uint32 // da conta B
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st, err := accountdb.Open(":memory:", accountdb.WithBcryptCost(bcrypt.MinCost))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := &fixture{store: st, now: 1_000_000, env: &env{}}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.SaveWorld(port.World{Name: world, Type: 1, RebootHour: 9, IP: [4]byte{127, 0, 0, 1}, Port: 7172,
		MaxPlayers: 900, PremiumBuffer: 100, MaxNewbies: 300, PremiumNewbies: 50}))
	must(st.CreateAccount(accA, pwA))
	must(st.CreateAccount(accB, pwB))
	mk := func(acc uint32, name string, sex account.Sex) uint32 {
		id, err := st.CreateCharacter(account.Character{Account: acc, Name: name, World: world, Sex: sex})
		must(err)
		return id
	}
	f.amy = mk(accA, "Amy Synth", account.Female)
	f.bob = mk(accA, "Bob Synth", account.Male)
	f.cid = mk(accB, "Cid Synth", account.Male)
	svc := &accounts.Service{Store: st, World: world, Password: qmPass, Now: func() int64 { return f.now }}
	local := &Local{Server: &server.Server{Service: svc}}
	cfg := &qm.Config{Servers: []qm.Server{{Host: "local", Port: 7174, Password: qmPass}}}
	data := world
	cfg.SetLoginData(1, &data)
	f.conn = qm.NewConnection(0x4000, cfg, f.env, local)
	if f.conn.Socket < 0 {
		t.Fatalf("não autenticou: %v", f.env.errs)
	}
	return f
}

func (f *fixture) login(name, pw string) (int32, qm.GameLogin) {
	var out qm.GameLogin
	n := name
	r := f.conn.LoginGame(accA, &n, pw, ipA, false, false, false, &out)
	return r, out
}

func TestAuthentication(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	svc := &accounts.Service{Store: f.store, World: world, Password: qmPass, Now: func() int64 { return 1 }}
	for _, c := range []struct {
		pw, world string
		ok        bool
	}{{qmPass, world, true}, {"errada", world, false}, {qmPass, "Outro", false}} {
		local := &Local{Server: &server.Server{Service: svc}}
		cfg := &qm.Config{Servers: []qm.Server{{Host: "local", Password: c.pw}}}
		d := c.world
		cfg.SetLoginData(1, &d)
		conn := qm.NewConnection(0x4000, cfg, &env{}, local)
		if (conn.Socket >= 0) != c.ok {
			t.Errorf("%+v: socket %d", c, conn.Socket)
		}
	}
	// antes da autenticação, qualquer comando é o erro
	s := (&server.Server{Service: svc}).NewSession()
	if r := s.Handle([]byte{53}); len(r) != 1 || r[0] != accounts.Failed {
		t.Fatalf("sem autenticação: %v", r)
	}
	if r := s.Handle(nil); r[0] != accounts.Failed {
		t.Fatal("vazio")
	}
}

func TestLoginGame(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.SetAccountRights(accA, []string{"GAMEMASTER_OUTFIT", accounts.RightMulticlient}); err != nil {
		t.Fatal(err)
	}
	f.store.AddBuddy(accA, f.cid)
	c, _ := f.store.CharacterByID(f.amy)
	c.Guild, c.Rank, c.Title = "Synths", "Leader", "the First"
	f.store.SaveCharacter(c)
	a, _ := f.store.Account(accA)
	a.AddPremium(10, f.now)
	f.store.SaveAccount(a)

	r, out := f.login("amy synth", pwA)
	if r != 0 {
		t.Fatalf("login %d %v", r, f.env.errs)
	}
	if out.CharacterID != f.amy || out.Sex != int32(account.Female) || out.Guild != "Synths" || out.Rank != "Leader" ||
		out.Title != "the First" || out.NumBuddies != 1 || out.BuddyIDs[0] != f.cid || out.BuddyNames[0] != "Cid Synth" ||
		out.PremiumActivated {
		t.Fatalf("resposta %+v", out)
	}
	// os direitos: o premium e o GAMEMASTER_OUTFIT (bit 71) ligados
	if out.Rights[0]&1 == 0 || out.Rights[71/8]&(1<<(71%8)) == 0 {
		t.Fatalf("direitos %v", out.Rights)
	}
	if len(f.env.errs) != 0 {
		t.Fatalf("o cliente registrou erros: %v", f.env.errs)
	}
	got, _ := f.store.CharacterByID(f.amy)
	if !got.Online || got.LastIP != ipA || got.LastLogin != f.now {
		t.Fatalf("online %+v", got)
	}
	// com ALLOW_MULTICLIENT, o segundo personagem da conta entra
	if r, _ := f.login("Bob Synth", pwA); r != 0 {
		t.Fatalf("multiclient com o direito: %d", r)
	}
	// o nome volta como no banco
	n := "AMY SYNTH"
	var o2 qm.GameLogin
	if f.conn.LoginGame(accA, &n, pwA, ipA, false, false, false, &o2); n != "Amy Synth" {
		t.Fatalf("nome %q", n)
	}
}

func TestLoginGameRefusals(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r, _ := f.login("Ninguem", pwA)
	if r != accounts.ReasonNoCharacter {
		t.Fatalf("inexistente %d", r)
	}
	// outra conta: corrupt data
	n := "Cid Synth"
	var out qm.GameLogin
	if r := f.conn.LoginGame(accA, &n, pwA, ipA, false, false, false, &out); r != accounts.ReasonWrongAccountData {
		t.Fatalf("outra conta %d", r)
	}
	// senha errada até bloquear a conta
	for i := 0; i < account.MaxFailedLogins; i++ {
		if r, _ := f.login("Amy Synth", "x"); r != accounts.ReasonWrongPassword {
			t.Fatalf("senha errada %d: %d", i, r)
		}
	}
	if r, _ := f.login("Amy Synth", pwA); r != accounts.ReasonAccountBlocked {
		t.Fatalf("bloqueada %d", r)
	}
	f.now += account.AccountBlockTime
	if r, _ := f.login("Amy Synth", pwA); r != 0 {
		t.Fatalf("depois do bloqueio %d", r)
	}
	// o IP bloqueado: 10 erradas na janela
	f.now += account.IPFailureWindow
	// 5 erradas em cada conta: 10 do mesmo IP (a quinta bloqueia a conta, e
	// a conta bloqueada não conta mais o IP)
	cid := func(pw string) int32 {
		n := "Cid Synth"
		var o qm.GameLogin
		return f.conn.LoginGame(accB, &n, pw, ipA, false, false, false, &o)
	}
	for i := 0; i < 4; i++ {
		f.login("Bob Synth", "x")
		cid("x")
	}
	f.login("Bob Synth", "x")
	cid("x")
	if r := cid(pwB); r != accounts.ReasonIPBlocked {
		t.Fatalf("IP bloqueado %d", r)
	}
	f.now += account.IPFailureWindow + 1
	// o multiclient: a Amy está online
	if r, _ := f.login("Bob Synth", pwA); r != accounts.ReasonMulticlient {
		t.Fatalf("multiclient %d", r)
	}
	f.conn.DecrementIsOnline(f.amy)
	if r, _ := f.login("Bob Synth", pwA); r != 0 {
		t.Fatalf("depois do decrement %d", r)
	}
	f.conn.DecrementIsOnline(f.bob)
	// o cliente de gamemaster e o mundo privado
	n = "Bob Synth"
	if r := f.conn.LoginGame(accA, &n, pwA, ipA, false, false, true, &out); r != accounts.ReasonGamemasterOnly {
		t.Fatalf("gamemaster %d", r)
	}
	if r := f.conn.LoginGame(accA, &n, pwA, ipA, true, false, false, &out); r != accounts.ReasonNotInvited {
		t.Fatalf("privado %d", r)
	}
	f.store.SetAccountRights(accA, []string{accounts.RightGamemaster, accounts.RightInvited})
	if r := f.conn.LoginGame(accA, &n, pwA, ipA, true, false, true, &out); r != 0 {
		t.Fatalf("com os direitos %d (%v)", r, f.env.errs)
	}
	f.conn.DecrementIsOnline(f.bob)
	// o namelock, o banimento e o IP banido
	c, _ := f.store.CharacterByID(f.bob)
	c.Namelock = true
	f.store.SaveCharacter(c)
	if r, _ := f.login("Bob Synth", pwA); r != accounts.ReasonNamelock {
		t.Fatalf("namelock %d", r)
	}
	f.store.AddPunishment(punishment.Punishment{Kind: punishment.IPBanishment, IP: ipA, Time: f.now})
	if r, _ := f.login("Amy Synth", pwA); r != accounts.ReasonIPBanished {
		t.Fatalf("IP banido %d", r)
	}
	f.store.AddPunishment(punishment.Punishment{Kind: punishment.AccountBanishment, Account: accA, Time: f.now})
	if r, _ := f.login("Amy Synth", pwA); r != accounts.ReasonBanished {
		t.Fatalf("banido %d", r)
	}
	// apagado, outro mundo, conta apagada
	c, _ = f.store.CharacterByID(f.amy)
	c.World = "Outro"
	f.store.SaveCharacter(c)
	if r, _ := f.login("Amy Synth", pwA); r != accounts.ReasonOtherWorld {
		t.Fatalf("outro mundo %d", r)
	}
	c.Deleted = true
	f.store.SaveCharacter(c)
	if r, _ := f.login("Amy Synth", pwA); r != accounts.ReasonDeleted {
		t.Fatalf("apagado %d", r)
	}
	a, _ := f.store.Account(accA)
	a.Deleted = true
	f.store.SaveAccount(a)
	if r, _ := f.login("Bob Synth", pwA); r != accounts.ReasonAccountDeleted {
		t.Fatalf("conta apagada %d", r)
	}
	if len(f.env.errs) != 0 {
		t.Fatalf("o cliente registrou erros: %v", f.env.errs)
	}
}

func TestSessionCommands(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := f.conn
	var wc qm.WorldConfig
	if q.LoadWorldConfig(&wc) != 0 || wc.Type != 1 || wc.RebootTime != 9*60 || wc.Address != [4]int32{127, 0, 0, 1} ||
		wc.Port != 7172 || wc.MaxPlayers != 900 || wc.PremiumBuffer != 100 || wc.MaxNewbies != 300 || wc.PremiumNewbies != 50 {
		t.Fatalf("WorldConfig %+v", wc)
	}
	if q.CheckAccountPassword(accA, pwA, ipA) != 0 || q.CheckAccountPassword(accA, "x", ipA) != 2 ||
		q.CheckAccountPassword(999, pwA, ipA) != 1 {
		t.Fatal("CheckAccountPassword")
	}
	f.login("Amy Synth", pwA)
	if q.LogoutGame(f.amy, 12, "Knight", "Synthtown", int32(f.now), 30) != 0 {
		t.Fatal("LogoutGame")
	}
	c, _ := f.store.CharacterByID(f.amy)
	if c.Online || c.Level != 12 || c.Profession != "Knight" || c.Residence != "Synthtown" || c.LastLogin != f.now {
		t.Fatalf("logout %+v", c)
	}
	if q.AddBuddy(accA, f.cid) != 0 || q.AddBuddy(accA, 9999) != 0 || q.RemoveBuddy(accA, 9999) != 0 {
		t.Fatal("amigos")
	}
	if bs, _ := f.store.Buddies(accA); len(bs) != 1 {
		t.Fatal("amigo gravado")
	}
	if q.LogCharacterDeath(f.amy, 12, 0, "a rat", false, int32(f.now)) != 0 {
		t.Fatal("LogCharacterDeath")
	}
	f.login("Amy Synth", pwA)
	f.store.CharacterByID(f.bob) // a Amy está online
	var n int32
	if q.ClearIsOnline(&n) != 0 || n != 1 {
		t.Fatalf("ClearIsOnline %d", n)
	}
	var rec bool
	players := []qm.OnlinePlayer{{Name: "Amy Synth", Level: 12, Profession: "Knight"}}
	if q.CreatePlayerlist(1, players, &rec) != 0 || !rec {
		t.Fatal("CreatePlayerlist recorde")
	}
	if q.CreatePlayerlist(-1, nil, &rec) != 0 || rec {
		t.Fatal("CreatePlayerlist sem lista")
	}
	if q.LogKilledCreatures([]qm.KilledCreature{{Name: "rat", Killed: 3, Killer: 1}}) != 0 {
		t.Fatal("LogKilledCreatures")
	}
	names, ids := make([]string, 10), make([]uint32, 10)
	if q.LoadPlayers(0, &n, names, ids) != 0 || n != 3 || names[0] != "Amy Synth" || ids[2] != f.cid {
		t.Fatalf("LoadPlayers %d %v %v", n, names, ids)
	}
	if q.LoadPlayers(f.cid, &n, names, ids) != 0 || n != 1 {
		t.Fatal("LoadPlayers a partir")
	}
	if len(f.env.errs) != 0 {
		t.Fatalf("o cliente registrou erros: %v", f.env.errs)
	}
}

func TestPunishments(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := f.conn
	gm := f.bob // quem pune
	pen := func(name string) *qm.Punishment {
		return &qm.Punishment{Name: name, IP: "10.0.0.9", Reason: "Insulting", Comment: "c"}
	}
	var num uint32
	if q.SetNotation(gm, pen("Ninguem"), &num) != accounts.PunishNoPlayer {
		t.Fatal("anotação de inexistente")
	}
	for i := 0; i < punishment.NotationsForBanishment; i++ {
		if q.SetNotation(gm, pen("Cid Synth"), &num) != 0 || num == 0 {
			t.Fatalf("anotação %d", i)
		}
	}
	ps, _ := f.store.Punishments(punishment.Notation, 0, f.cid, "")
	if len(ps) != punishment.NotationsForBanishment || ps[0].Gamemaster != gm || ps[0].Reason != "Insulting" {
		t.Fatalf("anotações %+v", ps)
	}
	// a quinta anotação baniu a conta B
	if bs, _ := f.store.Punishments(punishment.AccountBanishment, accB, 0, ""); len(bs) != 1 {
		t.Fatal("a quinta anotação não baniu")
	}
	final, days := false, int32(0)
	if q.BanishAccount(gm, pen("Cid Synth"), &final, &days, &num) != accounts.BanishAlready {
		t.Fatal("já banida")
	}
	// a conta A: a escala
	if q.BanishAccount(gm, pen("Amy Synth"), &final, &days, &num) != 0 || days != punishment.FirstBanishmentDays || final {
		t.Fatalf("1º banimento %d %v", days, final)
	}
	f.now += 8 * 86400
	if q.BanishAccount(gm, pen("Amy Synth"), &final, &days, &num) != 0 || days != punishment.FinalWarningDays || !final {
		t.Fatalf("2º banimento %d %v", days, final)
	}
	f.now += 31 * 86400
	final = false
	if q.BanishAccount(gm, pen("Amy Synth"), &final, &days, &num) != 0 || days != -1 || final {
		t.Fatalf("3º banimento %d %v", days, final)
	}
	if q.BanishAccount(gm, pen("Ninguem"), &final, &days, &num) != accounts.PunishNoPlayer {
		t.Fatal("banir inexistente")
	}
	// NO_BANISHMENT: o deus ou gamemaster
	f.store.SetCharacterRights(f.bob, []string{accounts.RightNoBanish})
	if q.SetNotation(gm, pen("Bob Synth"), &num) != accounts.PunishImmune ||
		q.SetNamelock(gm, pen("Bob Synth")) != accounts.NamelockApproved ||
		q.BanishAccount(gm, pen("Bob Synth"), &final, &days, &num) != accounts.PunishImmune ||
		q.BanishIPAddress(gm, pen("Bob Synth")) != accounts.PunishImmune {
		t.Fatal("NO_BANISHMENT")
	}
	if q.SetNamelock(gm, pen("Cid Synth")) != 0 || q.SetNamelock(gm, pen("Cid Synth")) != accounts.NamelockAlready ||
		q.SetNamelock(gm, pen("Ninguem")) != accounts.PunishNoPlayer {
		t.Fatal("namelock")
	}
	if c, _ := f.store.CharacterByID(f.cid); !c.Namelock {
		t.Fatal("namelock gravado")
	}
	if q.BanishIPAddress(gm, pen("Cid Synth")) != 0 || q.BanishIPAddress(gm, pen("Ninguem")) != accounts.PunishNoPlayer {
		t.Fatal("BanishIPAddress")
	}
	if ips, _ := f.store.Punishments(punishment.IPBanishment, 0, 0, "10.0.0.9"); len(ips) != 1 {
		t.Fatal("o IP mandado pelo jogo")
	}
	// a denúncia: as falas de número 0 não vão
	sts := []qm.Statement{{ID: 0}, {ID: 76, Time: 4, Character: f.amy, Channel: "Game-Chat", Text: "oi"},
		{ID: 77, Time: 5, Character: f.cid, Channel: "Game-Chat", Text: "ei"}}
	if q.ReportStatement(gm, "Cid Synth", "Insulting", "c", num, 77, sts) != 0 {
		t.Fatalf("denúncia %v", f.env.errs)
	}
	lines, _ := f.store.ReportLines(77)
	if len(lines) != 2 || lines[0].ID != 76 || lines[1].Character != f.cid || lines[1].Channel != "Game-Chat" || lines[1].Text != "ei" {
		t.Fatalf("falas %+v", lines)
	}
	if q.ReportStatement(gm, "Cid Synth", "Insulting", "c", 0, 77, sts) != accounts.ReportAlready ||
		q.ReportStatement(gm, "Ninguem", "Insulting", "c", 0, 1, nil) != accounts.PunishNoPlayer {
		t.Fatal("denúncia repetida ou de inexistente")
	}
	if len(f.env.errs) != 0 {
		t.Fatalf("o cliente registrou erros: %v", f.env.errs)
	}
}

func TestHouses(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := f.conn
	hs := []qm.HouseRecord{{ID: 1, Name: "Cottage", Rent: 90, Description: "d", Size: 9, X: 32031, Y: 32031, Z: 7,
		Town: "Synthtown"}, {ID: 2, Name: "Hall", GuildHouse: true}}
	if q.InsertHouses(hs) != 0 {
		t.Fatal("InsertHouses")
	}
	if got, _ := f.store.Houses(world); len(got) != 2 || got[0].X != 32031 || !got[1].GuildHouse {
		t.Fatalf("casas %+v", got)
	}
	if q.InsertHouseOwner(1, f.amy, 500) != 0 || q.UpdateHouseOwner(2, f.cid, 600) != 0 {
		t.Fatal("donos")
	}
	f.store.SetHouseOwner(world, 3, 9999, 0) // o dono que não existe
	deals := make([]qm.HouseDeal, 5)
	n := int32(5)
	if q.GetHouseOwners(&n, deals) != 0 || n != 3 || deals[0].Name != "Amy Synth" || deals[1].Price != 600 || deals[2].Name != "" {
		t.Fatalf("GetHouseOwners %d %+v", n, deals)
	}
	n = 1
	if q.GetHouseOwners(&n, deals) != -1 {
		t.Fatal("o limite do cliente")
	}
	// sem premium: os dois donos saem; a Amy ganha premium
	a, _ := f.store.Account(accA)
	a.AddPremium(5, f.now)
	f.store.SaveAccount(a)
	ev := make([]qm.HouseEviction, 5)
	n = 5
	if q.EvictFreeAccounts(&n, ev) != 0 || n != 1 || ev[0].House != 2 || ev[0].Owner != f.cid {
		t.Fatalf("EvictFreeAccounts %d %+v", n, ev)
	}
	c, _ := f.store.CharacterByID(f.cid)
	c.Deleted = true
	f.store.SaveCharacter(c)
	ids := make([]uint16, 5)
	n = 5
	if q.EvictDeletedCharacters(&n, ids) != 0 || n != 2 || ids[0] != 2 || ids[1] != 3 {
		t.Fatalf("EvictDeletedCharacters %d %v", n, ids)
	}
	c, _ = f.store.CharacterByID(f.amy)
	c.Guild = "Synths"
	f.store.SaveCharacter(c)
	c, _ = f.store.CharacterByID(f.cid) // apagado, mas ainda com guilda
	c.Guild = "Synths"
	f.store.SaveCharacter(c)
	var count int32
	houses, leaders := []uint16{1, 2, 3}, []uint32{f.amy, f.bob, f.cid}
	if q.EvictExGuildleaders(3, &count, houses, leaders) != 0 || count != 2 || houses[0] != 2 || houses[1] != 3 {
		t.Fatalf("EvictExGuildleaders %d %v", count, houses)
	}
	if q.DeleteHouseOwner(2) != 0 {
		t.Fatal("DeleteHouseOwner")
	}
	// os leilões
	if q.StartAuction(2) != 0 {
		t.Fatal("StartAuction")
	}
	n = 5
	if q.GetAuctions(&n, ids) != 0 || n != 1 || ids[0] != 2 {
		t.Fatalf("GetAuctions %d %v", n, ids)
	}
	f.store.Bid(world, 2, f.bob, 1000)
	n = 5
	if q.FinishAuctions(&n, deals) != 0 || n != 0 {
		t.Fatal("antes do fim")
	}
	f.now += 7 * 86400
	n = 5
	if q.FinishAuctions(&n, deals) != 0 || n != 1 || deals[0].CharacterID != f.bob || deals[0].Name != "Bob Synth" ||
		deals[0].Price != 1000 {
		t.Fatalf("FinishAuctions %d %+v", n, deals)
	}
	q.StartAuction(2)
	f.store.Bid(world, 2, f.bob, 10)
	if q.ExcludeFromAuctions(f.bob, true) != 0 {
		t.Fatal("ExcludeFromAuctions")
	}
	if as, _ := f.store.Auctions(world); as[0].Bidder != 0 {
		t.Fatal("o lance ficou")
	}
	// as transferências
	f.store.AddTransfer(world, port.Transfer{House: 1, NewOwner: f.bob, Price: 77})
	f.store.AddTransfer(world, port.Transfer{House: 2, NewOwner: f.bob, Price: 88})
	if q.CancelHouseTransfer(2) != 0 {
		t.Fatal("CancelHouseTransfer")
	}
	n = 5
	if q.TransferHouses(&n, deals) != 0 || n != 1 || deals[0].House != 1 || deals[0].Price != 77 {
		t.Fatalf("TransferHouses %d %+v", n, deals)
	}
	for _, e := range f.env.errs {
		if !strings.Contains(e, "zu viele") {
			t.Fatalf("o cliente registrou erros: %v", f.env.errs)
		}
	}
}

func TestAdminCommands(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := f.conn
	var n int32
	ids := make([]uint32, 4)
	if q.GetKeptCharacters(0, &n, ids) != 0 || n != 0 || q.GetDeletedCharacters(0, &n, ids) != 0 || n != 0 ||
		q.GetHiddenCharacters(0, &n, ids) != 0 || n != 0 || q.DeleteOldCharacter(5) != 0 {
		t.Fatal("listas de personagens")
	}
	if q.CreateHighscores([]qm.Highscore{{CharacterID: 1}}) != 0 || q.CreateCensus() != 0 || q.CreateKillStatistics() != 0 {
		t.Fatal("estatísticas")
	}
	worlds, counts := make([]string, 2), make([]uint16, 2)
	if q.GetPlayersOnline(&n, worlds, counts) != 0 || n != 1 || worlds[0] != world {
		t.Fatal("GetPlayersOnline")
	}
	if q.GetWorlds(&n, worlds) != 0 || n != 1 || worlds[0] != world {
		t.Fatal("GetWorlds")
	}
	var load [600]int32
	if q.GetServerLoad(world, 0, &load) != 0 || load[0] != -1 || load[599] != -1 {
		t.Fatal("GetServerLoad")
	}
	pay := &qm.PaymentData{}
	var id uint32
	var res int32
	var msg string
	var b1, b2 bool
	if q.InsertPaymentDataOld(pay, 0, &id) != 1 || q.InsertPaymentDataNew(pay, "", &id) != 1 ||
		q.AddPaymentOld(1, "c", 1, 1, &res) != 1 || q.AddPaymentNew("c", 1, &res, &msg) != 1 ||
		q.CancelPaymentOld(1, 2, 3, &b1, &msg) != 1 || q.CancelPaymentNew(1, 2, "c", &b1, &b2, &msg) != 1 {
		t.Fatal("pagamentos")
	}
	var w [3]qm.AdminWorld
	var last uint16
	if q.LoginAdmin(accA, false, &n, w[:], &last) != 1 {
		t.Fatal("LoginAdmin")
	}
	if len(f.env.errs) != 0 {
		t.Fatalf("o cliente registrou erros: %v", f.env.errs)
	}
}

// Uma consulta acima de 0xfffe bytes vai e volta com o tamanho de 4 bytes.
func TestLongQuery(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	big := make([]qm.HouseRecord, 300)
	for i := range big {
		big[i] = qm.HouseRecord{ID: uint16(i + 1), Name: fmt.Sprintf("House %d", i), Description: strings.Repeat("d", 300)}
	}
	cfg := &qm.Config{Servers: []qm.Server{{Host: "local", Password: qmPass}}}
	data := world
	cfg.SetLoginData(1, &data)
	svc := &accounts.Service{Store: f.store, World: world, Password: qmPass, Now: func() int64 { return 1 }}
	conn := qm.NewConnection(0x20000, cfg, f.env, &Local{Server: &server.Server{Service: svc}})
	if conn.InsertHouses(big) != 0 {
		t.Fatalf("consulta longa: %v", f.env.errs)
	}
	if hs, _ := f.store.Houses(world); len(hs) != 300 {
		t.Fatalf("%d casas", len(hs))
	}
}

// O transporte TCP sobre o platform/posix: só a ligação (o QueryManager
// externo não existe nos testes).
func TestTCPTransportRefused(t *testing.T) {
	t.Parallel()
	k := posix.New()
	tr := TCP{K: k}
	addr, ok := tr.Resolve("127.0.0.1")
	fd := tr.OpenTCP()
	if !ok || fd < 0 || tr.Connect(fd, addr, 1) != -1 {
		t.Fatal("conectou numa porta fechada")
	}
	if r, _ := tr.Close(fd); r != 0 {
		t.Fatal("Close")
	}
	tr.DelayThread(0, 1)
}
