package moveuse

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// As ações simples das regras (moveuse.c): criar, trocar, mover e apagar
// objetos, limpar um campo e o texto no mapa.

// ObjectEnv é o mundo das ações sobre objetos.
type ObjectEnv interface {
	Error(text string)
	Exists(obj world.Object) bool
	Type(obj world.Object) item.ObjectType
	Container(obj world.Object) world.Object
	Next(obj world.Object) world.Object
	Coordinates(obj world.Object) (x, y, z int32)
	Attribute(obj world.Object, a item.InstanceAttribute) uint32
	MapContainer(x, y, z int32) world.Object
	MapContainerOf(obj world.Object) world.Object
	ObjectCreatureID(obj world.Object) uint32 // GetObjectCreatureID: o dono do container do corpo
	CoordinateFlag(x, y, z int32, f item.Flag) bool
	JumpPossible(x, y, z int32, avoidPlayers bool) bool
	Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result)
	CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result)
	Change(obj world.Object, t item.ObjectType, value uint32) result.Result
	Move(cr uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result
	Delete(obj world.Object, count int32) result.Result
	// FindPlayers é TFindCreatures(rx, ry, x, y, jogadores): os IDs.
	FindPlayers(rx, ry, x, y int32) []uint32
	PlayerConnection(id uint32) (conn any, ok bool) // GetPlayer(id)->Connection
	ConnectionPosition(conn any) (x, y, z int32)    // TConnection::GetPosition
	SendTalk(conn any, id uint32, name string, mode, x, y, z int32, text string)
}

const (
	talkTextEffect = 0x10
	textNearRange  = 7  // até aqui, só o mesmo andar ouve
	textFarRange   = 30 // além daqui, todos os andares ouvem
	surfaceFloor   = 7
)

// CreateObject cria o objeto em con (num container do corpo, no dono, com
// CreateAtCreature); cheio, pesado demais ou impossível de pegar, tenta no
// campo de con. Outro RESULT é o erro e nenhum.
//
// origin: CreateObject @0x08073880 (moveuse.c)
func CreateObject(con world.Object, t item.ObjectType, value uint32, env ObjectEnv) world.Object {
	for {
		var obj world.Object
		var r result.Result
		if env.Type(con).IsBodyContainer() {
			obj, r = env.CreateAtCreature(env.ObjectCreatureID(con), t, value)
		} else {
			obj, r = env.Create(con, t, value)
		}
		switch r {
		case result.NoError:
			return obj
		case result.ContainerFull, result.TooHeavy, result.NotTakable:
			con = env.MapContainerOf(con)
			continue
		}
		x, y, z := env.Coordinates(con)
		env.Error(fmt.Sprintf("moveuse::CreateObject: Exception %d, Objekt %d, Position [%d,%d,%d].\n", r, t.ID(), x, y, z))
		return world.None
	}
}

// ChangeObject troca o tipo do objeto; uma pilha de mais de um é separada
// antes (o resto fica no container). Sem lugar (cheio), tenta no campo; pesado
// demais, o objeto vai para o campo; sem espaço numa pilha, o resto vai para
// o campo do container. Outro RESULT volta.
//
// origin: ChangeObject @0x08073a00 (moveuse.c)
func ChangeObject(obj world.Object, t item.ObjectType, value uint32, env ObjectEnv) result.Result {
	if !env.Exists(obj) {
		env.Error(fmt.Sprintf("ChangeObject: \xdcbergebenes Objekt existiert nicht (1, NewType=%d).\n", t.ID()))
		return result.NoError
	}
	con := env.Container(obj)
	for {
		if !env.Exists(obj) {
			env.Error(fmt.Sprintf("ChangeObject: \xdcbergebenes Objekt existiert nicht (2, NewType=%d).\n", t.ID()))
			return result.NoError
		}
		ot := env.Type(obj)
		r := result.NoError
		if ot.HasFlag(item.FlagCumulative) && env.Attribute(obj, item.InstanceAmount) > 1 {
			r = env.Move(0, obj, con, int32(env.Attribute(obj, item.InstanceAmount))-1, true, world.None)
		}
		if r == result.NoError {
			r = env.Change(obj, t, value)
		}
		if r == result.NoError {
			return result.NoError
		}
		if !env.Exists(obj) {
			env.Error(fmt.Sprintf("ChangeObject: \xdcbergebenes Objekt existiert nicht (3, NewType=%d).\n", t.ID()))
			return result.NoError
		}
		switch r {
		case result.ContainerFull:
			con = env.MapContainerOf(obj)
		case result.TooHeavy:
			if m := env.Move(0, obj, env.MapContainerOf(obj), -1, true, world.None); m != result.NoError {
				return m
			}
		case result.NoRoom:
			if !env.Type(obj).HasFlag(item.FlagCumulative) || env.Attribute(obj, item.InstanceAmount) <= 1 {
				return r
			}
			n := int32(env.Attribute(obj, item.InstanceAmount)) - 1
			if m := env.Move(0, obj, env.MapContainerOf(con), n, true, world.None); m != result.NoError {
				return m
			}
		default:
			return r
		}
	}
}

// vanishes diz se o objeto some em vez de ser movido (poças e campos
// mágicos).
func vanishes(t item.ObjectType) bool {
	return t.HasFlag(item.FlagLiquidPool) || t.HasFlag(item.FlagMagicField)
}

// MoveOneObject move o objeto para con (uma criatura só para o mapa); poças
// e campos mágicos somem. Um RESULT é o erro (menos DESTROYED); com o
// container cheio, o objeto some.
//
// origin: MoveOneObject @0x08073cf0 (moveuse.c)
func MoveOneObject(obj, con world.Object, env ObjectEnv) result.Result {
	if !env.Exists(obj) {
		env.Error("MoveOneObject: \xdcbergebenes Objekt existiert nicht.\n")
		return result.NoError
	}
	if !env.Exists(con) || !env.Type(con).HasFlag(item.FlagContainer) {
		env.Error("MoveOneObject: \"Con\" ist kein Container.\n")
		return result.NoError
	}
	if env.Type(obj).IsCreature() && env.Type(con).ID() != 0 {
		env.Error("MoveOneObject: \"Con\" ist kein MapContainer.\n")
		return result.NoError
	}
	var r result.Result
	if vanishes(env.Type(obj)) {
		r = env.Delete(obj, -1)
	} else {
		r = env.Move(0, obj, con, -1, true, world.None)
	}
	if r == result.NoError {
		return result.NoError
	}
	x, y, z := env.Coordinates(con)
	if r != result.Destroyed {
		env.Error(fmt.Sprintf("MoveOneObject: Exception %d; Koordinate [%d,%d,%d].\n", r, x, y, z))
	}
	if r == result.ContainerFull {
		return env.Delete(obj, -1)
	}
	return result.NoError
}

// MoveAllObjects move obj e os seguintes (do último ao primeiro) para o
// campo dest, menos except; poças e campos mágicos somem; sem moveUnmovable,
// os UNMOVE ficam. Um RESULT é o erro (menos DESTROYED) e segue.
//
// origin: MoveAllObjects @0x08073ef0 (moveuse.c)
func MoveAllObjects(obj, dest, except world.Object, moveUnmovable bool, env ObjectEnv) {
	if obj == world.None {
		return
	}
	if env.Type(dest).ID() != 0 {
		env.Error("MoveAllObjects: \"Dest\" ist kein Mapcontainer.\n")
		return
	}
	MoveAllObjects(env.Next(obj), dest, except, moveUnmovable, env)
	if obj == except {
		return
	}
	t := env.Type(obj)
	var r result.Result
	switch {
	case vanishes(t):
		r = env.Delete(obj, -1)
	case !moveUnmovable && t.HasFlag(item.FlagUnmove):
		return
	default:
		r = env.Move(0, obj, dest, -1, true, world.None)
	}
	if r == result.NoError {
		return
	}
	x, y, z := env.Coordinates(dest) // mesmo com DESTROYED (o erro de dest inexistente)
	if r != result.Destroyed {
		env.Error(fmt.Sprintf("MoveAllObjects: Exception %d; Objekt %d, Zielkoordinate [%d,%d,%d].\n", r, t.ID(), x, y, z))
	}
}

// DeleteAllObjects apaga obj e os seguintes (do último ao primeiro), menos
// except e as criaturas (o erro); sem deleteUnmovable, os UNMOVE ficam
// (menos poças e campos mágicos). Um RESULT é o erro e segue.
//
// origin: DeleteAllObjects @0x08074120 (moveuse.c)
func DeleteAllObjects(obj, except world.Object, deleteUnmovable bool, env ObjectEnv) {
	if obj == world.None {
		return
	}
	DeleteAllObjects(env.Next(obj), except, deleteUnmovable, env)
	if obj == except {
		return
	}
	t := env.Type(obj)
	if t.IsCreature() {
		x, y, z := env.Coordinates(obj)
		env.Error(fmt.Sprintf("DeleteAllObjects: An Position [%d,%d,%d] soll eine Kreatur gel\xf6scht werden.\n", x, y, z))
		return
	}
	if !deleteUnmovable && t.HasFlag(item.FlagUnmove) && !vanishes(t) {
		return
	}
	if r := env.Delete(obj, -1); r != result.NoError {
		env.Error(fmt.Sprintf("DeleteAllObjects: Exception %d.\n", r))
	}
}

// ClearField tira do campo os objetos depois de obj (menos except): para o
// primeiro vizinho (leste, sul, oeste, norte) com chão e sem UNPASS, ou,
// sem nenhum, para o primeiro onde dá para pular.
//
// origin: ClearField @0x080742e0 (moveuse.c)
func ClearField(obj, except world.Object, env ObjectEnv) {
	if !env.Exists(obj) {
		env.Error("ClearField: Objekt existiert nicht.\n")
		return
	}
	x, y, z := env.Coordinates(obj)
	dirs := [4][2]int32{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}
	move := func(d [2]int32) {
		MoveAllObjects(env.Next(obj), env.MapContainer(x+d[0], y+d[1], z), except, true, env)
	}
	for _, d := range dirs {
		if env.CoordinateFlag(x+d[0], y+d[1], z, item.FlagBank) && !env.CoordinateFlag(x+d[0], y+d[1], z, item.FlagUnpass) {
			move(d)
			return
		}
	}
	for _, d := range dirs {
		if env.JumpPossible(x+d[0], y+d[1], z, false) {
			move(d)
			return
		}
	}
}

// TextEffect manda o texto aos jogadores conectados a até radius de
// [x, y, z]: até 7, só no mesmo andar; até 30, no mesmo andar ou, na
// superfície, em toda ela; além, em todos.
//
// origin: TextEffect @0x080754b0 (moveuse.c)
func TextEffect(text *string, x, y, z, radius int32, env ObjectEnv) {
	if text == nil {
		env.Error("TextEffect: Text existiert nicht.\n")
		return
	}
	for _, id := range env.FindPlayers(radius, radius, x, y) {
		conn, ok := env.PlayerConnection(id)
		if !ok {
			continue
		}
		_, _, cz := env.ConnectionPosition(conn)
		if radius <= textNearRange && z != cz {
			continue
		}
		if radius <= textFarRange && cz != z && (z > surfaceFloor || cz > surfaceFloor) {
			continue
		}
		env.SendTalk(conn, 0, "", talkTextEffect, x, y, z, *text)
	}
}
