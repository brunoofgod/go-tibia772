package encode

import (
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// O mapa no protocolo 7.72 (sending.c, fatia 2a): os objetos e as
// criaturas de um campo, a tela inteira, as linhas e os andares que entram
// na visão, os campos que mudam e a criatura que anda.

// Viewer é a conexão que vê o mapa (o TConnection): onde o jogador está, a
// janela de visão e as criaturas que o cliente já conhece.
type Viewer interface {
	Sink
	Position() (x, y, z int32)
	ViewOrigin() (dx, dy int32) // do jogador ao canto da janela (8, 6): o canto é a posição menos ela
	ViewSize() (w, h int32)
	KnownCreature(id uint32, update bool) int32 // 0: nova, 1: conhecida, 2: a atualizar
	NewKnownCreature(id uint32) uint32          // a que o cliente esquece no lugar dela
	IsVisible(x, y, z int32) bool
}

// MapEnv é o mundo que os pacotes do mapa leem.
type MapEnv interface {
	Log
	Exists(obj world.Object) bool
	Type(obj world.Object) item.ObjectType
	Attribute(obj world.Object, a item.InstanceAttribute) uint32
	FirstObject(x, y, z int32) world.Object
	Next(obj world.Object) world.Object
	RNum(obj world.Object) int32 // GetObjectRNum: a posição no campo
	LiquidColor(liquid uint32) int32
	CreatureByObject(obj world.Object) *creature.Creature // GetCreature(Object)
	CreatureByID(id uint32) *creature.Creature            // GetCreature(unsigned long)
	Health(c *creature.Creature) int32                    // TCreature::GetHealth
	Speed(c *creature.Creature) int32                     // TCreature::GetSpeed
	Light(c *creature.Creature) (brightness, color int32) // GetCreatureLight
	PlayerkillingMark(c *creature.Creature, v Viewer) uint8
	PartyMark(c *creature.Creature, v Viewer) uint8
}

const (
	maxFieldObjects = 10 // os objetos de um campo que vão ao cliente
	maxRNum         = 9
	surfaceFloor    = 7
	lowestFloor     = 15
	floorRange      = 2 // embaixo da terra, os andares de z-2 a z+2
	monsterType     = 1 // os monstros vão sem o artigo
)

// SendMapObject escreve um objeto do mapa: uma coisa (o tipo, a cor do
// líquido, a quantidade) ou uma criatura (nova, conhecida ou a atualizar).
//
// origin: SendMapObject @0x080cc3e0 (sending.c)
func (e *Encoder) SendMapObject(v Viewer, obj world.Object, env MapEnv) {
	if !env.Exists(obj) {
		e.errorf("SendMapObject: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	t := env.Type(obj)
	if !t.IsCreature() {
		id := uint16(t.ID())
		if t.HasFlag(item.FlagDisguise) {
			id = uint16(t.Attribute(item.AttrDisguiseTarget))
		}
		v.Word(id)
		if t.HasFlag(item.FlagLiquidContainer) {
			v.Byte(byte(env.LiquidColor(env.Attribute(obj, item.InstanceContainerLiquidType))))
		}
		if t.HasFlag(item.FlagLiquidPool) {
			v.Byte(byte(env.LiquidColor(env.Attribute(obj, item.InstancePoolLiquidType))))
		}
		if t.HasFlag(item.FlagCumulative) {
			v.Byte(byte(env.Attribute(obj, item.InstanceAmount)))
		}
		return
	}
	c := env.CreatureByObject(obj)
	if c == nil {
		e.errorf("SendMapObject: Kreatur hat kein Kreatur-Objekt\n")
		return
	}
	switch v.KnownCreature(c.ID, true) {
	case 1:
		v.Byte(0x63)
		v.Byte(0)
		v.Quad(c.ID)
		v.Byte(byte(c.Direction))
		return
	case 2:
		v.Byte(0x62)
		v.Byte(0)
		v.Quad(c.ID)
	case 0:
		v.Byte(0x61)
		v.Byte(0)
		v.Quad(v.NewKnownCreature(c.ID))
		v.Quad(c.ID)
		name := c.Name
		if c.Type == monsterType {
			if i := strings.IndexByte(name, ' '); i >= 0 {
				name = name[i+1:]
			}
		}
		sendString(v, name)
	default:
		return
	}
	v.Byte(byte(env.Health(c)))
	v.Byte(byte(c.Direction))
	v.Word(uint16(c.Outfit.ID))
	if c.Outfit.ID != 0 {
		v.Text(string(c.Outfit.Colors[:]))
	} else {
		v.Word(c.Outfit.ObjectType)
	}
	brightness, color := env.Light(c)
	v.Byte(byte(brightness))
	v.Byte(byte(color))
	v.Word(uint16(env.Speed(c)))
	var skull, party uint8
	if c.Type == creature.TypePlayer {
		skull = env.PlayerkillingMark(c, v)
	}
	v.Byte(skull)
	if c.Type == creature.TypePlayer {
		party = env.PartyMark(c, v)
	}
	v.Byte(party)
}

// SendMapPoint escreve um campo: os primeiros 10 objetos (depois de
// descarregar os campos vazios) ou, vazio, só a contagem.
//
// origin: SendMapPoint @0x080cd200 (sending.c)
func (e *Encoder) SendMapPoint(v Viewer, x, y, z int32, env MapEnv) {
	obj := env.FirstObject(x, y, z)
	if obj != world.None {
		e.SkipFlush(v)
		for n := 0; obj != world.None; {
			e.SendMapObject(v, obj, env)
			obj = env.Next(obj)
			if n++; n == maxFieldObjects {
				break
			}
		}
	}
	e.Skip++
}

// floors são os andares que o cliente vê de z, do de cima ao de baixo.
func floors(z int32) (first, last, step int32) {
	if z <= surfaceFloor {
		return surfaceFloor, 0, -1
	}
	return z - floorRange, min(z+floorRange, lowestFloor), 1
}

// area escreve os campos da janela, no andar fz, de [i0,i1)×[j0,j1) a
// partir do canto (deslocados pela diferença de andar).
func (e *Encoder) area(v Viewer, x0, y0, z, fz, i0, i1, j0, j1 int32, env MapEnv) {
	d := z - fz
	for i := i0; i < i1; i++ {
		for j := j0; j < j1; j++ {
			e.SendMapPoint(v, x0+i+d, y0+j+d, fz, env)
		}
	}
}

// corner é o canto da janela de visão.
func corner(v Viewer) (x0, y0, z int32) {
	x, y, z := v.Position()
	dx, dy := v.ViewOrigin()
	return x - dx, y - dy, z
}

// SendFullScreen manda a tela inteira, andar por andar.
//
// origin: SendFullScreen @0x080cdc10 (sending.c)
func (e *Encoder) SendFullScreen(v Viewer, env MapEnv) {
	if !v.Begin() {
		return
	}
	v.Byte(0x64)
	x, y, z := v.Position()
	v.Word(uint16(x))
	v.Word(uint16(y))
	v.Byte(byte(z))
	x0, y0, _ := corner(v)
	e.Skip = -1
	w, h := v.ViewSize()
	first, last, step := floors(z)
	for fz := first; fz*step <= last*step; fz += step {
		e.area(v, x0, y0, z, fz, 0, w, 0, h, env)
	}
	e.SkipFlush(v)
	v.Finish()
}

// SendRow manda a linha (ou coluna) que entra na visão ao andar na
// direção dir (0 norte, 1 leste, 2 sul, 3 oeste).
//
// QUIRK: uma direção inválida é o erro depois de começar o pacote, sem
// terminá-lo.
//
// origin: SendRow @0x080cdf70 (sending.c)
func (e *Encoder) SendRow(v Viewer, dir int32, env MapEnv) {
	if !v.Begin() {
		return
	}
	if dir < 0 || dir > 3 {
		e.errorf("SendRow: Ung\xfcltige Richtungsangabe %d.\n", dir)
		return
	}
	v.Byte(byte(0x65 + dir))
	x0, y0, z := corner(v)
	e.Skip = -1
	w, h := v.ViewSize()
	first, last, step := floors(z)
	for fz := first; fz*step <= last*step; fz += step {
		switch dir {
		case 0:
			e.area(v, x0, y0, z, fz, 0, w, 0, 1, env)
		case 1:
			e.area(v, x0, y0, z, fz, w-1, w, 0, h, env)
		case 2:
			e.area(v, x0, y0, z, fz, 0, w, h-1, h, env)
		case 3:
			e.area(v, x0, y0, z, fz, 0, 1, 0, h, env)
		}
	}
	e.SkipFlush(v)
	v.Finish()
}

// SendFloors manda os andares que entram na visão ao subir (up) ou descer:
// subindo à superfície, os andares 5 a 0; subindo embaixo, z-2; descendo
// ao 8, os andares 8 a 10; descendo mais, z+2.
//
// origin: SendFloors @0x080ce310 (sending.c)
func (e *Encoder) SendFloors(v Viewer, up bool, env MapEnv) {
	if !v.Begin() {
		return
	}
	op := byte(0xbf)
	if up {
		op = 0xbe
	}
	v.Byte(op)
	x0, y0, z := corner(v)
	var first, end, step int32 = -1, -1, 0 // de first até end, sem end
	switch {
	case up && z > surfaceFloor:
		first, end, step = z-floorRange, z-floorRange-1, -1
	case up && z == surfaceFloor:
		first, end, step = surfaceFloor-floorRange, -1, -1
	case !up && z > surfaceFloor+1:
		first, end, step = min(z+floorRange, lowestFloor+1), min(z+floorRange+1, lowestFloor+1), 1
	case !up && z == surfaceFloor+1:
		first, end, step = surfaceFloor+1, surfaceFloor+1+floorRange+1, 1
	}
	e.Skip = -1
	w, h := v.ViewSize()
	for fz := first; fz != end; fz += step {
		e.area(v, x0, y0, z, fz, 0, w, 0, h, env)
	}
	e.SkipFlush(v)
	v.Finish()
}

// SendFieldData manda um campo inteiro.
//
// origin: SendFieldData @0x080ce530 (sending.c)
func (e *Encoder) SendFieldData(v Viewer, x, y, z int32, env MapEnv) {
	if !v.Begin() {
		return
	}
	v.Byte(0x69)
	position(v, x, y, z)
	e.Skip = -1
	e.SendMapPoint(v, x, y, z, env)
	e.SkipFlush(v)
	v.Finish()
}

func position(v Viewer, x, y, z int32) {
	v.Word(uint16(x))
	v.Word(uint16(y))
	v.Byte(byte(z))
}

// SendAddField põe obj no campo.
//
// origin: SendAddField @0x080d0230 (sending.c)
func (e *Encoder) SendAddField(v Viewer, x, y, z int32, obj world.Object, env MapEnv) {
	if !v.Begin() {
		return
	}
	v.Byte(0x6a)
	position(v, x, y, z)
	if !env.Exists(obj) {
		e.errorf("SendAddField: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	e.SendMapObject(v, obj, env)
	v.Finish()
}

// SendDeleteField tira obj do campo (pela posição; além da 9ª, nada vai).
//
// QUIRK: o erro do objeto que não existe é o de SendAddField.
//
// origin: SendDeleteField @0x080d03f0 (sending.c)
func (e *Encoder) SendDeleteField(v Viewer, x, y, z int32, obj world.Object, env MapEnv) {
	if !v.Begin() {
		return
	}
	v.Byte(0x6c)
	position(v, x, y, z)
	if !env.Exists(obj) {
		e.errorf("SendAddField: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	n := env.RNum(obj)
	if n > maxRNum {
		return
	}
	v.Byte(byte(n))
	v.Finish()
}

// SendChangeField troca obj no campo.
//
// origin: SendChangeField @0x080d0600 (sending.c)
func (e *Encoder) SendChangeField(v Viewer, x, y, z int32, obj world.Object, env MapEnv) {
	if !v.Begin() {
		return
	}
	v.Byte(0x6b)
	position(v, x, y, z)
	if !env.Exists(obj) {
		e.errorf("SendChangeField: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	n := env.RNum(obj)
	if n > maxRNum {
		return
	}
	v.Byte(byte(n))
	e.SendMapObject(v, obj, env)
	v.Finish()
}

// SendMoveCreature move a criatura id para [x,y,z]: o movimento, se o
// jogador vê os dois campos; senão, ela some de um ou aparece no outro.
//
// origin: SendMoveCreature @0x080d0820 (sending.c)
func (e *Encoder) SendMoveCreature(v Viewer, id uint32, x, y, z int32, env MapEnv) {
	if v == nil {
		return
	}
	c := env.CreatureByID(id)
	if c == nil {
		e.errorf("SendMoveCreature: Kreatur existiert nicht.\n")
		return
	}
	n := env.RNum(c.Object)
	from := c.Position
	seenFrom := v.IsVisible(from.X, from.Y, from.Z) && n <= maxRNum
	seenTo := v.IsVisible(x, y, z)
	switch {
	case seenFrom && seenTo:
		if !v.Begin() {
			return
		}
		v.Byte(0x6d)
		position(v, from.X, from.Y, from.Z)
		v.Byte(byte(n))
		position(v, x, y, z)
		v.Finish()
	case seenFrom:
		e.SendDeleteField(v, from.X, from.Y, from.Z, c.Object, env)
	case seenTo:
		e.SendAddField(v, x, y, z, c.Object, env)
	}
}
