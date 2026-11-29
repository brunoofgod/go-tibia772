package differential

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O que as verificações leem a mais da criatura e do jogador.
const (
	chkCarry  = 0x18  // Skills[CARRYSTRENGTH]
	chkRace   = 0x280 // Race
	chkRights = 0x38d // TPlayer.Rights[12]
	chkSkill  = 72    // sizeof(TSkill)
	chkSkAct  = 0x14
	chkUnpush = rdFlags + 3 // TRaceData.Unpushable
)

// chkMapDat é o map.dat das casas com os andares 5 a 9.
var chkMapDat = strings.Replace(housesMapDat, "SectorZMin = 7\nSectorZMax = 7", "SectorZMin = 5\nSectorZMax = 9", 1)

// chkSrv são os tipos dos anúncios mais chãos, paredes com gancho, escadas,
// armas, roupas e containers com capacidade.
var chkSrv = opSrv + `TypeID = 117
Name = "a bag"
Flags = {Container, Take}
Attributes = {Capacity=3, Weight=500}
TypeID = 118
Name = "a floor"
Flags = {Bank}
TypeID = 119
Name = "a blocked floor"
Flags = {Bank, Unpass}
TypeID = 120
Name = "a soft floor"
Flags = {Bank, Unlay}
TypeID = 121
Name = "a south wall"
Flags = {Bottom, Unpass, Unmove, HookSouth}
TypeID = 122
Name = "an east wall"
Flags = {Bottom, Unpass, Unmove, HookEast}
TypeID = 123
Name = "a picture"
Flags = {Hang, Take}
Attributes = {Weight=50}
TypeID = 124
Name = "a trap"
Flags = {Avoid}
TypeID = 125
Name = "a stair"
Flags = {Bottom, Height}
Attributes = {Elevation=24}
TypeID = 126
Name = "a step"
Flags = {Height}
Attributes = {Elevation=8}
TypeID = 127
Name = "a lever"
Flags = {ForceUse, Bottom}
TypeID = 128
Name = "a statue"
Flags = {Unmove, Unpass}
TypeID = 129
Name = "a window"
Flags = {Bottom, Unthrow}
TypeID = 130
Name = "a tapestry"
Flags = {Hang}
TypeID = 131
Name = "a sword"
Flags = {Weapon, Take}
Attributes = {Weight=350}
TypeID = 132
Name = "a bow"
Flags = {Bow, Take}
Attributes = {Weight=300}
TypeID = 133
Name = "a wand"
Flags = {Wand, Take}
Attributes = {Weight=200}
TypeID = 134
Name = "a spear"
Flags = {Throw, Take}
Attributes = {Weight=250}
TypeID = 135
Name = "a war axe"
Flags = {Weapon, Clothes, Take}
Attributes = {Weight=900}
TypeID = 136
Name = "a helmet"
Flags = {Clothes, Take}
Attributes = {BodyPosition=1, Weight=200}
TypeID = 137
Name = "an armor"
Flags = {Clothes, Take}
Attributes = {BodyPosition=4, Weight=1200}
TypeID = 138
Name = "a platinum coin"
Flags = {Cumulative, Take}
Attributes = {Weight=10}
TypeID = 139
Name = "a depot chest"
Flags = {Container}
Attributes = {Capacity=30, Meaning=21}
TypeID = 140
Name = "a quest chest"
Flags = {Container, Chest}
Attributes = {Capacity=1}
TypeID = 141
Name = "a crate"
Flags = {Unpass, Take}
Attributes = {Weight=100}
TypeID = 142
Name = "a shield"
Flags = {Shield, Take}
Attributes = {Weight=400}
TypeID = 143
Name = "a ring"
Flags = {Clothes, Take}
Attributes = {BodyPosition=9, Weight=5}
TypeID = 144
Name = "a pile"
Flags = {Height}
Attributes = {Elevation=15}
TypeID = 145
Name = "a swamp"
Flags = {Bank, Unpass, Unlay}
TypeID = 146
Name = "a magic dust"
Flags = {Cumulative, Take, MovementEvent}
Attributes = {Weight=1}
TypeID = 147
Name = "a dead rat"
Flags = {Container, Corpse}
Attributes = {Capacity=5}
TypeID = 148
Name = "a bottle"
Flags = {LiquidContainer, Take}
Attributes = {Weight=50}
TypeID = 149
Name = "a key"
Flags = {Key, Take}
Attributes = {Weight=10}
TypeID = 150
Name = "a throwing star"
Flags = {Throw, Cumulative, Take}
Attributes = {Weight=2}
TypeID = 151
Name = "a heap"
Flags = {Cumulative}
Attributes = {Weight=5}
TypeID = 152
Name = "a glowing stone"
Flags = {Cumulative, Take, Light}
Attributes = {Weight=3, Brightness=2, LightColor=215}
TypeID = 153
Name = "a hat"
Flags = {Clothes, Take}
Attributes = {BodyPosition=1, Weight=100}
TypeID = 154
Name = "a rotting corpse"
Flags = {Container, Expire}
Attributes = {Capacity=5, TotalExpireTime=2, ExpireTarget=155}
TypeID = 155
Name = "a rotten corpse"
Flags = {Container, Expire}
Attributes = {Capacity=1, TotalExpireTime=2, ExpireTarget=156}
TypeID = 156
Name = "remains"
Flags = {Expire}
Attributes = {TotalExpireTime=2}
TypeID = 157
Name = "a burning torch"
Flags = {Expire, Take}
Attributes = {TotalExpireTime=1, ExpireTarget=104}
TypeID = 158
Name = "a rotting chest"
Flags = {Container, Expire}
Attributes = {Capacity=3, TotalExpireTime=3}
TypeID = 159
Name = "a lever"
Flags = {Rotate, Unmove}
Attributes = {RotateTarget=160}
TypeID = 160
Name = "a pulled lever"
Flags = {Rotate, Unmove}
Attributes = {RotateTarget=159}
TypeID = 161
Name = "a fragile vase"
Flags = {Rotate, Take}
TypeID = 162
Name = "a blackboard"
Flags = {Text, Write, Unmove}
Attributes = {MaxLength=20}
TypeID = 163
Name = "a scroll"
Flags = {WriteOnce, Take}
Attributes = {MaxLengthOnce=10}
TypeID = 164
Name = "a parchment"
Flags = {Text, WriteOnce, Take}
Attributes = {MaxLengthOnce=12}
TypeID = 165
Name = "a turning key"
Flags = {Rotate, Take}
Attributes = {RotateTarget=166}
TypeID = 166
Name = "a key"
Flags = {Key, Take}
TypeID = 167
Name = "a fish"
Flags = {Food, Take}
TypeID = 168
Name = "a vial"
Flags = {LiquidContainer, Take}
TypeID = 169
Name = "a sign"
Flags = {Information, Unmove}
TypeID = 170
Name = "a name door"
Flags = {NameDoor, Unmove}
TypeID = 171
Name = "a level door"
Flags = {LevelDoor, Unmove}
TypeID = 172
Name = "a quest door"
Flags = {QuestDoor, Unmove}
TypeID = 173
Name = "a rope"
Flags = {UseEvent, DistUse, Take}
TypeID = 174
Name = "a lamp"
Flags = {ChangeUse, Take}
TypeID = 175
Name = "a book"
Flags = {Text, Take}
Attributes = {FontSize=1}
TypeID = 176
Name = "a carved stone"
Flags = {Text, Unmove}
Attributes = {FontSize=2}
TypeID = 177
Name = "a club"
Flags = {Weapon, Take}
Attributes = {WeaponType=1}
TypeID = 178
Name = "a crate"
Flags = {Destroy, Unmove}
TypeID = 179
Name = "a switch"
Flags = {UseEvent, Unmove}
TypeID = 180
Name = "a magic rune"
Flags = {Rune, DistUse, Take}
TypeID = 181
Name = "a bow"
Flags = {Weapon, Take}
Attributes = {WeaponType=4}
TypeID = 182
Name = "a training weapon"
Flags = {Weapon, Take}
TypeID = 183
Name = "a sword"
Flags = {Weapon, Take, RestrictLevel, RestrictProfession}
Attributes = {WeaponAttackValue=14, WeaponDefendValue=12, Weight=3500, MinimumLevel=20, Professions=6}
TypeID = 184
Name = "a spear"
Flags = {Throw, Take, Cumulative}
Attributes = {ThrowAttackValue=25, ThrowDefendValue=3, Weight=2000}
TypeID = 185
Name = "a shield"
Flags = {Shield, Take, RestrictProfession}
Attributes = {ShieldDefendValue=16, Weight=5000, Professions=1}
TypeID = 186
Name = "a plate armor"
Flags = {Armor, Take, RestrictLevel}
Attributes = {ArmorValue=10, Weight=12000, MinimumLevel=50}
TypeID = 187
Name = "a locked door"
Flags = {KeyDoor, Unmove}
TypeID = 188
Name = "a gate of expertise"
Flags = {LevelDoor, Unmove}
TypeID = 189
Name = "a ring"
Flags = {ShowDetail, Expire, Take}
Attributes = {TotalExpireTime=600, Weight=80}
TypeID = 190
Name = "a resting ring"
Flags = {ShowDetail, ExpireStop, Take}
Attributes = {Weight=80}
TypeID = 191
Name = "a wand"
Flags = {ShowDetail, WearOut, Take}
Attributes = {TotalUses=5, Weight=1900}
TypeID = 192
Name = "a strange amulet"
Flags = {ShowDetail, Take}
Attributes = {Weight=500}
TypeID = 193
Name = "a bed"
Flags = {Bed, Text, Unmove}
Attributes = {FontSize=1}
TypeID = 194
Name = "a notebook"
Flags = {Text, Write, Take}
Attributes = {FontSize=2, MaxLength=60, Weight=1300}
TypeID = 195
Name = "a stone tablet"
Flags = {Text, Write, Unmove}
Attributes = {MaxLength=60}
TypeID = 196
Name = "a holy relic"
Flags = {RestrictProfession, RestrictLevel, Take}
Attributes = {Professions=31, MinimumLevel=8, Weight=1}
TypeID = 197
Name = "a platinum coin"
Flags = {Cumulative, Take}
Attributes = {Weight=10}
TypeID = 199
Name = "a used wand"
Flags = {ShowDetail, WearOut, Take}
Attributes = {TotalUses=1, Weight=1900}
TypeID = 198
Name = "a druid staff"
Description = "It is made of oak"
Flags = {RestrictProfession, Take}
Attributes = {Professions=16, Weight=1000}
`

var (
	chkGrounds = []int32{118, 118, 119, 120, 121, 122, 124, 125, 126, 127, 128, 129, 110, 111, 107, 112, 113, 126, 144, 144, 145}
	chkItems   = []int32{117, 123, 130, 131, 132, 133, 134, 135, 136, 137, 138, 139, 140, 141, 142, 143, 100, 102, opLamp}
	chkHands   = []int32{131, 132, 133, 134, 135, 142, 138, 117, 136, 143}
)

type chkWorld struct {
	*opWorld
	cobs  []world.Object                // os objetos de criatura
	carry map[*creature.Creature]uint32 // o endereço do skill de carga
	clean []world.Object                // os objetos dos campos limpos
	ghost world.Object                  // um objeto de criatura sem criatura (CheckMapDestination não o confere: só CheckMoveObject)
	items []world.Object                // as coisas soltas (no chão, nos containers e nos corpos)
}

func newChkWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *chkWorld {
	t.Helper()
	cw := &chkWorld{carry: map[*creature.Creature]uint32{}}
	w := newOpWorldMap(t, emu, r, chkSrv, chkMapDat, func(w *opWorld) {
		for _, z := range []int32{5, 6, 8, 9} {
			o := call(t, emu, "_Z10InitSectoriii", 1000, 1000, int(z))
			w.st.InitSector(1000, 1000, z)
			w.same("InitSector", o)
		}
		w.cluster = true
		w.body = func(r *rand.Rand, cob world.Object) { // as 10 posições, na ordem (cada uma vai para o começo)
			for pos := int32(10); pos >= 1; pos-- {
				b := w.put(cob, pos, 0)
				if r.IntN(2) == 0 {
					tp := chkItems[r.IntN(len(chkItems))]
					if (pos == 5 || pos == 6) && r.IntN(3) != 0 {
						tp = chkHands[r.IntN(len(chkHands))]
					}
					x := w.put(b, tp, 0)
					if tp == 117 && r.IntN(2) == 0 {
						w.put(x, chkItems[r.IntN(len(chkItems))], 0)
					}
				}
			}
		}
	})
	cw.opWorld = w
	w.info.PlayerRights = func(id uint32) *[objectinfo.NumRightBytes]byte {
		c := w.reg.Get(id)
		if c == nil {
			return nil
		}
		if c.Type != creature.TypePlayer {
			w.errs = append(w.errs, "GetPlayer: Kreatur ist kein Spieler.\n")
			return nil
		}
		return w.rights[c]
	}
	w.op.Info = &w.info
	for race := 1; race <= 5; race++ {
		u := r.IntN(2) == 0
		w.races.Data[race].Unpushable = u
		w.write(raceData+uint32(race)*rdSize+chkUnpush, []byte{byte(b01(u))})
	}
	for _, c := range w.cr {
		a := w.addr[c]
		c.Race = 1 + r.Int32N(5)
		w.write(a+chkRace, le32(c.Race))
		c.Skills = &skill.Base{}
		if r.IntN(8) != 0 {
			s := &skill.Skill{Act: []int32{0, 3, 20, 50, 400}[r.IntN(5)]}
			c.Skills.Skills[skill.NrCarry] = s
			mem := make([]byte, chkSkill)
			copy(mem[chkSkAct:], le32(s.Act))
			sa, err := emu.Alloc(chkSkill, mem)
			if err != nil {
				t.Fatal(err)
			}
			w.write(a+chkCarry, le32(int32(sa)))
			cw.carry[c] = sa
		}
		if c.Type == creature.TypePlayer {
			w.rights[c] = &[objectinfo.NumRightBytes]byte{}
		}
		if c.Object != world.None {
			cw.cobs = append(cw.cobs, c.Object)
		}
	}
	for k := 0; k < 3 && len(w.cr) > 1; k++ { // criaturas gêmeas: o objeto de uma no campo de outra
		a, b := w.cr[r.IntN(len(w.cr))], w.cr[r.IntN(len(w.cr))]
		if a.Position.Z >= 5 && a != b {
			cw.cobs = append(cw.cobs, w.put(cw.field(a.Position.X, a.Position.Y, a.Position.Z), item.CreatureContainer, b.ID))
		}
	}
	for k := int32(0); k < 2; k++ { // campos limpos: chão por cima de uma criatura
		g := cw.field(32020+3*k, 32026, 7)
		cw.clean = append(cw.clean, w.put(g, item.CreatureContainer, w.cr[r.IntN(len(w.cr))].ID))
		cw.clean = append(cw.clean, w.put(g, 111, 0), w.put(g, 118, 0))
	}
	{ // a alavanca para a busca do uso: o que vem depois não conta
		g := cw.field(32026, 32029, 7)
		cw.clean = append(cw.clean, w.put(g, 102, 0), w.put(g, 127, 0), w.put(g, 118, 0))
	}
	for k := int32(0); k < 2; k++ { // a poça por cima (da criatura, ou sozinha)
		g := cw.field(32020+3*k, 32029, 7)
		if k == 0 {
			cw.clean = append(cw.clean, w.put(g, item.CreatureContainer, w.cr[r.IntN(len(w.cr))].ID))
		}
		cw.clean = append(cw.clean, w.put(g, 107, 0), w.put(g, 118, 0))
	}
	cw.ghost = w.put(cw.field(32010+r.Int32N(4), 32010+r.Int32N(4), 7), item.CreatureContainer, 9999)
	// os campos em volta das criaturas: chãos, paredes, escadas e coisas soltas
	for k := 0; k < 40; k++ {
		cw.decorate(r)
	}
	cw.refresh(r)
	for _, o := range w.all {
		if tp := w.st.Type(o).ID(); tp >= 100 {
			cw.items = append(cw.items, o)
		}
	}
	return cw
}

// field é o campo x/y/z (anotado), dentro do setor.
func (w *chkWorld) field(x, y, z int32) world.Object {
	x, y, z = min(max(x, 32000), 32031), min(max(y, 32000), 32031), min(max(z, 5), 9)
	con := w.st.MapContainer(x, y, z)
	w.same("GetMapContainer", call(w.t, w.emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), int(x), int(y), int(z)))
	for _, g := range w.grounds {
		if g == con {
			return con
		}
	}
	w.grounds = append(w.grounds, con)
	return con
}

// near é um campo em volta de p (até 2 campos e um andar).
func (w *chkWorld) near(r *rand.Rand, x, y, z int32) world.Object {
	return w.field(x+r.Int32N(5)-2, y+r.Int32N(5)-2, z+[]int32{0, 0, 0, -1, 1, -1, 1, 2, -2}[r.IntN(9)])
}

// decorate põe chão, parede, escada ou coisas num campo em volta de uma
// criatura (ou em qualquer um).
func (w *chkWorld) decorate(r *rand.Rand) {
	var con world.Object
	if c := w.cr[r.IntN(len(w.cr))]; r.IntN(4) != 0 {
		con = w.near(r, c.Position.X, c.Position.Y, c.Position.Z)
	} else {
		con = w.field(32000+r.Int32N(32), 32000+r.Int32N(32), 6+r.Int32N(3))
	}
	if c := w.cr[r.IntN(len(w.cr))]; r.IntN(3) == 0 { // o campo da criatura e o de cima ou de baixo
		con = w.field(c.Position.X, c.Position.Y, c.Position.Z)
		if r.IntN(2) == 0 { // a altura 23 (um degrau e uma pilha)
			w.put(con, 126, 0)
			w.put(con, 144, 0)
		}
		w.put(w.field(c.Position.X+r.Int32N(3)-1, c.Position.Y+r.Int32N(3)-1, c.Position.Z+[]int32{-1, 1}[r.IntN(2)]), 125, 0)
	}
	if r.IntN(4) == 0 { // zona de proteção
		acc := call(w.t, w.emu, "_Z12AccessObject6Object", emuclient.Bytes(le32(int32(con))))
		w.write(acc.EAX+0x1d, []byte{world.FieldProtectionZone})
		w.st.SetFieldFlags(con, world.FieldProtectionZone)
	}
	for k := 1 + r.IntN(2); k > 0; k-- {
		w.put(con, chkGrounds[r.IntN(len(chkGrounds))], 0)
	}
	for k := r.IntN(3); k > 0; k-- {
		o := w.put(con, chkItems[r.IntN(len(chkItems))], 0)
		if tp := w.st.Type(o).ID(); tp == 117 || tp == 139 || tp == 100 || tp == 140 {
			for j := r.IntN(3); j > 0; j-- {
				w.put(o, chkItems[r.IntN(len(chkItems))], 0)
			}
		}
	}
}

// refresh sorteia o tipo de mundo, os pacíficos, os MovePossible, os
// direitos de carga e as janelas, o depot e as trocas.
func (w *chkWorld) refresh(r *rand.Rand) {
	w.worldType = []int32{0, 1, 1, 2}[r.IntN(4)]
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		w.t.Fatal(err)
	}
	w.moveSeq = w.moveSeq[:0]
	for k := 0; k < 300; k++ {
		w.moveSeq = append(w.moveSeq, int32(b01(r.IntN(4) != 0)))
	}
	for _, c := range w.cr {
		w.peaceful[c] = r.IntN(2) == 0
		if rt := w.rights[c]; rt != nil {
			rt[8] = 0
			if r.IntN(5) == 0 {
				rt[8] |= 1 << 1 // UNLIMITED_CAPACITY (65)
			}
			if r.IntN(5) == 0 {
				rt[8] |= 1 << 2 // ZERO_CAPACITY (66)
			}
			w.write(w.addr[c]+chkRights, rt[:])
		}
		if p := w.pl[c]; p != nil {
			w.randomPlayer(r, p)
			if r.IntN(2) == 0 {
				p.DepotSpace = r.Int32N(8) - 2
				w.write(w.addr[c]+opDepotSpace, le32(p.DepotSpace))
			}
		}
	}
	w.pushOpQM()
}

// setCarry põe a força de carga de c em v (nos dois lados).
func (w *chkWorld) setCarry(c *creature.Creature, v int32) {
	if c == nil || w.carry[c] == 0 {
		return
	}
	c.Skills.Skills[skill.NrCarry].Act = v
	w.write(w.carry[c]+chkSkAct, le32(v))
}

// deep é um objeto do fundo do campo de uma criatura (ou o de cima).
func (w *chkWorld) deep(r *rand.Rand) world.Object {
	c := w.cr[r.IntN(len(w.cr))]
	g := w.field(c.Position.X, c.Position.Y, c.Position.Z)
	var objs []world.Object
	for o := w.st.FirstInContainer(g); o != world.None; o = w.st.Next(o) {
		objs = append(objs, o)
	}
	if len(objs) == 0 {
		return g
	}
	return objs[len(objs)-1-r.IntN(min(len(objs), 3))]
}

// ofType é um objeto do tipo (ou qualquer coisa, se não há).
func (w *chkWorld) ofType(r *rand.Rand, tps ...int32) world.Object {
	var in []world.Object
	for _, o := range w.all {
		for _, tp := range tps {
			if w.st.Type(o).ID() == tp {
				in = append(in, o)
			}
		}
	}
	if len(in) == 0 { // algo solto (nunca um campo)
		return w.items[r.IntN(len(w.items))]
	}
	return in[r.IntN(len(in))]
}

// fieldObject é algo de um campo (às vezes o próprio campo).
func (w *chkWorld) fieldObject(r *rand.Rand) world.Object {
	g := w.grounds[r.IntN(len(w.grounds))]
	var objs []world.Object
	for o := w.st.FirstInContainer(g); o != world.None; o = w.st.Next(o) {
		objs = append(objs, o)
	}
	if len(objs) == 0 || r.IntN(10) == 0 {
		return g
	}
	return objs[r.IntN(len(objs))]
}

// topObject é o objeto de uma verificação de topo: quase sempre de um campo.
func (w *chkWorld) topObject(r *rand.Rand) world.Object {
	switch r.IntN(12) {
	case 0:
		return opNoObject
	case 1:
		return w.items[r.IntN(len(w.items))]
	case 2, 3:
		if len(w.cobs) > 0 {
			return w.cobs[r.IntN(len(w.cobs))]
		}
	case 4, 5:
		return w.deep(r)
	case 6:
		return w.clean[r.IntN(len(w.clean))]
	}
	return w.fieldObject(r)
}

// thing é algo solto (às vezes do chão, às vezes um objeto qualquer).
func (w *chkWorld) thing(r *rand.Rand) world.Object {
	switch r.IntN(4) {
	case 0:
		return w.fieldObject(r)
	case 1:
		return w.all[r.IntN(len(w.all))]
	}
	return w.items[r.IntN(len(w.items))]
}

// body é uma posição do corpo (o container) de um jogador, e ele.
func (w *chkWorld) bodySlot(r *rand.Rand) (world.Object, *creature.Creature) {
	var cs []*creature.Creature
	for _, c := range w.cr {
		if w.pl[c] != nil && c.Object != world.None && w.st.Exists(c.Object) && w.st.Type(c.Object).IsCreature() {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 {
		return w.boxes[r.IntN(len(w.boxes))], nil
	}
	c := cs[r.IntN(len(cs))]
	pos := int32(1 + r.IntN(10))
	if r.IntN(2) == 0 {
		pos = int32(5 + r.IntN(2))
	}
	return w.st.ContainerObject(c.Object, pos-1), c
}

func (w *chkWorld) someType(r *rand.Rand) int32 {
	if r.IntN(4) == 0 {
		return chkGrounds[r.IntN(len(chkGrounds))]
	}
	return chkItems[r.IntN(len(chkItems))]
}

// sameRes confere o RESULT lançado (NoError: nenhum) e o tira de o.
func (w *chkWorld) sameRes(where string, res result.Result, o *emuclient.Result) {
	w.t.Helper()
	if res == result.NoError {
		return
	}
	if o.Thrown == nil || o.Thrown.Type != "_ZTI6RESULT" || o.ThrownText() != fmt.Sprint(int(res)) {
		w.t.Fatalf("%s: Go lança %d, original %+v", where, res, o.Thrown)
	}
	o.Thrown = nil
}

func (w *chkWorld) chkStep(r *rand.Rand, where string) {
	t, op := w.t, w.op
	var o emuclient.Result
	var res result.Result
	tp := func(v int32) any { return emuclient.Bytes(le32(v)) }
	switch r.IntN(15) {
	case 0:
		cr, obj := w.someCrID(r), w.topObject(r)
		ignore := world.None
		switch r.IntN(3) {
		case 0:
			ignore = w.fieldObject(r)
		case 1:
			if w.st.Exists(obj) && w.st.Type(obj).ID() != item.MapContainer {
				ignore = w.st.FirstInContainer(w.st.Container(obj))
			}
		}
		if r.IntN(8) == 0 && len(w.cobs) > 0 { // a própria criatura
			obj = w.cobs[r.IntN(len(w.cobs))]
			cr = w.st.CreatureID(obj)
		}
		where += fmt.Sprintf(" CheckTopMoveObject(%d, %d, %d)", cr, obj, ignore)
		o = call(t, w.emu, "_Z18CheckTopMoveObjectm6ObjectS_", cr, w.objArg(obj), w.objArg(ignore))
		res = op.CheckTopMoveObject(cr, obj, ignore)
	case 1:
		cr, obj := w.someCrID(r), w.topObject(r)
		where += fmt.Sprintf(" CheckTopUseObject(%d, %d)", cr, obj)
		o = call(t, w.emu, "_Z17CheckTopUseObjectm6Object", cr, w.objArg(obj))
		res = op.CheckTopUseObject(cr, obj)
	case 2:
		cr, obj := w.someCrID(r), w.topObject(r)
		where += fmt.Sprintf(" CheckTopMultiuseObject(%d, %d)", cr, obj)
		o = call(t, w.emu, "_Z22CheckTopMultiuseObjectm6Object", cr, w.objArg(obj))
		res = op.CheckTopMultiuseObject(cr, obj)
	case 3:
		cr, obj, take := w.someCrID(r), w.thing(r), r.IntN(2) == 0
		if r.IntN(2) == 0 && len(w.cobs) > 0 {
			obj = w.cobs[r.IntN(len(w.cobs))]
		}
		if r.IntN(15) == 0 {
			obj = w.ghost
		}
		where += fmt.Sprintf(" CheckMoveObject(%d, %d, %v)", cr, obj, take)
		o = call(t, w.emu, "_Z15CheckMoveObjectm6Objectb", cr, w.objArg(obj), b01(take))
		res = op.CheckMoveObject(cr, obj, take)
	case 4:
		cr, obj := w.someCrID(r), w.thing(r)
		switch r.IntN(6) {
		case 0, 1, 2:
			if len(w.cobs) > 0 {
				obj = w.cobs[r.IntN(len(w.cobs))]
				if r.IntN(2) == 0 {
					cr = w.st.CreatureID(obj)
				}
			}
		case 3: // algo que bloqueia
			obj = w.ofType(r, 141, 128)
		}
		if obj == w.ghost { // o original lê a criatura sem conferir
			obj = w.items[r.IntN(len(w.items))]
		}
		x, y, z := w.st.Coordinates(obj)
		dest := w.near(r, x, y, z)
		switch r.IntN(10) {
		case 0:
			dest = w.thing(r)
		case 2: // por cima de uma janela de dois andares (a força do arremesso)
			obj = w.ofType(r, 131, 136, 138, 117)
			x, y, z = w.st.Coordinates(obj)
			if x < 32030 && z >= 7 {
				w.put(w.field(x+1, y, z), 129, 0)
				w.put(w.field(x+1, y, z-1), 129, 0)
				dest = w.field(x+2, y, z)
				w.put(dest, 118, 0)
			}
		case 1: // para baixo, por um chão (não se joga)
			if z < 9 {
				if w.st.Type(obj).IsCreature() || !w.st.Type(obj).HasFlag(item.FlagTake) {
					obj = w.ofType(r, 131, 136, 138, 117)
					x, y, z = w.st.Coordinates(obj)
				}
				dest = w.field(x, y, z+1)
				w.put(dest, 118, 0)
				w.put(w.field(x, y, z), 118, 0)
			}
		}
		where += fmt.Sprintf(" CheckMapDestination(%d, %d, %d)", cr, obj, dest)
		o = call(t, w.emu, "_Z19CheckMapDestinationm6ObjectS_", cr, w.objArg(obj), w.objArg(dest))
		res = op.CheckMapDestination(cr, obj, dest)
	case 5:
		cr, ty := w.someCrID(r), w.someType(r)
		c := w.cr[r.IntN(len(w.cr))]
		dest := w.near(r, c.Position.X, c.Position.Y, c.Position.Z)
		if r.IntN(6) == 0 {
			cr = 0
		}
		switch r.IntN(6) {
		case 0: // algo que bloqueia num chão que bloqueia
			ty, dest = 141, w.field(32000+r.Int32N(32), 32028+r.Int32N(4), 8)
			w.put(dest, 119, 0)
		case 1: // algo que pendura num pântano (às vezes com gancho)
			ty, dest = []int32{123, 130}[r.IntN(2)], w.field(32000+r.Int32N(32), 32028+r.Int32N(4), 8)
			w.put(dest, 145, 0)
			if r.IntN(3) == 0 {
				w.put(dest, []int32{121, 122}[r.IntN(2)], 0)
			}
		}
		where += fmt.Sprintf(" CheckMapPlace(%d, tipo %d, %d)", cr, ty, dest)
		o = call(t, w.emu, "_Z13CheckMapPlacem10ObjectType6Object", cr, tp(ty), w.objArg(dest))
		res = op.CheckMapPlace(cr, w.cat.Type(ty), dest)
	case 6:
		con, obj := w.boxes[r.IntN(len(w.boxes))], w.thing(r)
		if r.IntN(3) == 0 { // um dos que contêm con
			obj = con
			for k := r.IntN(3); k > 0 && w.st.Type(w.st.Container(obj)).ID() != item.MapContainer; k-- {
				obj = w.st.Container(obj)
			}
		}
		where += fmt.Sprintf(" CheckContainerDestination(%d, %d)", obj, con)
		o = call(t, w.emu, "_Z25CheckContainerDestination6ObjectS_", w.objArg(obj), w.objArg(con))
		res = op.CheckContainerDestination(obj, con)
	case 7:
		ty, con, old := w.someType(r), w.boxes[r.IntN(len(w.boxes))], world.None
		if r.IntN(3) == 0 {
			old = w.thing(r)
		}
		where += fmt.Sprintf(" CheckContainerPlace(tipo %d, %d, %d)", ty, con, old)
		o = call(t, w.emu, "_Z19CheckContainerPlace10ObjectType6ObjectS0_", tp(ty), w.objArg(con), w.objArg(old))
		res = op.CheckContainerPlace(w.cat.Type(ty), con, old)
	case 8:
		cr, src, dest := w.someCrID(r), w.thing(r), w.thing(r)
		if r.IntN(2) == 0 {
			dest = w.boxes[r.IntN(len(w.boxes))]
		}
		switch r.IntN(10) {
		case 0:
			src = world.None
		case 1:
			dest = world.None
		}
		if p := w.pl[w.reg.Get(cr)]; p != nil && p.Depot != world.None && r.IntN(2) == 0 {
			var in []world.Object
			for _, x := range w.all {
				for y := x; w.st.Type(y).ID() != item.MapContainer; y = w.st.Container(y) {
					if y == p.Depot {
						in = append(in, x)
						break
					}
				}
			}
			if len(in) > 0 {
				src = in[r.IntN(len(in))]
				switch r.IntN(3) {
				case 0: // o destino no depot, a origem fora
					src, dest = w.thing(r), in[r.IntN(len(in))]
				case 1: // os dois no depot
					dest = in[r.IntN(len(in))]
				}
			}
		}
		count := r.Int32N(12) - 1
		if p := w.pl[w.reg.Get(cr)]; p != nil && r.IntN(3) == 0 {
			count = p.DepotSpace + r.Int32N(3) - 1
		}
		where += fmt.Sprintf(" CheckDepotSpace(%d, %d, %d, %d)", cr, src, dest, count)
		o = call(t, w.emu, "_Z15CheckDepotSpacem6ObjectS_i", cr, w.objArg(src), w.objArg(dest), int(count))
		res = op.CheckDepotSpace(cr, src, dest, count)
	case 9:
		con, c := w.bodySlot(r)
		obj, split := w.thing(r), r.IntN(3) == 0
		if r.IntN(3) == 0 {
			obj = w.ofType(r, 131, 132, 133, 134, 135)
		}
		if c != nil && r.IntN(3) == 0 { // o que está numa das mãos
			obj = w.info.BodyObject(c.ID, int32(5+r.IntN(2)))
			w.errs = nil
			if obj == world.None {
				obj = w.thing(r)
			}
		}
		if c != nil && r.IntN(4) == 0 {
			if h := w.st.ContainerObject(c.Object, 4); w.st.FirstInContainer(h) == world.None {
				w.put(h, 135, 0)
			}
			for _, pt := range [][2]int32{{1, 136}, {4, 137}, {9, 143}, {10, 138}} {
				if b := w.st.ContainerObject(c.Object, pt[0]-1); w.st.FirstInContainer(b) == world.None {
					con, obj = b, w.ofType(r, pt[1])
					break
				}
			}
		}
		where += fmt.Sprintf(" CheckInventoryDestination(%d, %d, %v)", obj, con, split)
		o = call(t, w.emu, "_Z25CheckInventoryDestination6ObjectS_b", w.objArg(obj), w.objArg(con), b01(split))
		res = op.CheckInventoryDestination(obj, con, split)
	case 10:
		con, c := w.bodySlot(r)
		ty, old := chkHands[r.IntN(len(chkHands))], world.None
		if r.IntN(3) == 0 {
			ty = w.someType(r)
		}
		if c != nil && r.IntN(2) == 0 {
			old = w.info.BodyObject(c.ID, []int32{5, 6, w.info.BodyPosition(con)}[r.IntN(3)])
			w.errs = nil
		}
		where += fmt.Sprintf(" CheckInventoryPlace(tipo %d, %d, %d)", ty, con, old)
		o = call(t, w.emu, "_Z19CheckInventoryPlace10ObjectType6ObjectS0_", tp(ty), w.objArg(con), w.objArg(old))
		res = op.CheckInventoryPlace(w.cat.Type(ty), con, old)
	case 11:
		cr, obj, count := w.someCrID(r), w.thing(r), r.Int32N(100)
		if c := w.reg.Get(cr); c != nil && r.IntN(2) == 0 && w.st.Exists(obj) { // a carga na fronteira
			need := w.info.CompleteWeight(obj)
			if w.st.Type(obj).HasFlag(item.FlagCumulative) {
				need = w.info.Weight(obj, count)
			}
			need += w.info.InventoryWeight(cr)
			w.errs = nil
			w.setCarry(c, (need+[]int32{0, 99, 100, 1}[r.IntN(4)])/100)
		}
		where += fmt.Sprintf(" CheckWeight(%d, %d, %d)", cr, obj, count)
		o = call(t, w.emu, "_Z11CheckWeightm6Objecti", cr, w.objArg(obj), int(count))
		res = op.CheckWeight(cr, obj, count)
	case 12:
		cr, ty := w.someCrID(r), w.someType(r)
		value, free := []uint32{0, 1, 2, 7, 100}[r.IntN(5)], []int32{0, -10, 50, 500, 3000}[r.IntN(5)]
		if r.IntN(4) == 0 {
			ty, value = []int32{138, 102}[r.IntN(2)], []uint32{0, 1}[r.IntN(2)]
		}
		if c := w.reg.Get(cr); c != nil && r.IntN(2) == 0 { // a carga na fronteira
			wt := int32(w.cat.Type(ty).Attribute(item.AttrWeight))
			if w.cat.Type(ty).HasFlag(item.FlagCumulative) && value >= 2 {
				wt *= int32(value)
			}
			need := wt + w.info.InventoryWeight(cr)
			w.errs = nil
			act := need / 100
			w.setCarry(c, act)
			free = need - 100*act + []int32{0, 0, 1, -1}[r.IntN(4)]
		}
		where += fmt.Sprintf(" CheckWeight(%d, tipo %d, %d, %d)", cr, ty, value, free)
		o = call(t, w.emu, "_Z11CheckWeightm10ObjectTypemi", cr, tp(ty), value, int(free))
		res = op.CheckWeightType(cr, w.cat.Type(ty), value, free)
	case 13:
		if r.IntN(3) == 0 {
			w.decorate(r)
			return
		}
		c := w.cr[r.IntN(len(w.cr))]
		obj := w.put(w.field(c.Position.X, c.Position.Y, c.Position.Z), []int32{123, 130}[r.IntN(2)], 0)
		dest := w.field(c.Position.X+r.Int32N(5)-2, c.Position.Y+r.Int32N(5)-2, c.Position.Z+[]int32{0, 0, 0, 1, -1}[r.IntN(5)])
		if r.IntN(3) != 0 {
			w.put(dest, []int32{121, 122}[r.IntN(2)], 0)
		}
		cr := c.ID
		if r.IntN(10) == 0 {
			cr = 1077
		}
		where += fmt.Sprintf(" CheckMapDestination(%d, quadro %d, %d)", cr, obj, dest)
		o = call(t, w.emu, "_Z19CheckMapDestinationm6ObjectS_", cr, w.objArg(obj), w.objArg(dest))
		res = op.CheckMapDestination(cr, obj, dest)
	case 14:
		w.refresh(r)
		return
	}
	w.sameRes(where, res, &o)
	w.same(where, o)
	w.compareOp(where)
}

func TestChecksAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 60
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 3, worlds, 291, 292, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newChkWorld(t, emu, r)
			for n := 0; n < 400; n++ {
				w.chkStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
