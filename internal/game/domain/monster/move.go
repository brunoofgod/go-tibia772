package monster

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Andar e empurrar (crnonpl.c): onde o monstro pode pisar, as caixas e as
// criaturas que ele tira do caminho.

// MoveEnv é o mundo de MovePossible, KickBoxes e KickCreature.
type MoveEnv interface {
	Env
	Print(level int32, text string)
	IsProtectionZone(x, y, z int32) bool
	IsHouse(x, y, z int32) bool
	MonsterhomeInRange(home, x, y, z int32) bool
	CreatureByObject(obj world.Object) *creature.Creature // GetCreature(Object)
	CheckRight(id uint32, right int32) bool
	FirstObject(x, y, z int32) world.Object // GetFirstObject
	Next(obj world.Object) world.Object     // Object::getNextObject
	Exists(obj world.Object) bool
	ObjectCoordinates(obj world.Object) (x, y, z int32)
	CoordinateFlag(x, y, z int32, f item.Flag) bool
	MapContainer(x, y, z int32) world.Object
	Move(id uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result
	ObjectEffect(obj world.Object, effect int32) // GraphicalEffect(Object, int)
	AddDamageToCombatList(c *creature.Creature, attacker uint32, damage uint16)
	Death(c *creature.Creature) result.Result // o virtual Death
}

const (
	stateFlee       = 5 // fugindo
	maxKickRetries  = 100
	rightUnpushable = 74 // o direito 74: quem não é empurrado por monstros
	effectKick      = 4
	printLevelDebug = 3
)

// fleeing diz se o estado é 5 ou 6 (fugir ou atacado sem alvo).
func (m *Monster) fleeing() bool { return m.State == stateFlee || m.State == StatePanic }

func absI(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// MovePossible diz se o monstro pode pisar em [x, y, z]; com execute, tira
// do caminho as caixas e as criaturas que pode e confere de novo (um
// RESULT EXHAUSTED quando não dá, ou depois de 100 voltas). jump não é
// usado.
//
// Fora da fuga, só perto do ninho e a até Radius do início. Um monstro sem
// velocidade não anda (o erro). Nunca numa zona de proteção ou numa casa.
// Com execute, um invocado longe do mestre não pisa ao lado dele. O campo
// precisa de chão; uma criatura só fica no caminho se o monstro foge com
// alvo e empurra criaturas, e se ela não é inempurrável, um NPC, um
// jogador (de um invocado ou com o direito 74), invisível (para quem não vê
// invisíveis), o mestre ou o alvo (com execute, um jogador vira o fim do
// alvo). Um objeto UNPASS ou AVOID (menos os danos a que a raça é imune,
// ou qualquer dano para quem foge sem alvo) só é tirado por quem empurra
// caixas, e se não é UNMOVE.
//
// origin: TMonster::MovePossible @0x080bb070 (crnonpl.c)
func (m *Monster) MovePossible(x, y, z int32, execute, jump bool, env MoveEnv) (bool, result.Result) {
	c := m.Creature
	if z != c.Position.Z {
		env.Error(fmt.Sprintf("TMonster::MovePossible: Pr\xfcfung \xfcber Ebenen hinweg ([%d,%d,%d] -> [%d,%d,%d]).\n",
			c.Position.X, c.Position.Y, c.Position.Z, x, y, z))
		return false, result.NoError
	}
	if !m.fleeing() && !env.MonsterhomeInRange(m.Home, x, y, z) {
		return false, result.NoError
	}
	if !m.fleeing() && max(absI(x-c.Start.X), absI(y-c.Start.Y)) > c.Radius {
		return false, result.NoError
	}
	if c.Skills.Skills[skill.NrGoStrength].Act < 0 {
		env.Error(fmt.Sprintf("TMonster::MovePossible: Monster %s an [%d,%d,%d] darf sich nicht bewegen.\n",
			c.Name, c.Position.X, c.Position.Y, c.Position.Z))
		return false, result.NoError
	}
	if env.IsProtectionZone(x, y, z) || env.IsHouse(x, y, z) {
		return false, result.NoError
	}
	if execute && m.Master != 0 && !m.fleeing() {
		if mc := env.GetCreature(m.Master); mc != nil && mc.Position.Z == c.Position.Z &&
			absI(mc.Position.X-c.Position.X)+absI(mc.Position.Y-c.Position.Y) > 1 &&
			absI(mc.Position.X-x)+absI(mc.Position.Y-y) <= 1 {
			return false, result.NoError
		}
	}
	races := env.Races()
	rd := &races.Data[c.Race]
	for tries := 1; ; tries++ {
		if tries > maxKickRetries {
			env.Error(fmt.Sprintf("TMonster::MovePossible: Endlosschleife vermutet f\xfcr %s an [%d,%d,%d].\n", c.Name, x, y, z))
			return false, result.Exhausted
		}
		obj := env.FirstObject(x, y, z)
		if obj == world.None || !env.ObjectType(obj).HasFlag(item.FlagBank) {
			return false, result.NoError
		}
		kicked := false
		for ; obj != world.None; obj = env.Next(obj) {
			t := env.ObjectType(obj)
			if t.IsCreature() {
				if !m.fleeing() || m.Target == 0 || !rd.KickCreatures {
					return false, result.NoError
				}
				o := env.CreatureByObject(obj)
				if o == nil {
					env.Error("TMonster::MovePossible: Kann Hindernis-Kreatur nicht identifizieren.\n")
					return false, result.NoError
				}
				if races.Data[o.Race].Unpushable || o.Type == creature.TypeNPC {
					return false, result.NoError
				}
				if o.Type == creature.TypePlayer && (m.Master != 0 || env.CheckRight(o.ID, rightUnpushable)) {
					return false, result.NoError
				}
				if !rd.SeeInvisible && o.Outfit.ID == 0 && o.Outfit.ObjectType == 0 {
					return false, result.NoError
				}
				if o.ID == m.Master || o.ID == m.Target {
					return false, result.NoError
				}
				if !execute {
					continue
				}
				if o.Type == creature.TypePlayer {
					m.Target = 0
					return false, result.Exhausted
				}
				if !m.KickCreature(o, env) {
					return false, result.Exhausted
				}
				kicked = true
				break
			}
			if t.HasFlag(item.FlagUnpass) {
				if t.HasFlag(item.FlagUnmove) || !m.CanKickBoxes(env) {
					return false, result.NoError
				}
				if execute {
					m.KickBoxes(obj, env)
					kicked = true
					break
				}
			}
			if !t.HasFlag(item.FlagAvoid) {
				continue
			}
			damage := t.Attribute(item.AttrAvoidDamageTypes)
			if m.State == StatePanic && damage != 0 {
				continue
			}
			if rd.NoBurning && damage == damageFire || rd.NoPoison && damage == damagePoison ||
				rd.NoEnergy && damage == damageEnergy {
				continue
			}
			if t.HasFlag(item.FlagUnmove) || !m.CanKickBoxes(env) {
				return false, result.NoError
			}
			if execute {
				m.KickBoxes(obj, env)
				kicked = true
				break
			}
		}
		if !kicked {
			return true, result.NoError
		}
	}
}

// os tipos de dano de AVOIDDAMAGETYPES
const (
	damagePoison = 2
	damageFire   = 4
	damageEnergy = 8
)

// KickBoxes empurra o objeto para um campo vizinho com chão e sem UNPASS
// (norte, sul, oeste, leste; menos a linha ou a coluna do monstro); sem
// lugar, o objeto se quebra (o efeito 4 e Delete). Um RESULT é registrado
// com o tipo e as posições.
//
// QUIRK: só a coordenada do eixo é comparada com a do monstro (o campo do
// norte é pulado se o monstro está na mesma linha, em qualquer x).
//
// origin: TMonster::KickBoxes @0x080bb900 (crnonpl.c)
func (m *Monster) KickBoxes(obj world.Object, env MoveEnv) {
	if !env.Exists(obj) {
		env.Error("TMonster::KickBoxes: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	c := m.Creature
	ox, oy, oz := env.ObjectCoordinates(obj)
	free := func(x, y int32) bool {
		return env.CoordinateFlag(x, y, oz, item.FlagBank) && !env.CoordinateFlag(x, y, oz, item.FlagUnpass)
	}
	res := func() result.Result {
		for _, d := range [4][3]int32{{0, -1, 1}, {0, 1, 1}, {-1, 0, 0}, {1, 0, 0}} {
			x, y := ox+d[0], oy+d[1]
			if d[2] == 1 && y == c.Position.Y || d[2] == 0 && x == c.Position.X {
				continue
			}
			if free(x, y) {
				return env.Move(c.ID, obj, env.MapContainer(x, y, oz), -1, false, world.None)
			}
		}
		env.ObjectEffect(obj, effectKick)
		return env.Delete(obj, -1)
	}()
	if res != result.NoError {
		env.Error(fmt.Sprintf("TMonster::KickBoxes: Exception %d, Objekt %d.\n", res, env.ObjectType(obj).ID()))
		env.Error(fmt.Sprintf("# eigene Position: [%d,%d,%d] - Objektposition: [%d,%d,%d]\n",
			c.Position.X, c.Position.Y, c.Position.Z, ox, oy, oz))
	}
}

// KickCreature empurra o monstro o para um campo vizinho onde ele pode
// pisar e sem AVOID (norte, sul, oeste, leste; menos a linha ou a coluna
// do monstro que empurra) e diz se conseguiu. Sem lugar, ele morre (o
// efeito, o dano de toda a vida na lista de combate, a vida 0 e Death) e
// volta falso. Um RESULT é registrado com as posições e os objetos do
// campo de destino.
//
// QUIRK: o campo de destino do registro é [0,0] se o RESULT vem antes do
// Move, e o andar é o do monstro que empurra.
//
// origin: TMonster::KickCreature @0x080bbd20 (crnonpl.c)
func (m *Monster) KickCreature(o *creature.Creature, env MoveEnv) bool {
	if o == nil {
		env.Error("TMonster::KickCreature: \xdcbergebene Kreatur existiert nicht.\n")
		return false
	}
	if o.Type != creature.TypeMonster {
		env.Error("TMonster::KickCreature: Zu verschiebende Kreatur ist kein Monster.\n")
		return false
	}
	c := m.Creature
	env.Print(printLevelDebug, fmt.Sprintf("%s verschiebt %s.\n", c.Name, o.Name))
	var tx, ty int32
	cx, cy, cz := o.Position.X, o.Position.Y, o.Position.Z
	om := env.MonsterOf(o)
	moved, res := func() (bool, result.Result) {
		for _, d := range [4][3]int32{{0, -1, 1}, {0, 1, 1}, {-1, 0, 0}, {1, 0, 0}} {
			x, y := cx+d[0], cy+d[1]
			if d[2] == 1 && y == c.Position.Y || d[2] == 0 && x == c.Position.X {
				continue
			}
			ok, r := om.MovePossible(x, y, cz, true, false, env)
			if r != result.NoError {
				return false, r
			}
			if !ok || env.CoordinateFlag(x, y, cz, item.FlagAvoid) {
				continue
			}
			tx, ty = int32(uint16(x)), int32(uint16(y))
			return true, env.Move(c.ID, o.Object, env.MapContainer(x, y, cz), -1, false, world.None)
		}
		env.Print(printLevelDebug, "Kein Platz zum Verschieben => T\xf6ten.\n")
		env.ObjectEffect(o.Object, effectKick)
		hp := o.Skills.Skills[skill.NrHitpoints]
		env.AddDamageToCombatList(o, c.ID, uint16(hp.Get()))
		hp.Set(0)
		return false, env.Death(o)
	}()
	if res == result.NoError {
		return moved
	}
	env.Error(fmt.Sprintf("TMonster::KickCreature: Exception %d, Kreatur %s.\n", res, o.Name))
	env.Error(fmt.Sprintf("# eigene Position: [%d,%d,%d] - Hindernisposition: [%d,%d,%d]\n",
		c.Position.X, c.Position.Y, c.Position.Z, o.Position.X, o.Position.Y, o.Position.Z))
	env.Error(fmt.Sprintf("# Objekte auf Zielfeld [%d,%d,%d]:\n", tx, ty, c.Position.Z))
	for obj := env.FirstObject(tx, ty, c.Position.Z); obj != world.None; obj = env.Next(obj) {
		env.Error(fmt.Sprintf("# %d\n", env.ObjectType(obj).ID()))
	}
	return false
}
