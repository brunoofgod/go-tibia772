package spell

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Os campos mágicos (magic.c): criar um campo (fogo, veneno, energia,
// parede mágica, mato), as runas de campo (num alvo, em volta, em parede),
// e apagar e limpar um campo.

// FieldEnv é o que os campos pedem: as formas, o mapa (info.c), criar e
// apagar objetos (operate.c) e o bloqueio da saída (crmain.c).
type FieldEnv interface {
	ShapeEnv
	FieldPossible(x, y, z, fieldType int32) bool
	Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result)
	Delete(obj world.Object, count int32) result.Result
	BlockLogout(c *creature.Creature, delay int32, pz bool)
}

// Os tipos de campo (o FieldType de CreateField).
const (
	FieldFire      = 1
	FieldPoison    = 2
	FieldEnergy    = 3
	FieldMagicWall = 4
	FieldRushwood  = 5
)

const (
	fieldLogoutBlock   = 60 // rodadas sem sair depois de um campo que fere
	fieldDelay         = 1000
	fieldMissileFire   = 4
	fieldMissileOther  = 5
	fieldRemoveEffect  = 3
	rightFieldsInPZ    = 67 // põe campos na frente mesmo numa zona protegida
	rightCleanupField  = 80 // limpa o campo da frente
	directionNone      = 0
	cleanupFieldRadius = 1
	fieldTypeNone      = 0 // o FieldPossible de apagar
)

// fieldMeaning é o objeto especial de um tipo de campo (os três que ferem
// têm a versão pacífica logo depois).
func fieldMeaning(fieldType int32, peaceful bool) (item.SpecialMeaning, bool) {
	var p item.SpecialMeaning
	if peaceful {
		p = 1
	}
	switch fieldType {
	case FieldFire:
		return item.MeaningMagicFieldFireDangerous + p, true
	case FieldPoison:
		return item.MeaningMagicFieldPoisonDangerous + p, true
	case FieldEnergy:
		return item.MeaningMagicFieldEnergyDangerous + p, true
	case FieldMagicWall:
		return item.MeaningMagicFieldMagicWall, true
	case FieldRushwood:
		return item.MeaningMagicFieldRushwood, true
	}
	return 0, false
}

// harmful diz se o campo fere (e bloqueia a saída de quem o cria).
func harmful(fieldType int32) bool { return fieldType >= FieldFire && fieldType <= FieldEnergy }

// fieldMissile é o projétil de uma runa de campo: o de fogo para o fogo, o
// de energia para os outros.
func fieldMissile(fieldType int32) int32 {
	if fieldType == FieldFire {
		return fieldMissileFire
	}
	return fieldMissileOther
}

// peacefulField diz se o campo do ator é pacífico (num mundo sem PvP, de
// um ator pacífico).
func peacefulField(actor *creature.Creature, env FieldEnv) bool {
	return env.WorldType() == worldNoPvP && env.IsPeaceful(actor)
}

// CreateField cria um campo de fieldType em x/y/z, do dono owner: se cabe
// um campo ali, apaga os campos que já estão e cria o novo (que pode se
// desfazer na hora: DESTROYED não é erro).
// origin: CreateField(int, int, int, int, unsigned long, bool) @0x0808db60 (magic.c)
func (m *Magic) CreateField(x, y, z, fieldType int32, owner uint32, peaceful bool, env FieldEnv) result.Result {
	meaning, ok := fieldMeaning(fieldType, peaceful)
	if !ok {
		m.errorf("CreateField: Ung\xfcltiger Feldtyp %d.\n", fieldType)
		return result.Error
	}
	t := env.Catalog().SpecialObject(meaning)
	if !env.FieldPossible(x, y, z, fieldType) {
		return result.NoError
	}
	if res := m.deleteObjects(x, y, z, env, func(t item.ObjectType) bool {
		return t.HasFlag(item.FlagMagicField)
	}); res != result.NoError {
		return res
	}
	if _, res := env.Create(env.MapContainerAt(x, y, z), t, owner); res != result.NoError && res != result.Destroyed {
		return res
	}
	return result.NoError
}

// deleteObjects apaga os objetos do campo que del escolhe (o seguinte é
// lido antes de cada um).
func (m *Magic) deleteObjects(x, y, z int32, env FieldEnv, del func(item.ObjectType) bool) result.Result {
	st := m.Store
	for obj := st.FirstObject(x, y, z); obj != world.None; {
		next := st.Next(obj)
		if del(st.Type(obj)) {
			if res := env.Delete(obj, -1); res != result.NoError {
				return res
			}
		}
		obj = next
	}
	return result.NoError
}

// fieldTarget confere o ator e o alvo de uma runa de campo e devolve as
// coordenadas do alvo.
func (m *Magic) fieldTarget(name string, actor *creature.Creature, target world.Object, env FieldEnv) (x, y, z int32, res result.Result) {
	if actor == nil {
		m.errorf("%s: Ung\xfcltige Kreatur \xfcbergeben.\n", name)
		return 0, 0, 0, result.Error
	}
	if !m.Store.Exists(target) {
		m.errorf("%s: \xdcbergebenes Objekt existiert nicht.\n", name)
		return 0, 0, 0, result.Error
	}
	x, y, z = env.ObjectCoordinates(target)
	return x, y, z, result.NoError
}

// throwField é o começo comum das runas de campo: os jogadores atingidos,
// a linha de tiro até o alvo e a mana.
func (m *Magic) throwField(actor *creature.Creature, x, y, z, mana, soul int32, env FieldEnv) result.Result {
	if res := m.CheckAffectedPlayers(actor, x, y, z, env); res != result.NoError {
		return res
	}
	a := actor.Position
	if !env.ThrowPossible(a.X, a.Y, a.Z, x, y, z, 0) {
		return result.CannotThrow
	}
	return m.CheckMana(actor, mana, soul, combatDelayFor(env), env)
}

// missileUnlessHere lança o projétil do ator ao alvo, se o alvo não está
// no campo do ator.
func missileUnlessHere(actor *creature.Creature, target world.Object, x, y, z, fieldType int32, env FieldEnv) {
	if a := actor.Position; a.X != x || a.Y != y || a.Z != z {
		env.Missile(actor.Object, target, fieldMissile(fieldType))
	}
}

// blockAfterField bloqueia a saída de quem criou um campo que fere.
func blockAfterField(actor *creature.Creature, fieldType int32, env FieldEnv) {
	if harmful(fieldType) {
		env.BlockLogout(actor, fieldLogoutBlock, true)
	}
}

// CreateFieldRune é a runa de campo num alvo: se cabe um campo ali (senão
// NOROOM), à vista, gasta a mana, lança o projétil e cria o campo.
// origin: CreateField(TCreature*, Object, int, int, int) @0x08080ea0 (magic.c)
func (m *Magic) CreateFieldRune(actor *creature.Creature, target world.Object, mana, soul, fieldType int32, env FieldEnv) result.Result {
	x, y, z, res := m.fieldTarget("CreateField", actor, target, env)
	if res != result.NoError {
		return res
	}
	if !env.FieldPossible(x, y, z, fieldType) {
		return result.NoRoom
	}
	if res := m.throwField(actor, x, y, z, mana, soul, env); res != result.NoError {
		return res
	}
	env.Missile(actor.Object, target, fieldMissile(fieldType)) // mesmo no próprio campo
	if res := m.CreateField(x, y, z, fieldType, actor.ID, peacefulField(actor, env), env); res != result.NoError {
		return res
	}
	blockAfterField(actor, fieldType, env)
	return result.NoError
}

// ahead é o campo à frente do ator (sem direção válida, o próprio campo).
func ahead(actor *creature.Creature) (x, y, z int32, ok bool) {
	x, y, z = actor.Position.X, actor.Position.Y, actor.Position.Z
	switch actor.Direction {
	case 0:
		y--
	case 1:
		x++
	case 2:
		y++
	case 3:
		x--
	default:
		return x, y, z, false
	}
	return x, y, z, true
}

// CreateFieldAhead é a magia de campo à frente do ator: um jogador sem o
// direito não a põe numa zona protegida (PROTECTIONZONE); o resto é a runa
// no campo da frente.
// origin: CreateField(TCreature*, int, int, int) @0x080810f0 (magic.c)
func (m *Magic) CreateFieldAhead(actor *creature.Creature, mana, soul, fieldType int32, env FieldEnv) result.Result {
	if actor == nil {
		m.errorf("CreateField: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	x, y, z, _ := ahead(actor)
	if actor.Type == creature.TypePlayer && !env.CheckRight(actor.ID, rightFieldsInPZ) && env.IsProtectionZone(x, y, z) {
		return result.ProtectionZone
	}
	return m.CreateFieldRune(actor, env.MapContainerAt(x, y, z), mana, soul, fieldType, env)
}

// MassCreateField é a runa de campos em volta do alvo: à vista, gasta a
// mana e cria os campos nos anéis 0 a radius-1, nos campos à vista do
// centro e fora das zonas protegidas.
// origin: MassCreateField @0x08081250 (magic.c)
func (m *Magic) MassCreateField(actor *creature.Creature, target world.Object, mana, soul, fieldType, radius int32, env FieldEnv) result.Result {
	x, y, z, res := m.fieldTarget("MassCreateField", actor, target, env)
	if res != result.NoError {
		return res
	}
	if res := m.throwField(actor, x, y, z, mana, soul, env); res != result.NoError {
		return res
	}
	missileUnlessHere(actor, target, x, y, z, fieldType, env)
	for ring := int32(0); ring < radius; ring++ {
		c := &m.Circles[ring]
		for i := int32(0); i < c.Count; i++ {
			px, py := x+c.X[i], y+c.Y[i]
			if !env.ThrowPossible(x, y, z, px, py, z, 0) || env.IsProtectionZone(px, py, z) {
				continue
			}
			if res := m.CreateField(px, py, z, fieldType, actor.ID, peacefulField(actor, env), env); res != result.NoError {
				return res
			}
		}
	}
	blockAfterField(actor, fieldType, env)
	return result.NoError
}

// wallStep é o passo da parede para cada direção do ator ao alvo (a
// parede é perpendicular).
var wallStep = [9][2]int32{{}, {0, 1}, {1, 1}, {1, 0}, {-1, 1}, {0, 1}, {1, 1}, {1, 0}, {-1, 1}}

// CreateFieldWall é a runa de parede: à vista, gasta a mana e cria o campo
// no alvo e width campos de cada lado, perpendiculares à direção do ator
// (numa diagonal, com os campos do meio, para não deixar furos); só nos
// campos à vista do ator e fora das zonas protegidas. No campo do ator,
// NOROOM (depois de gastar a mana).
// origin: CreateFieldWall @0x08081570 (magic.c)
func (m *Magic) CreateFieldWall(actor *creature.Creature, target world.Object, mana, soul, fieldType, width int32, env FieldEnv) result.Result {
	x, y, z, res := m.fieldTarget("CreateFieldWall", actor, target, env)
	if res != result.NoError {
		return res
	}
	if res := m.throwField(actor, x, y, z, mana, soul, env); res != result.NoError {
		return res
	}
	missileUnlessHere(actor, target, x, y, z, fieldType, env)
	a := actor.Position
	dir := Direction(x-a.X, y-a.Y)
	if dir == directionNone {
		return result.NoRoom
	}
	if dir < 0 || dir > 8 {
		m.errorf("CreateFieldWall: Ung\xfcltige Richtung %d.\n", dir)
		return result.Error
	}
	sx, sy := wallStep[dir][0], wallStep[dir][1]
	peaceful := peacefulField(actor, env) // uma vez para a parede toda
	if res := m.CreateField(x, y, z, fieldType, actor.ID, peaceful, env); res != result.NoError {
		return res
	}
	put := func(px, py int32) result.Result {
		if !env.ThrowPossible(a.X, a.Y, a.Z, px, py, z, 0) || env.IsProtectionZone(px, py, z) {
			return result.NoError
		}
		return m.CreateField(px, py, z, fieldType, actor.ID, peaceful, env)
	}
	for i := int32(1); i <= width; i++ {
		for _, p := range [][2]int32{{x + i*sx, y + i*sy}, {x - i*sx, y - i*sy}} {
			if res := put(p[0], p[1]); res != result.NoError {
				return res
			}
		}
		if dir%2 != 0 {
			continue
		}
		for _, p := range [][2]int32{{x + i*sx, y + (i-1)*sy}, {x - i*sx, y - (i-1)*sy}} {
			if res := put(p[0], p[1]); res != result.NoError {
				return res
			}
		}
	}
	blockAfterField(actor, fieldType, env)
	return result.NoError
}

// DeleteField é a runa que apaga os campos mágicos do alvo (se ali cabe um
// campo; senão NOROOM), com o efeito.
// origin: DeleteField @0x08081b70 (magic.c)
func (m *Magic) DeleteField(actor *creature.Creature, target world.Object, mana, soul int32, env FieldEnv) result.Result {
	x, y, z, res := m.fieldTarget("DeleteField", actor, target, env)
	if res != result.NoError {
		return res
	}
	if !env.FieldPossible(x, y, z, fieldTypeNone) {
		return result.NoRoom
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if res := m.deleteObjects(x, y, z, env, func(t item.ObjectType) bool {
		return t.HasFlag(item.FlagMagicField)
	}); res != result.NoError {
		return res
	}
	env.GraphicalEffect(x, y, z, fieldRemoveEffect)
	return result.NoError
}

// CleanupField limpa um campo vizinho do ator (no mesmo andar; senão
// OUTOFRANGE): apaga o que se move, menos as criaturas e os cadáveres que
// não viram outro.
// origin: CleanupField(TCreature*, Object, int, int) @0x08081d50 (magic.c)
func (m *Magic) CleanupField(actor *creature.Creature, target world.Object, mana, soul int32, env FieldEnv) result.Result {
	x, y, z, res := m.fieldTarget("CleanupField", actor, target, env)
	if res != result.NoError {
		return res
	}
	a := actor.Position
	if z != a.Z || absInt32(x-a.X) > cleanupFieldRadius || absInt32(y-a.Y) > cleanupFieldRadius {
		return result.OutOfRange
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if res := m.deleteObjects(x, y, z, env, func(t item.ObjectType) bool {
		if t.HasFlag(item.FlagUnmove) || t.IsCreature() {
			return false
		}
		return !t.HasFlag(item.FlagCorpse) || t.Attribute(item.AttrCorpseType) != 0
	}); res != result.NoError {
		return res
	}
	env.GraphicalEffect(x, y, z, fieldRemoveEffect)
	env.BlockLogout(actor, fieldLogoutBlock, true)
	return result.NoError
}

// CleanupFieldAhead é a limpeza do campo da frente, só de jogadores, com o
// direito (sem ele, ou sem direção válida, nada).
// origin: CleanupField(TCreature*) @0x08081fe0 (magic.c)
func (m *Magic) CleanupFieldAhead(actor *creature.Creature, env FieldEnv) result.Result {
	if actor == nil {
		m.errorf("CleanupField: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if actor.Type != creature.TypePlayer {
		m.errorf("CleanupField: Zauberspruch kann nur von Spielern angewendet werden.\n")
		return result.Error
	}
	if !env.CheckRight(actor.ID, rightCleanupField) {
		return result.NoError
	}
	x, y, z, ok := ahead(actor)
	if !ok {
		return result.NoError
	}
	return m.CleanupField(actor, env.MapContainerAt(x, y, z), 0, 0, env)
}
