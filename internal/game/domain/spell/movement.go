package spell

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// As magias de mover (magic.c): o teleporte dos administradores (para
// cima, para baixo, a velocidade, as coordenadas e as marcas), ir até um
// jogador e trazê-lo, a corda e a escalada.

// MoveEnv é o que as magias de mover pedem: os campos, o mapa (info.c,
// map.c), mover (operate.c), achar um jogador (crplayer.c), o virtual
// MovePossible, as mensagens e os efeitos (sending.c, operate.c) e o log.
type MoveEnv interface {
	FieldEnv
	SearchFreeField(x, y, z *int32, maxDist int32, houseID uint16, jump bool) bool
	Move(cr uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result
	// IdentifyPlayer: 0 (achou), -1 (nenhum), -2 (mais de um).
	IdentifyPlayer(name string, exact, ignoreGM bool) (int32, *creature.Creature)
	MarkPosition(name string) (x, y, z int32, ok bool) // GetMarkPosition
	MovePossible(c *creature.Creature, x, y, z int32, execute, jump bool) bool
	SendMessage(c *creature.Creature, mode int32, text string)
	AnnounceChangedCreature(id uint32, kind int32)
	ObjectEffect(obj world.Object, effect int32) // GraphicalEffect(Object, int)
	Log(name, text string)
}

const (
	rightMarks          = 51 // teleporta para uma marca
	rightUpDown         = 52 // teleporta um andar acima ou abaixo
	rightCoordinates    = 53 // teleporta para coordenadas
	rightClimbing       = 54
	rightSpeed          = 56 // muda a própria velocidade
	rightGotoPlayer     = 50 // vai até um jogador
	rightBringPlayer    = 58 // traz um jogador
	rightIgnoreGM       = 14 // acha também os administradores escondidos
	effectTeleport      = 11
	effectPoff          = 3
	effectSpeed         = 13
	announceOutfitSpeed = 4 // AnnounceChangedCreature: a velocidade
	messageFailure      = 23
	anyHouse            = 0xffff // SearchFreeField: qualquer casa
	maxClimbFloor       = 14     // daqui para baixo não se desce
	speedFast           = 100
	speedFastest        = 200
)

// teleportFree leva o objeto do ator ao campo livre mais perto de x/y/z (a
// até 1 campo; senão NOROOM), com o efeito no destino.
func (m *Magic) teleportFree(obj world.Object, x, y, z int32, house uint16, jump bool, env MoveEnv) result.Result {
	if !env.SearchFreeField(&x, &y, &z, 1, house, jump) {
		return result.NoRoom
	}
	return m.moveTo(obj, x, y, z, x, y, z, env)
}

// moveTo move obj para o campo x/y/z e mostra o efeito em ex/ey/ez.
func (m *Magic) moveTo(obj world.Object, x, y, z, ex, ey, ez int32, env MoveEnv) result.Result {
	if res := env.Move(0, obj, env.MapContainerAt(x, y, z), -1, false, world.None); res != result.NoError {
		return res
	}
	env.GraphicalEffect(ex, ey, ez, effectTeleport)
	return result.NoError
}

// scanTriple é o sscanf(s, "%d,%d,%d") (ou "[%d,%d,%d]") que dá 3: cada
// %d pula os espaços, aceita um sinal e ao menos um dígito, e satura no
// limite do int.
func scanTriple(s string, bracket bool) (v [3]int32, ok bool) {
	i := 0
	lit := func(c byte) bool {
		if i < len(s) && s[i] == c {
			i++
			return true
		}
		return false
	}
	num := func() (int32, bool) {
		for i < len(s) && (s[i] == ' ' || s[i] >= '\t' && s[i] <= '\r') {
			i++
		}
		neg := false
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			neg = s[i] == '-'
			i++
		}
		start := i
		var n int64
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			if n <= 1<<32 {
				n = n*10 + int64(s[i]-'0')
			}
			i++
		}
		if i == start {
			return 0, false
		}
		if neg {
			n = -n
		}
		return int32(max(min(n, 1<<31-1), -1<<31)), true
	}
	if bracket && !lit('[') {
		return v, false
	}
	for k := range v {
		if k > 0 && !lit(',') {
			return v, false
		}
		n, good := num()
		if !good {
			return v, false
		}
		v[k] = n
	}
	return v, true
}

// Teleport é o teleporte dos administradores (só jogadores): "up" e
// "down" (o direito 52), "fast", "fastest", "slow" e "normal" (a
// velocidade, o direito 56), coordenadas absolutas ou relativas (o
// direito 53) ou o nome de uma marca (o direito 51). Sem o direito, nada.
// origin: Teleport @0x08082150 (magic.c)
func (m *Magic) Teleport(actor *creature.Creature, param *string, env MoveEnv) result.Result {
	switch {
	case actor == nil:
		m.errorf("Teleport: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	case param == nil:
		m.errorf("Teleport: Param ist NULL.\n")
		return result.Error
	case actor.Type != creature.TypePlayer:
		m.errorf("Teleport: Zauberspruch kann nur von Spielern angewendet werden.\n")
		return result.Error
	}
	x, y, z := env.ObjectCoordinates(actor.Object)
	p := *param
	is := func(word string) bool { return text.CompareFold(p, word, -1) == 0 }
	speed := func(v int32) result.Result {
		if env.CheckRight(actor.ID, rightSpeed) {
			actor.Skills.Skills[skill.NrGoStrength].SetMDAct(v)
			env.AnnounceChangedCreature(actor.ID, announceOutfitSpeed)
			env.ObjectEffect(actor.Object, effectSpeed)
		}
		return result.NoError
	}
	switch {
	case is("up"), is("down"):
		if !env.CheckRight(actor.ID, rightUpDown) {
			return result.NoError
		}
		if is("up") {
			z--
		} else {
			z++
		}
		return m.teleportFree(actor.Object, x, y, z, anyHouse, true, env)
	case is("fast"):
		return speed(speedFast)
	case is("fastest"):
		return speed(speedFastest)
	case is("slow"), is("normal"):
		return speed(0)
	}
	v, ok := scanTriple(p, false)
	if !ok {
		v, ok = scanTriple(p, true)
	}
	if !ok {
		if !env.CheckRight(actor.ID, rightMarks) {
			return result.NoError
		}
		mx, my, mz, found := env.MarkPosition(p)
		if !found {
			env.SendMessage(actor, messageFailure, "There is no mark of this name.")
			return result.NoError
		}
		return m.teleportFree(actor.Object, mx, my, mz, m.Store.HouseID(mx, my, mz), true, env)
	}
	if !env.CheckRight(actor.ID, rightCoordinates) {
		return result.NoError
	}
	st, a := m.Store, actor.Position
	if v[0] <= 0 || v[1] <= 0 || v[2] <= 0 || !st.IsOnMap(v[0], v[1], v[2]) {
		// as relativas
		if !st.IsOnMap(v[0]+a.X, v[1]+a.Y, v[2]+a.Z) {
			env.SendMessage(actor, messageFailure, "Invalid coordinates.")
			return result.NoError
		}
		v[0], v[1], v[2] = v[0]+a.X, v[1]+a.Y, v[2]+a.Z
	}
	return m.teleportFree(actor.Object, v[0], v[1], v[2], anyHouse, true, env)
}

// identify acha o jogador de name para os administradores (PLAYERNOTONLINE,
// NAMEAMBIGUOUS, ou o erro de um código que não existe).
func (m *Magic) identify(fn string, actor *creature.Creature, name string, env MoveEnv) (*creature.Creature, result.Result) {
	code, p := env.IdentifyPlayer(name, false, !env.CheckRight(actor.ID, rightIgnoreGM))
	switch code {
	case 0:
		return p, result.NoError
	case -1:
		return nil, result.PlayerNotOnline
	case -2:
		return nil, result.NameAmbiguous
	}
	m.errorf("%s: Ung\xfcltiger R\xfcckgabewert von IdentifyPlayer.\n", fn)
	return nil, result.Error
}

// adminTarget confere o ator (só jogadores), o direito (sem ele, nada) e o
// nome (vazio, a mensagem), e acha o jogador.
func (m *Magic) adminTarget(fn string, actor *creature.Creature, name *string, right int32, env MoveEnv) (*creature.Creature, result.Result) {
	if actor == nil {
		m.errorf("%s: Ung\xfcltige Kreatur \xfcbergeben.\n", fn)
		return nil, result.Error
	}
	if actor.Type != creature.TypePlayer {
		m.errorf("%s: Zauberspruch kann nur von Spielern angewendet werden.\n", fn)
		return nil, result.Error
	}
	if !env.CheckRight(actor.ID, right) {
		return nil, result.NoError
	}
	if name == nil || *name == "" {
		env.SendMessage(actor, messageFailure, "You must enter a name.")
		return nil, result.NoError
	}
	return m.identify(fn, actor, *name, env)
}

// TeleportToCreature leva o administrador até um jogador (o direito 50).
// QUIRK: sem campo livre fora de uma zona protegida, vai assim mesmo para
// onde o SearchFreeField deixou as coordenadas.
// origin: TeleportToCreature @0x08082760 (magic.c)
func (m *Magic) TeleportToCreature(actor *creature.Creature, name *string, env MoveEnv) result.Result {
	p, res := m.adminTarget("TeleportToCreature", actor, name, rightGotoPlayer, env)
	if p == nil {
		return res
	}
	if p == actor {
		env.ObjectEffect(actor.Object, effectTeleport)
		return result.NoError
	}
	env.ObjectEffect(actor.Object, effectPoff)
	x, y, z := p.Position.X, p.Position.Y, p.Position.Z
	house := m.Store.HouseID(x, y, z)
	if !env.SearchFreeField(&x, &y, &z, 1, house, true) && env.IsProtectionZone(x, y, z) {
		return result.NoRoom
	}
	if res := m.moveTo(actor.Object, x, y, z, x, y, z, env); res != result.NoError {
		return res
	}
	env.Log("banish", fmt.Sprintf("%s teleportiert sich zu %s.\n", actor.Name, p.Name))
	return result.NoError
}

// TeleportPlayerToMe traz um jogador para perto do administrador (o
// direito 58), sem pular.
// origin: TeleportPlayerToMe @0x08082a50 (magic.c)
func (m *Magic) TeleportPlayerToMe(actor *creature.Creature, name *string, env MoveEnv) result.Result {
	p, res := m.adminTarget("TeleportPlayerToMe", actor, name, rightBringPlayer, env)
	if p == nil {
		return res
	}
	env.ObjectEffect(p.Object, effectPoff)
	a := actor.Position
	return m.teleportFree(p.Object, a.X, a.Y, a.Z, m.Store.HouseID(a.X, a.Y, a.Z), false, env)
}

// MagicRope é a corda mágica: num buraco de corda (senão NOTACCESSIBLE),
// gasta a mana e sobe para o campo ao sul, um andar acima.
// origin: MagicRope @0x08082cd0 (magic.c)
func (m *Magic) MagicRope(actor *creature.Creature, mana, soul int32, env MoveEnv) result.Result {
	if actor == nil {
		m.errorf("MagicRope: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	x, y, z := env.ObjectCoordinates(actor.Object)
	if !m.Store.CoordinateFlag(x, y, z, item.FlagRopeSpot) {
		return result.NotAccessible
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	return m.moveTo(actor.Object, x, y+1, z-1, x, y, z, env)
}

// MagicClimbing sobe ("up": o campo de cima livre) ou desce ("down": o
// campo da frente sem chão) para o campo da frente, se a criatura pode ir
// para lá; senão NOTACCESSIBLE. Gasta a mana.
// origin: MagicClimbing(TCreature*, int, int, char*) @0x08082e50 (magic.c)
func (m *Magic) MagicClimbing(actor *creature.Creature, mana, soul int32, dir *string, env MoveEnv) result.Result {
	if actor == nil {
		m.errorf("MagicClimbing: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if dir == nil {
		m.errorf("MagicClimbing: Ung\xfcltige Richtung \xfcbergeben.\n")
		return result.Error
	}
	st := m.Store
	x, y, z := env.ObjectCoordinates(actor.Object)
	dx, dy := x, y
	switch actor.Direction {
	case 0:
		dy--
	case 1:
		dx++
	case 2:
		dy++
	case 3:
		dx--
	}
	nz := z
	if z > 0 && text.CompareFold(*dir, "up", -1) == 0 {
		if st.CoordinateFlag(x, y, z-1, item.FlagBank) || st.CoordinateFlag(x, y, z-1, item.FlagUnpass) ||
			!env.MovePossible(actor, dx, dy, z-1, true, true) {
			return result.NotAccessible
		}
		nz--
	}
	if z <= maxClimbFloor && text.CompareFold(*dir, "down", -1) == 0 {
		if st.CoordinateFlag(dx, dy, z, item.FlagBank) || st.CoordinateFlag(dx, dy, z, item.FlagUnpass) ||
			!env.MovePossible(actor, dx, dy, z+1, true, true) {
			return result.NotAccessible
		}
		nz++
	}
	if nz == z {
		return result.NotAccessible
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	return m.moveTo(actor.Object, dx, dy, nz, x, y, z, env)
}

// MagicClimbingCommand é a escalada dos administradores (o direito 54),
// sem mana.
// origin: MagicClimbing(TCreature*, char*) @0x08083190 (magic.c)
func (m *Magic) MagicClimbingCommand(actor *creature.Creature, dir *string, env MoveEnv) result.Result {
	switch {
	case actor == nil:
		m.errorf("MagicClimbing: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	case dir == nil:
		m.errorf("MagicClimbing: Ung\xfcltige Richtung \xfcbergeben.\n")
		return result.Error
	case actor.Type != creature.TypePlayer:
		m.errorf("MagicClimbing: Zauberspruch kann nur von Spielern angewendet werden.\n")
		return result.Error
	}
	if !env.CheckRight(actor.ID, rightClimbing) {
		return result.NoError
	}
	return m.MagicClimbing(actor, 0, 0, dir, env)
}
