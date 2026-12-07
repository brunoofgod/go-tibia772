package integration

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/realm"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// pkt monta o corpo de um pacote do cliente (depois do byte do comando):
// byte, uint16 e uint32 em little-endian e string com o tamanho antes.
func pkt(vs ...any) *stream.ReadBuffer {
	var b bytes.Buffer
	for _, v := range vs {
		switch v := v.(type) {
		case byte:
			b.WriteByte(v)
		case uint16:
			binary.Write(&b, binary.LittleEndian, v)
		case uint32:
			binary.Write(&b, binary.LittleEndian, v)
		case string:
			binary.Write(&b, binary.LittleEndian, uint16(len(v)))
			b.WriteString(v)
		default:
			panic(fmt.Sprintf("pkt: %T", v))
		}
	}
	return stream.NewReadBuffer(b.Bytes())
}

// sent diz se a conexão recebeu um pacote do tipo com o texto.
func sent(c *fakeConn, kind byte, text string) bool {
	for _, p := range c.packets {
		if p[0] == kind && bytes.Contains(p, []byte(text)) {
			return true
		}
	}
	return false
}

// playerByID é o TPlayer online com o ID.
func playerByID(r *realm.Realm, id uint32) *player.Player {
	for _, p := range r.PlayerList {
		if p != nil && p.ID == id {
			return p
		}
	}
	return nil
}

// Os comandos do cliente (R7b): a Amy e o Bob entram no templo; a Amy anda
// até o guia, fala com ele, lança uma magia que não conhece e depois uma
// que aprendeu, abre a bolsa, come a ração, larga a arma no chão e olha
// para ela, pede os canais e entra no de ajuda, convida o Bob para a
// party, e ele aceita e sai do jogo. Os comandos vão pelo decode.Commands
// do realm, como a rede da R8 vai chamá-los.
func TestGameLoopCommands(t *testing.T) {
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
	var (
		amy, bob     uint32
		done         = map[int]bool{}
		fails        []string
		x0, y0       int32
		hpBefore     int32
		manaBefore   int32
		lookedAtClub bool
		hp, mana     int32
		fed          int32
		rationLeft   bool
		partyLeader  uint32
		inHelp       bool
		bobState     int32
	)
	fail := func(format string, args ...any) { fails = append(fails, fmt.Sprintf(format, args...)) }
	call := func(name string, err error) {
		if err != nil {
			fail("%s: %v", name, err)
		}
	}
	amyC := func() *creature.Creature { return r.Registry.Get(amy) }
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
			c := amyC()
			x0, y0 = c.Position.X, c.Position.Y
			if !carries(r, amy, 111) {
				fail("a Amy entrou sem a ração")
			}
		})
		// três passos para o sul, até o guia
		step(7, func() { call("CGoPath", cmd.CGoPath(a, pkt(byte(3), byte(7), byte(7), byte(7)))) })
		step(14, func() {
			if c := amyC(); c.Position.X != x0 || c.Position.Y != y0+3 {
				fail("a Amy não andou: [%d,%d], de [%d,%d]", c.Position.X, c.Position.Y, x0, y0)
			}
			call("CRotate", cmd.CRotate(a, 3))
			call("CTalk hi", cmd.CTalk(a, pkt(byte(1), "hi")))
		})
		// a magia que ela não conhece
		step(17, func() { call("CTalk exura", cmd.CTalk(a, pkt(byte(1), "exura"))) })
		// e a que aprendeu, ferida, no nível 9 e com mana
		step(19, func() {
			c := amyC()
			playerByID(r, amy).LearnSpell(1)
			c.Skills.Skills[skill.NrLevel].Act = 9
			c.Skills.Skills[skill.NrMana].Max, c.Skills.Skills[skill.NrMana].Act = 100, 100
			c.Skills.Skills[skill.NrHitpoints].Act = 50
			hpBefore, manaBefore = 50, 100
			call("CTalk exura 2", cmd.CTalk(a, pkt(byte(1), "exura")))
		})
		// a bolsa (posição 3) na janela 0, e a ração, o primeiro objeto dela
		step(23, func() {
			call("CUseObject bag", cmd.CUseObject(a, pkt(uint16(0xffff), uint16(3), byte(0), uint16(138), byte(0), byte(0))))
		})
		step(25, func() {
			call("CUseObject ration", cmd.CUseObject(a, pkt(uint16(0xffff), uint16(0x40), byte(0), uint16(111), byte(0), byte(0))))
		})
		// a arma da mão direita (posição 5) para o chão a leste
		step(27, func() {
			c := amyC()
			call("CMoveObject", cmd.CMoveObject(a, pkt(uint16(0xffff), uint16(5), byte(0), uint16(107), byte(0),
				uint16(c.Position.X+1), uint16(c.Position.Y), byte(7), byte(1))))
		})
		step(30, func() {
			c := amyC()
			lookedAtClub = l.has(c.Position.X+1, c.Position.Y, 107)
			call("CLookAtPoint", cmd.CLookAtPoint(a, pkt(uint16(c.Position.X+1), uint16(c.Position.Y), byte(7))))
			cmd.CGetChannels(a)
			call("CJoinChannel", cmd.CJoinChannel(a, pkt(uint16(7))))
			inHelp = cmd.Chat.ChannelSubscribed(7, amy)
		})
		// o Bob, no nível 1, não pode gritar
		step(35, func() { call("CTalk yell", cmd.CTalk(b, pkt(byte(3), "hey"))) })
		step(32, func() { call("CInviteToParty", cmd.CInviteToParty(a, pkt(bob))) })
		step(34, func() { call("CJoinParty", cmd.CJoinParty(b, pkt(amy))) })
		step(36, func() {
			c := amyC()
			hp, mana = c.Skills.Skills[skill.NrHitpoints].Get(), c.Skills.Skills[skill.NrMana].Get()
			fed, rationLeft = c.Skills.Skills[skill.NrFed].TimerValue(), carries(r, amy, 111)
			partyLeader = playerByID(r, bob).PartyLeaderOf(false)
			cmd.CQuitGame(b)
			bobState = b.state
		})
	}
	l.run(t)
	if len(fails) != 0 {
		t.Fatal(strings.Join(fails, "\n"))
	}
	if amy == 0 || !done[36] {
		t.Fatal("o roteiro não chegou ao fim")
	}
	// o guia responde à saudação
	if !sent(a, 0xaa, "Hello, Amy Synth.") {
		t.Fatalf("o guia não respondeu (%s)", kindsOf(a))
	}
	// a magia sem conhecer e a cura
	if !sent(a, 0xb4, "You must learn this spell first.") {
		t.Fatalf("a magia desconhecida passou (%s)", kindsOf(a))
	}
	if hp <= hpBefore || mana != manaBefore-25 {
		t.Fatalf("a cura: vida %d (era %d), mana %d (era %d)", hp, hpBefore, mana, manaBefore)
	}
	// a bolsa aberta, a ração comida e a arma no chão, vista
	if !sent(a, 0x6e, "bag") {
		t.Fatalf("a bolsa não abriu (%s)\n%s", kindsOf(a), textsOf(a))
	}
	if fed <= 0 || rationLeft {
		t.Fatalf("a ração: fed %d, ainda na bolsa %v; %s", fed, rationLeft, textsOf(a))
	}
	if !lookedAtClub || !sent(a, 0xb4, "You see training club") {
		t.Fatalf("a arma no chão %v, a mensagem do olhar (%s)", lookedAtClub, kindsOf(a))
	}
	// os canais e o de ajuda aberto
	if !sent(a, 0xab, "Help") || !sent(a, 0xac, "Help") || !inHelp {
		t.Fatalf("os canais (%s)", kindsOf(a))
	}
	// a party: o Bob entrou na da Amy e saiu do jogo
	if !sent(b, 0xb4, "Amy Synth invites you to") {
		t.Fatalf("o convite não chegou ao Bob (%s)", kindsOf(b))
	}
	if !sent(a, 0xb4, "Bob Synth has joined the party") {
		t.Fatalf("a Amy não soube do Bob (%s)", kindsOf(a))
	}
	if partyLeader != amy {
		t.Fatalf("o líder da party do Bob: %d", partyLeader)
	}
	if !sent(b, 0xb4, "You may not yell as long as you are on level 1.") {
		t.Fatalf("o grito do Bob no nível 1 (%s)", kindsOf(b))
	}
	if bobState != 6 {
		t.Fatalf("o Bob não saiu: estado %d", bobState)
	}
	// só os erros esperados: a cidade do templo sintético no LogoutOrder
	for _, e := range l.errorLog(t) {
		if !strings.Contains(e, "LogoutOrder: Unbekannte Startkoordinate") {
			t.Fatalf("erro: %q", e)
		}
	}
	if len(l.c.errors()) != 0 || len(l.qenv.errs) != 0 {
		t.Fatalf("erros: %v %v", l.c.errors(), l.qenv.errs)
	}
}

// textsOf são as mensagens (0xb4) que a conexão recebeu.
func textsOf(c *fakeConn) string {
	var ts []string
	for _, p := range c.packets {
		if p[0] == 0xb4 && len(p) > 4 {
			ts = append(ts, string(p[4:]))
		}
	}
	return strings.Join(ts, "\n")
}

// carries diz se o jogador leva um objeto do tipo em qualquer lugar do
// corpo, dentro dos containers também.
func carries(r *realm.Realm, id uint32, typ int32) bool {
	var in func(con world.Object) bool
	in = func(con world.Object) bool {
		for o := r.Store.FirstInContainer(con); o != world.None; o = r.Store.Next(o) {
			if r.Store.Type(o).ID() == typ || r.Store.Type(o).HasFlag(item.FlagContainer) && in(o) {
				return true
			}
		}
		return false
	}
	return in(r.Registry.Get(id).Object)
}
