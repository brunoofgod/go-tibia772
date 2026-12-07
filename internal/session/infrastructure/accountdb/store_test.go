package accountdb

import (
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/punishment"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:", WithBcryptCost(bcrypt.MinCost))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newChar(t *testing.T, s *Store, acc uint32, name string) uint32 {
	t.Helper()
	id, err := s.CreateCharacter(account.Character{Account: acc, Name: name, World: "Synthetica", Sex: account.Male})
	must(t, err)
	return id
}

func TestMigrationsAndReopen(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "accounts.db")
	s, err := Open(path, WithBcryptCost(bcrypt.MinCost))
	must(t, err)
	if v, _ := s.Version(); v != len(migrations) {
		t.Fatalf("versão %d", v)
	}
	must(t, s.CreateAccount(111, "synthpw"))
	must(t, s.Close())
	s, err = Open(path, WithBcryptCost(bcrypt.MinCost))
	must(t, err)
	defer s.Close()
	if v, _ := s.Version(); v != len(migrations) {
		t.Fatalf("versão de novo %d", v)
	}
	if ok, _ := s.VerifyPassword(111, "synthpw"); !ok {
		t.Fatal("a conta não persistiu")
	}
}

func TestAccounts(t *testing.T) {
	t.Parallel()
	s := open(t)
	must(t, s.CreateAccount(111, "synthpw"))
	if err := s.CreateAccount(111, "x"); !errors.Is(err, port.ErrExists) {
		t.Fatalf("duplicada: %v", err)
	}
	if _, err := s.Account(999); !errors.Is(err, port.ErrNotFound) {
		t.Fatalf("inexistente: %v", err)
	}
	a, err := s.Account(111)
	must(t, err)
	if a.PasswordHash == "synthpw" || a.PasswordHash == "" {
		t.Fatal("a senha não ficou com hash")
	}
	if ok, _ := s.VerifyPassword(111, "synthpw"); !ok {
		t.Fatal("senha certa")
	}
	if ok, _ := s.VerifyPassword(111, "outra"); ok {
		t.Fatal("senha errada")
	}
	if _, err := s.VerifyPassword(5, "x"); !errors.Is(err, port.ErrNotFound) {
		t.Fatal("senha de conta inexistente")
	}
	must(t, s.SetPassword(111, "nova"))
	if ok, _ := s.VerifyPassword(111, "nova"); !ok {
		t.Fatal("troca de senha")
	}
	if err := s.SetPassword(5, "x"); !errors.Is(err, port.ErrNotFound) {
		t.Fatal("troca em conta inexistente")
	}
	a.PremiumUntil, a.FailedLogins, a.BlockedUntil, a.Deleted = 5000, 3, 700, true
	must(t, s.SaveAccount(a))
	must(t, s.SetAccountRights(111, []string{"PREMIUM_ACCOUNT", "ALLOW_MULTICLIENT", "PREMIUM_ACCOUNT"}))
	b, _ := s.Account(111)
	if b.PremiumUntil != 5000 || b.FailedLogins != 3 || b.BlockedUntil != 700 || !b.Deleted || len(b.Rights) != 2 ||
		b.Rights[0] != "ALLOW_MULTICLIENT" {
		t.Fatalf("conta gravada %+v", b)
	}
	if err := s.SaveAccount(account.Account{Number: 5}); !errors.Is(err, port.ErrNotFound) {
		t.Fatal("gravar conta inexistente")
	}
	// as tentativas por IP
	for i := int64(0); i < 4; i++ {
		must(t, s.RecordIPFailure("10.0.0.1", 100+i))
	}
	must(t, s.RecordIPFailure("10.0.0.2", 100))
	if n, _ := s.IPFailures("10.0.0.1", 102); n != 2 {
		t.Fatalf("falhas do IP %d", n)
	}
	if n, _ := s.IPFailures("10.0.0.2", 0); n != 0 {
		t.Fatalf("as velhas foram apagadas: %d", n)
	}
}

func TestCharacters(t *testing.T) {
	t.Parallel()
	s := open(t)
	must(t, s.CreateAccount(111, "a"))
	must(t, s.CreateAccount(222, "b"))
	if _, err := s.CreateCharacter(account.Character{Account: 9, Name: "Nobody", World: "W"}); !errors.Is(err, port.ErrNotFound) {
		t.Fatalf("conta inexistente: %v", err)
	}
	zed := newChar(t, s, 111, "Zed Synth")
	amy := newChar(t, s, 111, "Amy Synth")
	bob := newChar(t, s, 222, "Bob Synth")
	if _, err := s.CreateCharacter(account.Character{Account: 222, Name: "amy synth", World: "W"}); !errors.Is(err, port.ErrExists) {
		t.Fatalf("nome repetido sem caixa: %v", err)
	}
	c, err := s.CharacterByName("AMY SYNTH")
	must(t, err)
	if c.ID != amy || c.Level != 1 || c.Sex != account.Male || c.World != "Synthetica" {
		t.Fatalf("por nome %+v", c)
	}
	if _, err := s.CharacterByID(999); !errors.Is(err, port.ErrNotFound) {
		t.Fatal("id inexistente")
	}
	list, _ := s.Characters(111)
	if len(list) != 2 || list[0].Name != "Amy Synth" || list[1].ID != zed {
		t.Fatalf("lista %+v", list)
	}
	c.Level, c.Profession, c.Residence, c.LastLogin, c.LastIP, c.OnlineTime, c.Online, c.Namelock = 8, "Knight", "Synthtown", 900, "10.0.0.1", 60, true, true
	c.Guild, c.Rank, c.Title, c.Hidden, c.Kept = "Synths", "Leader", "the First", true, true
	must(t, s.SaveCharacter(c))
	must(t, s.SetCharacterRights(amy, []string{"GAMEMASTER_OUTFIT"}))
	d, _ := s.CharacterByID(amy)
	if d.Level != 8 || d.Profession != "Knight" || !d.Online || !d.Namelock || !d.Hidden || !d.Kept || d.Guild != "Synths" ||
		d.OnlineTime != 60 || len(d.Rights) != 1 {
		t.Fatalf("gravado %+v", d)
	}
	if err := s.SaveCharacter(account.Character{ID: 999}); !errors.Is(err, port.ErrNotFound) {
		t.Fatal("gravar inexistente")
	}
	on, _ := s.OnlineCharacters(111)
	if len(on) != 1 || on[0].ID != amy {
		t.Fatalf("online %+v", on)
	}
	b, _ := s.CharacterByID(bob)
	b.Online, b.Deleted = true, true
	must(t, s.SaveCharacter(b))
	if n, _ := s.ClearOnline("synthetica"); n != 2 {
		t.Fatalf("ClearOnline %d", n)
	}
	if n, _ := s.ClearOnline("Synthetica"); n != 0 {
		t.Fatalf("ClearOnline de novo %d", n)
	}
	page, _ := s.LoadPlayers("Synthetica", amy, 10)
	if len(page) != 1 || page[0].ID != amy { // o bob está apagado; o zed tem id menor
		t.Fatalf("LoadPlayers %+v", page)
	}
	page, _ = s.LoadPlayers("Synthetica", 0, 1)
	if len(page) != 1 || page[0].ID != zed {
		t.Fatalf("LoadPlayers limite %+v", page)
	}
	// os amigos
	must(t, s.AddBuddy(111, bob))
	must(t, s.AddBuddy(111, bob))
	must(t, s.AddBuddy(111, zed))
	if err := s.AddBuddy(111, 999); !errors.Is(err, port.ErrNotFound) {
		t.Fatalf("amigo inexistente: %v", err)
	}
	bs, _ := s.Buddies(111)
	if len(bs) != 2 || bs[0].ID != zed {
		t.Fatalf("amigos %+v", bs)
	}
	must(t, s.RemoveBuddy(111, zed))
	if bs, _ := s.Buddies(111); len(bs) != 1 {
		t.Fatal("RemoveBuddy")
	}
}

func TestPunishmentsAndReports(t *testing.T) {
	t.Parallel()
	s := open(t)
	must(t, s.LogDeath(port.Death{Character: 1, Level: 5, KillerName: "a rat", Time: 10}))
	n1, err := s.AddPunishment(punishment.Punishment{Kind: punishment.AccountBanishment, Account: 111, Character: 1,
		Gamemaster: 9, Reason: "r", Comment: "c", Time: 10, Until: 20, FinalWarning: true})
	must(t, err)
	n2, _ := s.AddPunishment(punishment.Punishment{Kind: punishment.IPBanishment, IP: "10.0.0.1", Time: 10})
	if n2 != n1+1 {
		t.Fatal("números")
	}
	ps, _ := s.Punishments(punishment.AccountBanishment, 111, 0, "")
	if len(ps) != 1 || !ps[0].FinalWarning || ps[0].Until != 20 || ps[0].Gamemaster != 9 {
		t.Fatalf("banimentos %+v", ps)
	}
	if ps, _ := s.Punishments(punishment.AccountBanishment, 222, 0, ""); len(ps) != 0 {
		t.Fatal("filtro da conta")
	}
	if ps, _ := s.Punishments(punishment.IPBanishment, 0, 0, "10.0.0.1"); len(ps) != 1 {
		t.Fatal("filtro do IP")
	}
	if ps, _ := s.Punishments(punishment.IPBanishment, 0, 7, ""); len(ps) != 0 {
		t.Fatal("filtro do personagem")
	}
	r := port.Report{Gamemaster: 9, Reported: 1, Statement: 77, Punishment: n1, Reason: "x", Time: 5,
		Lines: []port.StatementLine{{ID: 76, Time: 4, Character: 1, Channel: "Game-Chat", Text: "oi"},
			{ID: 77, Time: 5, Character: 2, Channel: "Game-Chat", Text: "ei"}}}
	must(t, s.AddReport(r))
	if err := s.AddReport(r); !errors.Is(err, port.ErrExists) {
		t.Fatalf("denúncia repetida: %v", err)
	}
	if ok, _ := s.Reported(77); !ok {
		t.Fatal("Reported")
	}
	if ok, _ := s.Reported(78); ok {
		t.Fatal("Reported outra")
	}
	lines, err := s.ReportLines(77)
	must(t, err)
	if len(lines) != 2 || lines[1].ID != 77 || lines[1].Channel != "Game-Chat" || lines[0].Text != "oi" {
		t.Fatalf("falas %+v", lines)
	}
}

func TestWorld(t *testing.T) {
	t.Parallel()
	s := open(t)
	if _, err := s.World("Synthetica"); !errors.Is(err, port.ErrNotFound) {
		t.Fatal("mundo inexistente")
	}
	w := port.World{Name: "Synthetica", Type: 1, RebootHour: 9, IP: [4]byte{127, 0, 0, 1}, Port: 7172, MaxPlayers: 900,
		PremiumBuffer: 100, MaxNewbies: 300, PremiumNewbies: 50}
	must(t, s.SaveWorld(w))
	w.Port = 7272
	must(t, s.SaveWorld(w))
	got, err := s.World("synthetica")
	must(t, err)
	if got != w {
		t.Fatalf("mundo %+v", got)
	}
	rec, _ := s.SetOnlineList("Synthetica", []port.OnlineEntry{{Name: "A", Level: 1, Profession: "None"}, {Name: "B"}}, 1)
	if !rec {
		t.Fatal("recorde")
	}
	if rec, _ := s.SetOnlineList("Synthetica", []port.OnlineEntry{{Name: "A"}}, 2); rec {
		t.Fatal("não é recorde")
	}
	if got, _ := s.World("Synthetica"); got.OnlineRecord != 2 {
		t.Fatalf("recorde %d", got.OnlineRecord)
	}
	must(t, s.AddKillStatistics("Synthetica", []port.KillStatistic{{Race: "rat", Killed: 2, Killer: 1}}))
	must(t, s.AddKillStatistics("Synthetica", []port.KillStatistic{{Race: "rat", Killed: 3}}))
	var killed, killer int
	must(t, s.db.QueryRow("SELECT killed, killer FROM kill_statistics WHERE race = 'rat'").Scan(&killed, &killer))
	if killed != 5 || killer != 1 {
		t.Fatalf("estatísticas %d %d", killed, killer)
	}
}

func TestHouses(t *testing.T) {
	t.Parallel()
	s := open(t)
	const w = "Synthetica"
	must(t, s.CreateAccount(111, "a"))
	amy := newChar(t, s, 111, "Amy Synth")
	bob := newChar(t, s, 111, "Bob Synth")
	hs := []port.House{{ID: 1, Name: "Cottage", Rent: 90, Size: 9, X: 32031, Y: 32031, Z: 7, Town: "Synthtown"},
		{ID: 2, Name: "Hall", GuildHouse: true}}
	must(t, s.ReplaceHouses(w, hs))
	must(t, s.ReplaceHouses(w, hs))
	got, _ := s.Houses(w)
	if len(got) != 2 || got[0] != hs[0] || !got[1].GuildHouse {
		t.Fatalf("casas %+v", got)
	}
	must(t, s.SetHouseOwner(w, 1, amy, 100))
	must(t, s.SetHouseOwner(w, 1, bob, 200))
	must(t, s.SetHouseOwner(w, 2, 999, 0))
	os, _ := s.HouseOwners(w)
	if len(os) != 2 || os[0].Owner != bob || os[0].OwnerName != "Bob Synth" || os[0].PaidUntil != 200 || os[1].OwnerName != "" {
		t.Fatalf("donos %+v", os)
	}
	must(t, s.DeleteHouseOwner(w, 2))
	if os, _ := s.HouseOwners(w); len(os) != 1 {
		t.Fatal("DeleteHouseOwner")
	}
	// os leilões
	must(t, s.StartAuction(w, 1, 50))
	must(t, s.StartAuction(w, 2, 50))
	if ok, _ := s.Bid(w, 1, amy, 500); !ok {
		t.Fatal("lance")
	}
	if ok, _ := s.Bid(w, 1, bob, 400); ok {
		t.Fatal("lance menor")
	}
	if won, _ := s.FinishAuctions(w, 49); len(won) != 0 {
		t.Fatal("antes do fim")
	}
	won, err := s.FinishAuctions(w, 50)
	must(t, err)
	if len(won) != 1 || won[0].House != 1 || won[0].Bidder != amy || won[0].BidderName != "Amy Synth" || won[0].Bid != 500 {
		t.Fatalf("vencedores %+v", won)
	}
	as, _ := s.Auctions(w)
	if len(as) != 1 || as[0].House != 2 {
		t.Fatalf("o sem lance continua: %+v", as)
	}
	s.Bid(w, 2, bob, 10)
	must(t, s.ExcludeFromAuctions(bob))
	if as, _ := s.Auctions(w); as[0].Bidder != 0 || as[0].Bid != 0 {
		t.Fatal("ExcludeFromAuctions")
	}
	// as transferências
	must(t, s.AddTransfer(w, port.Transfer{House: 1, NewOwner: amy, Price: 5}))
	must(t, s.AddTransfer(w, port.Transfer{House: 2, NewOwner: bob, Price: 7}))
	must(t, s.CancelTransfer(w, 2))
	ts, _ := s.TakeTransfers(w)
	if len(ts) != 1 || ts[0].Name != "Amy Synth" || ts[0].Price != 5 {
		t.Fatalf("transferências %+v", ts)
	}
	if ts, _ := s.TakeTransfers(w); len(ts) != 0 {
		t.Fatal("tiradas")
	}
}
