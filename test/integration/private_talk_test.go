package integration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
)

// A fala privada e o canal particular pelo laço (fix 001): o realm não
// ligava o IdentifyPlayer, o GetCharacterID e o GetCharacterName dos
// canais, e a primeira mensagem privada derrubava o servidor. A Amy, o Bob
// e a Amanda entram; o Zed existe mas fica fora. A Amy fala com o Zed
// (fora do jogo), com o Bob e com "Am~" (ela mesma e a Amanda), abre o
// canal dela e convida o Zed e um nome que não existe.
func TestGameLoopPrivateTalk(t *testing.T) {
	t.Parallel()
	root := copyWorld(t)
	if err := os.WriteFile(filepath.Join(root, "dat", "monster.db"), []byte("0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 7, 8, 57, 0, 0, synthZone)
	l := newLoop(t, root, start)
	for _, n := range []string{"Amanda Synth", "Zed Synth"} {
		if _, err := l.st.CreateCharacter(account.Character{Account: 111111, Name: n, World: "Synthetica", Sex: account.Female}); err != nil {
			t.Fatal(err)
		}
	}
	r := l.r
	cmd := r.Commands()
	a, b, m := newConn(r), newConn(r), newConn(r)
	l.net.players = append(l.net.players, a, b, m)
	var (
		amy   uint32
		done  = map[int]bool{}
		fails []string
	)
	fail := func(format string, args ...any) { fails = append(fails, fmt.Sprintf(format, args...)) }
	call := func(name string, err error) {
		if err != nil {
			fail("%s: %v", name, err)
		}
	}
	l.each = func() {
		sec := int(l.clock.now().Sub(start) / time.Second)
		step := func(at int, f func()) {
			if sec >= at && !done[at] {
				done[at] = true
				f()
			}
		}
		step(5, func() {
			amy = l.login(t, "Amy Synth", a)
			l.login(t, "Bob Synth", b)
			l.login(t, "Amanda Synth", m)
		})
		// T1: o Zed existe, mas está fora do jogo
		step(7, func() { call("CTalk Zed", cmd.CTalk(a, pkt(byte(4), "Zed Synth", "oi zed"))) })
		// T2: o Bob está no jogo
		step(9, func() { call("CTalk Bob", cmd.CTalk(a, pkt(byte(4), "Bob Synth", "oi bob"))) })
		// T3: "Am~" serve para a Amy e para a Amanda
		step(11, func() { call("CTalk Am~", cmd.CTalk(a, pkt(byte(4), "Am~", "oi"))) })
		// o canal particular é da conta premium
		step(13, func() {
			playerByID(r, amy).Rights[0] |= 1 // PREMIUM_ACCOUNT
			call("COpenChannel", cmd.COpenChannel(a))
		})
		// T4: convidar o Zed, fora do jogo; T5: um nome que não existe
		step(15, func() { call("CInviteToChannel Zed", cmd.CInviteToChannel(a, pkt("Zed Synth"))) })
		step(17, func() { call("CInviteToChannel Nobody", cmd.CInviteToChannel(a, pkt("Nobody Synth"))) })
		step(19, func() { call("CExcludeFromChannel Zed", cmd.CExcludeFromChannel(a, pkt("Zed Synth"))) })
	}
	l.run(t)
	if len(fails) != 0 {
		t.Fatal(strings.Join(fails, "\n"))
	}
	if amy == 0 || !done[19] {
		t.Fatal("o roteiro não chegou ao fim")
	}
	msgs := textsOf(a)
	for _, want := range []string{
		"A player with this name is not online.",  // T1
		"Message sent to Bob Synth.",              // T2
		"Playername is ambiguous.",                // T3
		"Zed Synth has been invited.",             // T4
		"A player with this name does not exist.", // T5
	} {
		if !strings.Contains(msgs, want) {
			t.Errorf("a Amy não recebeu %q:\n%s", want, msgs)
		}
	}
	if !sent(b, 0xaa, "oi bob") {
		t.Errorf("a fala não chegou ao Bob (%s)", kindsOf(b))
	}
	if sent(m, 0xaa, "oi") {
		t.Errorf("a fala ambígua chegou à Amanda")
	}
}
