package integration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/realm"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// pathTo é o CGoPath de (x, y) até (tx, ty): primeiro no eixo x, depois
// no y (1: leste, 5: oeste, 7: sul, 3: norte).
func pathTo(x, y, tx, ty int32) *stream.ReadBuffer {
	var dirs []any
	for ; x != tx; x += sign(tx - x) {
		dirs = append(dirs, map[int32]byte{1: 1, -1: 5}[sign(tx-x)])
	}
	for ; y != ty; y += sign(ty - y) {
		dirs = append(dirs, map[int32]byte{1: 7, -1: 3}[sign(ty-y)])
	}
	return pkt(append([]any{byte(len(dirs))}, dirs...)...)
}

func sign(v int32) int32 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// objectOfType é o primeiro objeto do tipo no campo (andar 7).
func objectOfType(r *realm.Realm, x, y, typ int32) world.Object {
	for o := r.Store.FirstObject(x, y, 7); o != world.None; o = r.Store.Next(o) {
		if r.Store.Type(o).ID() == typ {
			return o
		}
	}
	return world.None
}

// containsType diz se o container tem um objeto do tipo.
func containsType(r *realm.Realm, con world.Object, typ int32) bool {
	for o := r.Store.FirstInContainer(con); o != world.None; o = r.Store.Next(o) {
		if r.Store.Type(o).ID() == typ {
			return true
		}
	}
	return false
}

// As casas, o depot e as cartas (R7c): a Amy pisa em frente ao depot e
// ele abre; o Bob escreve uma carta para ela e a joga na caixa de correio,
// e a carta chega carimbada ao depot aberto. A Amy sai de cima e o depot é
// gravado. Depois ela, dona da casa sintética, entra, abre a lista de
// subdonos pela magia e põe o Bob; ele entra, ela o tira da lista, e ele é
// expulso para a saída da casa.
func TestGameLoopHouses(t *testing.T) {
	t.Parallel()
	root := copyWorld(t)
	if err := os.WriteFile(filepath.Join(root, "dat", "monster.db"), []byte("0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 7, 8, 57, 0, 0, synthZone)
	l := newLoop(t, root, start)
	r := l.r
	cmd := r.Commands()
	a, b := newConn(r), newConn(r)
	l.net.players = append(l.net.players, a, b)
	const (
		depotX, depotY     = 32024, 32018
		mailboxX, mailboxY = 32018, 32018
		letterX, letterY   = 32018, 32019
		tLetter            = 117
		tLetterStamped     = 118
	)
	var (
		amy, bob       uint32
		done           = map[int]bool{}
		fails          []string
		mailInDepot    bool
		depotSaved     bool
		lockerEmptied  bool
		amyInHouse     bool
		bobInHouse     bool
		bobKickedTo    world.Point
		subownersShown bool
	)
	fail := func(format string, args ...any) { fails = append(fails, fmt.Sprintf(format, args...)) }
	call := func(name string, err error) {
		if err != nil {
			fail("%s: %v", name, err)
		}
	}
	pos := func(id uint32) world.Point { return r.Registry.Get(id).Position }
	locker := func() world.Object { return objectOfType(r, depotX, depotY, 112) }
	l.each = func() {
		sec := int(l.clock.now().Sub(start) / time.Second)
		step := func(at int, f func()) {
			if sec >= at && !done[at] {
				done[at] = true
				f()
			}
		}
		step(5, func() {
			amy, bob = l.login(t, "Amy Synth", a), l.login(t, "Bob Synth", b)
			h := r.Houses.House(1)
			h.OwnerID, h.OwnerName = amy, "Amy Synth"
		})
		// a Amy até o campo em frente ao depot; o Bob até o lado da carta
		step(6, func() {
			p := pos(amy)
			call("CGoPath Amy", cmd.CGoPath(a, pathTo(p.X, p.Y, depotX, depotY+1)))
			q := pos(bob)
			call("CGoPath Bob", cmd.CGoPath(b, pathTo(q.X, q.Y, letterX+1, letterY)))
		})
		// o Bob escreve o endereço e joga a carta na caixa de correio
		step(20, func() {
			letter := objectOfType(r, letterX, letterY, tLetter)
			call("CEditText", cmd.CEditText(b, pkt(uint32(letter), "Amy Synth\nSynthtown")))
		})
		step(22, func() {
			call("CMoveObject letter", cmd.CMoveObject(b, pkt(uint16(letterX), uint16(letterY), byte(7), uint16(tLetter),
				byte(1), uint16(mailboxX), uint16(mailboxY), byte(7), byte(1))))
		})
		step(25, func() {
			mailInDepot = containsType(r, locker(), tLetterStamped)
			// a Amy sai de cima: o depot é gravado e o baú esvaziado
			call("CGoDirection", cmd.CGoDirection(a, 0, 1))
		})
		step(30, func() {
			depotSaved = len(playerByID(r, amy).Data.Depots[0]) > 0
			lockerEmptied = r.Store.FirstInContainer(locker()) == world.None
			// a Amy até o centro da casa; o Bob até a porta de fora, ao norte
			p := pos(amy)
			call("CGoPath Amy casa", cmd.CGoPath(a, pathTo(p.X, p.Y, 32031, 32031)))
			q := pos(bob)
			call("CGoPath Bob casa", cmd.CGoPath(b, pathTo(q.X, q.Y, 32031, 32029)))
		})
		step(80, func() {
			p := pos(amy)
			amyInHouse = r.Store.HouseID(p.X, p.Y, p.Z) == 1
			call("CTalk aleta som", cmd.CTalk(a, pkt(byte(1), "aleta som")))
		})
		step(83, func() {
			subownersShown = sent(a, 0x97, "# Subowners of Synthetic Cottage")
			call("CEditList", cmd.CEditList(a, pkt(byte(2), uint32(1), "Bob Synth")))
		})
		step(85, func() { call("CGoDirection Bob", cmd.CGoDirection(b, 0, 1)) })
		step(90, func() {
			p := pos(bob)
			bobInHouse = r.Store.HouseID(p.X, p.Y, p.Z) == 1
			call("CEditList vazia", cmd.CEditList(a, pkt(byte(2), uint32(1), "")))
		})
		step(92, func() { bobKickedTo = pos(bob) })
	}
	l.run(t)
	if len(fails) != 0 {
		t.Fatal(strings.Join(fails, "\n"))
	}
	if !done[92] {
		t.Fatal("o roteiro não chegou ao fim")
	}
	// o baú vazio que o SendMails do login põe num depot nunca gravado
	if !sent(a, 0xb4, "Your depot contains 1 item.") {
		t.Fatalf("o depot não abriu (%s)\n%s", kindsOf(a), textsOf(a))
	}
	if !mailInDepot || !sent(a, 0xb4, "New mail has arrived.") {
		t.Fatalf("a carta no depot %v (%s)\n%s", mailInDepot, kindsOf(a), textsOf(a))
	}
	if !depotSaved || !lockerEmptied {
		t.Fatalf("o depot gravado %v, o armário esvaziado %v", depotSaved, lockerEmptied)
	}
	if !amyInHouse || !subownersShown {
		t.Fatalf("a Amy na casa %v, a lista de subdonos %v (%s)\n%s", amyInHouse, subownersShown, kindsOf(a), textsOf(a))
	}
	if !bobInHouse {
		t.Fatalf("o Bob, subdono, não entrou na casa:\n%s", textsOf(b))
	}
	if bobKickedTo != (world.Point{X: 32031, Y: 32034, Z: 7}) {
		t.Fatalf("o Bob não foi para a saída: %+v", bobKickedTo)
	}
	// o game.log guarda a carta e o depot
	s := l.out.String()
	for _, want := range []string{"Post an Amy Synth in Synthtown.", "Post an Amy Synth in Synthtown versandt.",
		"Speichere Depot 0 von Amy Synth"} {
		if !strings.Contains(s, want) {
			t.Fatalf("o game.log não tem %q:\n%s", want, s)
		}
	}
	for _, e := range l.errorLog(t) {
		if !strings.Contains(e, "LogoutOrder: Unbekannte Startkoordinate") {
			t.Fatalf("erro: %q", e)
		}
	}
	if len(l.c.errors()) != 0 || len(l.qenv.errs) != 0 {
		t.Fatalf("erros: %v %v", l.c.errors(), l.qenv.errs)
	}
}
