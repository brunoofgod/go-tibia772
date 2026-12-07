package integration

import (
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	gport "github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/sessionbridge"
	"github.com/brunoofgod/go-tibia772/internal/session/application/accounts"
	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/punishment"
	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/accountdb"
	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/qmclient"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager/server"
)

// As portas do jogo (gameloop, filestore, houses, players) pela ponte até
// o QueryManager embutido.

type qmEnv struct{ errs []string }

func (e *qmEnv) Error(s string)      { e.errs = append(e.errs, s) }
func (e *qmEnv) Print(int32, string) {}

func newBridge(t *testing.T) (*sessionbridge.Bridge, *accountdb.Store, *qmEnv) {
	t.Helper()
	st, err := accountdb.Open(":memory:", accountdb.WithBcryptCost(bcrypt.MinCost))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.SaveWorld(port.World{Name: "Synthetica", Type: 1, RebootHour: 9, IP: [4]byte{127, 0, 0, 1}, Port: 7172,
		MaxPlayers: 900, PremiumBuffer: 100, MaxNewbies: 300, PremiumNewbies: 50}))
	must(st.CreateAccount(111111, "synthpw"))
	for _, n := range []string{"Amy Synth", "Bob Synth"} {
		_, err := st.CreateCharacter(account.Character{Account: 111111, Name: n, World: "Synthetica", Sex: account.Male})
		must(err)
	}
	svc := &accounts.Service{Store: st, World: "Synthetica", Password: "synthqm", Now: func() int64 { return 1000 }}
	cfg := &querymanager.Config{Servers: []querymanager.Server{{Host: "local", Port: 7174, Password: "synthqm"}}}
	w := "Synthetica"
	cfg.SetLoginData(1, &w)
	env := &qmEnv{}
	return &sessionbridge.Bridge{Config: cfg, Env: env, OS: &qmclient.Local{Server: &server.Server{Service: svc}}}, st, env
}

func TestSessionBridge(t *testing.T) {
	t.Parallel()
	b, st, env := newBridge(t)
	c := b.Connect(0x4000)
	if !c.Connected() {
		t.Fatalf("não conectou: %v", env.errs)
	}
	var wc gameloop.WorldConfig
	if c.LoadWorldConfig(&wc) != 0 || wc.WorldType != 1 || wc.RebootTime != 540 || wc.IP != [4]int32{127, 0, 0, 1} ||
		wc.Port != 7172 || wc.MaxPlayers != 900 || wc.PremiumPlayerBuffer != 100 || wc.MaxNewbies != 300 ||
		wc.PremiumNewbieBuffer != 50 {
		t.Fatalf("mundo %+v", wc)
	}
	amy, _ := st.CharacterByName("Amy Synth")
	bob, _ := st.CharacterByName("Bob Synth")
	// o writer: a punição pelo nome, com o gamemaster
	var num uint32
	if c.SetNotation(bob.ID, "Amy Synth", "10.0.0.1", "Insulting", "c", &num) != 0 || num == 0 {
		t.Fatal("SetNotation")
	}
	if ps, _ := st.Punishments(punishment.Notation, 0, amy.ID, ""); len(ps) != 1 || ps[0].Gamemaster != bob.ID {
		t.Fatalf("anotação %+v", ps)
	}
	final, days := false, int32(0)
	if c.BanishAccount(bob.ID, "Amy Synth", "10.0.0.1", "Insulting", "c", &final, &days, &num) != 0 || days != 7 {
		t.Fatal("BanishAccount")
	}
	if c.SetNamelock(bob.ID, "Ninguem", "", "x", "c") != accounts.PunishNoPlayer ||
		c.BanishIPAddress(bob.ID, "Amy Synth", "10.0.0.1", "x", "c") != 0 {
		t.Fatal("SetNamelock/BanishIPAddress")
	}
	if c.ReportStatement(bob.ID, "Amy Synth", "Insulting", "c", num, 77, 2, []uint32{76, 77}, []uint32{4, 5},
		[]uint32{amy.ID, amy.ID}, []string{"Game-Chat", "Game-Chat"}, []string{"oi", "ei"}) != 0 {
		t.Fatal("ReportStatement")
	}
	if ls, _ := st.ReportLines(77); len(ls) != 2 || ls[1].Text != "ei" {
		t.Fatalf("falas %+v", ls)
	}
	var rec bool
	if c.CreatePlayerlist(1, []string{"Amy Synth"}, []int32{8}, []string{"Knight"}, &rec) != 0 || !rec ||
		c.CreatePlayerlist(-1, nil, nil, nil, &rec) != 0 {
		t.Fatal("CreatePlayerlist")
	}
	if c.LogKilledCreatures(1, []string{"rat"}, []int32{2}, []int32{0}) != 0 ||
		c.LogCharacterDeath(amy.ID, 8, 0, "a rat", false, 1000) != 0 ||
		c.AddBuddy(111111, bob.ID) != 0 || c.RemoveBuddy(111111, bob.ID) != 0 || c.DecrementIsOnline(amy.ID) != 0 ||
		c.LogoutGame(amy.ID, 8, "Knight", "Synthtown", 1000, 3) != 0 {
		t.Fatal("as outras do writer")
	}
	var n int32
	if c.ClearIsOnline(&n) != 0 {
		t.Fatal("ClearIsOnline")
	}
	c.Close()

	// as casas
	h := sessionbridge.Houses{B: b}
	if err := h.InsertHouses([]gport.HouseRecord{{ID: 1, Name: "Cottage", Rent: 90, Size: 9,
		Center: world.Point{X: 32031, Y: 32031, Z: 7}, Town: "Synthtown"}}); err != nil {
		t.Fatal(err)
	}
	st.SetHouseOwner("Synthetica", 1, amy.ID, 5000)
	owners, err := h.GetHouseOwners(10)
	if err != nil || len(owners) != 1 || owners[0].OwnerName != "Amy Synth" || owners[0].PaidUntil != 5000 {
		t.Fatalf("donos %+v %v", owners, err)
	}
	if hs, _ := st.Houses("Synthetica"); len(hs) != 1 || hs[0].X != 32031 || hs[0].Z != 7 {
		t.Fatalf("casas %+v", hs)
	}
	// o índice dos jogadores
	q, ok := sessionbridge.Players{B: b}.Connect()
	if !ok {
		t.Fatal("índice")
	}
	list, err := q.LoadPlayers(0)
	q.Close()
	if err != nil || len(list) != 2 || list[0].Name != "Amy Synth" || list[1].CharacterID != bob.ID {
		t.Fatalf("índice %+v %v", list, err)
	}
	if len(env.errs) != 0 {
		t.Fatalf("o cliente registrou erros: %v", env.errs)
	}
}

// Sem QueryManager (a senha errada), as portas falham sem pânico.
func TestSessionBridgeRefused(t *testing.T) {
	t.Parallel()
	b, _, _ := newBridge(t)
	b.Config.Servers[0].Password = "errada"
	if c := b.Connect(0x4000); c.Connected() {
		t.Fatal("conectou com a senha errada")
	}
	if _, err := (sessionbridge.Houses{B: b}).GetHouseOwners(5); err == nil {
		t.Fatal("casas")
	}
	if err := (sessionbridge.Houses{B: b}).InsertHouses(nil); err == nil {
		t.Fatal("InsertHouses")
	}
	if _, ok := (sessionbridge.Players{B: b}).Connect(); ok {
		t.Fatal("índice")
	}
}
