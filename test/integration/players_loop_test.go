package integration

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/realm"
)

// login faz o que o login da comunicação faz com o slot (o
// PerformRegistration): o slot do personagem no pool, preenchido com o
// que o QueryManager devolve, e solto; depois o new TPlayer da conexão.
func (l *loopRun) login(t *testing.T, name string, conn *fakeConn) uint32 {
	t.Helper()
	ch, err := l.st.CharacterByName(name)
	if err != nil {
		t.Fatal(err)
	}
	pool := l.r.PlayerPool
	d := pool.Assign(ch.ID, true)
	if d == nil {
		t.Fatalf("sem slot para %s", name)
	}
	d.Sex, d.AccountID, d.Name = int32(ch.Sex), ch.Account, ch.Name
	conn.id = ch.ID
	pool.IncreaseSticky(d)
	pool.Release(d)
	if _, ok := l.r.NewPlayer(conn, ch.ID); !ok {
		t.Fatalf("%s não entrou", name)
	}
	return ch.ID
}

// O jogador no laço (R7a): a Amy entra pela primeira vez, fora do templo e
// ao lado do ninho dos ratos. Ela recebe o começo do jogo; os ratos
// acordam com ela, falam e a atacam até a morte. O corpo fica com o texto
// de quem a matou, a morte vai ao QueryManager e o .usr é gravado.
func TestGameLoopPlayer(t *testing.T) {
	t.Parallel()
	root := copyWorld(t)
	if err := os.WriteFile(filepath.Join(root, "dat", "monster.db"), []byte("2 32028 32020 7 3 2 60\n0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// a Amy nasce fora do templo (a zona de proteção), ao lado do ninho
	editSector(t, filepath.Join(root, "dat", "map.dat"), "NewbieStart = [32020,32020,7]", "NewbieStart = [32026,32020,7]")
	l := newLoop(t, root, time.Date(2026, 12, 7, 8, 57, 0, 0, synthZone))
	r := l.r
	conn := newConn(r)
	var (
		amy                  uint32
		minHP, deathRound    int32
		dx, dy               int32
		ratOut               string
		corpseText           string
		bodyBeforeDeath      bool
		ratsAwake, ratsTalks bool
	)
	minHP = 1 << 30
	l.each = func() {
		if amy == 0 && l.clock.now().Second() >= 5 {
			amy = l.login(t, "Amy Synth", conn)
			// o inventário do personagem novo (a arma na mão direita)
			bodyBeforeDeath = inBody(r, amy, 107) && inBody(r, amy, 108)
			return
		}
		if amy == 0 || corpseText != "" {
			return
		}
		c := r.Registry.Get(amy)
		if c == nil {
			// o destrutor deixou o corpo onde ela morreu
			for o := r.Store.FirstObject(dx, dy, 7); o != 0; o = r.Store.Next(o) {
				if r.Store.Type(o).ID() == 130 {
					corpseText, _ = r.Strings.Get(r.Store.Attribute(o, item.InstanceTextString))
				}
			}
			return
		}
		minHP = min(minHP, c.Skills.Skills[skill.NrHitpoints].Get())
		for _, np := range r.Nonplayers.List {
			rc := np.Creature
			if rc.Name != "a rat" {
				continue
			}
			ratsAwake = ratsAwake || rc.LockToDo
			// o MovePossible do monstro: no raio do ninho, nunca no templo
			if rc.Position.X < 32025 || rc.Position.X > 32031 || rc.Position.Y < 32017 || rc.Position.Y > 32023 ||
				r.Store.IsProtectionZone(rc.Position.X, rc.Position.Y, 7) {
				ratOut = fmt.Sprintf("rodada %d: rato em [%d,%d]", r.Round, rc.Position.X, rc.Position.Y)
			}
		}
		if c.IsDead && deathRound == 0 {
			deathRound, dx, dy = int32(r.Round), c.Position.X, c.Position.Y
		}
	}
	l.run(t)
	if amy == 0 {
		t.Fatal("a Amy não entrou")
	}
	if !bodyBeforeDeath {
		t.Fatal("o personagem novo entrou sem o inventário inicial")
	}
	// o começo do jogo (0x0a com o ID), os direitos não vão (ela não tem),
	// a tela (0x64), a luz (0x82), os dados (0xa0) e as habilidades (0xa1)
	got := map[byte]bool{}
	for _, p := range conn.packets {
		got[p[0]] = true
	}
	for _, k := range []byte{0x0a, 0x64, 0x82, 0xa0, 0xa1, 0x78, 0x6a, 0x6d} {
		if !got[k] {
			t.Fatalf("a conexão não recebeu o pacote 0x%02x (%v)", k, kindsOf(conn))
		}
	}
	// a tela (0x64) traz a própria Amy: a janela é centrada nela
	// (a janela deslocada deixava o cliente sem o personagem e ele quebrava)
	for _, p := range conn.packets {
		if p[0] == 0x64 {
			id := []byte{byte(amy), byte(amy >> 8), byte(amy >> 16), byte(amy >> 24)}
			if !bytes.Contains(p[1:], id) {
				t.Fatalf("a tela não traz a Amy (%d): % x", amy, p)
			}
			break
		}
	}
	if p := conn.packets[0]; p[0] != 0x0a || uint32(p[1])|uint32(p[2])<<8|uint32(p[3])<<16|uint32(p[4])<<24 != amy {
		t.Fatalf("o primeiro pacote não é o começo do jogo da Amy: % x", p)
	}
	s := l.out.String()
	if !ratsAwake || !strings.Contains(s, `a rat: "Meep!"`) {
		t.Fatalf("os ratos não acordaram nem falaram:\n%s", s)
	}
	if ratsTalks = strings.Count(s, "Meep!") > 0; !ratsTalks || minHP >= 150 || deathRound == 0 {
		t.Fatalf("o combate: vida mínima %d, morte na rodada %d", minHP, deathRound)
	}
	if ratOut != "" {
		t.Fatal(ratOut)
	}
	// determinística: a semente do rand vem da hora falsa
	if deathRound != 40 {
		t.Fatalf("morte na rodada %d (era a 40)", deathRound)
	}
	if corpseText != "You recognize Amy Synth. He was killed by a rat" {
		t.Fatalf("o corpo: %q", corpseText)
	}
	if !strings.Contains(s, "Spieler Amy Synth ist gestorben.") {
		t.Fatalf("a morte não foi ao game.log:\n%s", s)
	}
	if !strings.Contains(strings.Join(l.net.log, ","), "Die") {
		t.Fatalf("a conexão não soube da morte: %v", l.net.log)
	}
	// a morte no QueryManager e o .usr gravado
	ds, err := l.st.Deaths(amy)
	if err != nil || len(ds) != 1 || ds[0].KillerName != "a rat" || ds[0].Level != 1 {
		t.Fatalf("mortes no banco: %+v %v", ds, err)
	}
	usr := filepath.Join(r.Path(r.Config.UserPath), fmt.Sprintf("%02d", amy%100), fmt.Sprintf("%d.usr", amy))
	if b, err := os.ReadFile(usr); err != nil || !strings.Contains(string(b), "Amy Synth") {
		t.Fatalf("o .usr: %v", err)
	}
	// o único erro é a cidade do templo sintético, que a tabela do
	// LogoutOrder não conhece (o original manda "Unknown")
	want := "LogoutOrder: Unbekannte Startkoordinate [32026,32020,7] bei Spieler Amy Synth."
	if e := l.errorLog(t); len(e) != 1 || !strings.HasSuffix(e[0], want) || len(l.c.errors()) != 0 || len(l.qenv.errs) != 0 {
		t.Fatalf("erros: %q %v %v", e, l.c.errors(), l.qenv.errs)
	}
}

func kindsOf(c *fakeConn) string {
	var ks []string
	for _, p := range c.packets {
		ks = append(ks, fmt.Sprintf("%02x", p[0]))
	}
	return strings.Join(ks, " ")
}

// inBody diz se um objeto do tipo está em alguma posição do corpo do
// jogador (os containers das posições, dentro do objeto da criatura).
func inBody(r *realm.Realm, id uint32, typ int32) bool {
	c := r.Registry.Get(id)
	for slot := r.Store.FirstInContainer(c.Object); slot != 0; slot = r.Store.Next(slot) {
		for o := r.Store.FirstInContainer(slot); o != 0; o = r.Store.Next(o) {
			if r.Store.Type(o).ID() == typ {
				return true
			}
		}
	}
	return false
}

// fakeConn é a conexão de um jogador como o sending.c a vê (o Viewer): os
// pacotes, a janela de 18x14 em volta do jogador e as criaturas que o
// cliente conhece (o TConnection da rede é a R8).
type fakeConn struct {
	fakeSink
	r     *realm.Realm
	id    uint32
	known map[uint32]bool
	state int32 // o TConnection::State (3: LOGIN)
}

func newConn(r *realm.Realm) *fakeConn { return &fakeConn{r: r, known: map[uint32]bool{}, state: 3} }

func (c *fakeConn) Position() (x, y, z int32) {
	if cr := c.r.Registry.Get(c.id); cr != nil {
		return cr.Position.X, cr.Position.Y, cr.Position.Z
	}
	return 0, 0, 0
}
func (c *fakeConn) ViewOrigin() (dx, dy int32) { return 8, 6 }
func (c *fakeConn) ViewSize() (w, h int32)     { return 18, 14 }
func (c *fakeConn) KnownCreature(id uint32, update bool) int32 {
	if c.known[id] {
		return 1
	}
	return 0
}
func (c *fakeConn) NewKnownCreature(id uint32) uint32 { c.known[id] = true; return 0 }
func (c *fakeConn) IsVisible(x, y, z int32) bool {
	px, py, pz := c.Position()
	return z == pz && x >= px-8 && x <= px+9 && y >= py-6 && y <= py+7
}

// Begin é o BeginSendData: só com a conexão no jogo (de GAME a LOGOUT; em
// LOGIN, ainda não).
func (c *fakeConn) Begin() bool {
	if c.state < 4 || c.state > 6 {
		return false
	}
	return c.fakeSink.Begin()
}
