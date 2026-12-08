package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/platform/config"
)

// O mundo sintético: 2×2 setores no andar 7 (os campos 32000–32063), uma
// cidade com templo e depot, uma raça de jogador e uma de monstro, um
// ninho, um NPC, uma área com uma casa, a tabela dos anéis das magias e um
// moveuse.dat mínimo. Nada vem dos dados originais: os tipos, os nomes e os
// números são inventados (P7).

const (
	sectorX0, sectorX1 = 1000, 1001
	sectorY0, sectorY1 = 1000, 1001
	sectorZ            = 7
	sectorSize         = 32
	worldName          = "Synthetica"
	// qmPassword é a senha sintética do QueryManager (nunca a real).
	qmPassword = "synthqm"
	qmPort     = 7174
)

// Os pontos do mundo.
var (
	templePos = [3]int{32020, 32020, 7}
	veteran   = [3]int{32022, 32020, 7}
	depotPos  = [3]int{32024, 32018, 7}
	// a caixa de correio e, ao lado, uma carta em branco no chão
	mailboxPos = [3]int{32018, 32018, 7}
	letterPos  = [3]int{32018, 32019, 7}
	npcPos     = [3]int{32018, 32024, 7}
	nestPos    = [3]int{32045, 32045, 7}
	// a casa: os campos de 32030–32032 × 32030–32032, a porta ao sul
	houseX0, houseY0 = 32030, 32030
	houseExit        = [3]int{32031, 32034, 7}
)

// Os tipos de objeto sintéticos (a partir de 100, depois do container de
// criatura 99).
const (
	tGrass       = 100
	tFloor       = 101
	tWall        = 102
	tCoin        = 103
	tCoinHundred = 104
	tCoinTenK    = 105
	tBackpack    = 106
	// o inventário inicial do personagem novo (os significados 10 a 13 e 15)
	tStartRight   = 107
	tStartLeft    = 108
	tStartBodyM   = 109
	tStartBodyF   = 110
	tStartFood    = 111
	tDepotLocker  = 112
	tDepotChest   = 113
	tParcel       = 114
	tParcelSt     = 115
	tLabel        = 116
	tLetter       = 117
	tLetterSt     = 118
	tBloodSplash  = 119
	tBloodPool    = 120
	tRuneBlank    = 121
	tFieldFireD   = 122 // 122–129: os campos mágicos 41–48
	tCorpseHuman  = 130
	tCorpseRat    = 131
	tSword        = 132
	tApple        = 133
	tSign         = 134
	tDoor         = 135
	tDoorOpen     = 136
	tBed          = 137
	tSlotBag      = 138 // o espaço da mochila (INVENTORY_CONTAINER)
	tAmuletLoss   = 139 // o amuleto que o TCreature::Damage procura pelo tipo antigo 77/12
	tDepotFloor   = 140 // o campo em frente ao depot: abre e grava o depot (moveuse.dat)
	tMailbox      = 141 // a caixa de correio: manda a carta que chega (moveuse.dat)
	lastFieldType = tFieldFireD + 7
)

// objectType é um bloco do objects.srv.
type objectType struct {
	id    int
	name  string
	flags []string
	attrs [][2]any
}

func objectTypes() []objectType {
	ts := []objectType{
		{id: 0, name: "", flags: []string{"Container"}},  // o container de um campo do mapa
		{id: 99, name: "", flags: []string{"Container"}}, // o container de uma criatura
		// 1 a 10: as posições do corpo, que o Create põe em cada criatura
		// (cabeça, colar, mochila, armadura, mão direita, mão esquerda,
		// pernas, pés, anel e munição)
		{id: 1, name: "", flags: []string{"Container", "Take"}}, {id: 2, name: "", flags: []string{"Container", "Take"}},
		{id: 3, name: "", flags: []string{"Container", "Take"}}, {id: 4, name: "", flags: []string{"Container", "Take"}},
		{id: 5, name: "", flags: []string{"Container", "Take"}}, {id: 6, name: "", flags: []string{"Container", "Take"}},
		{id: 7, name: "", flags: []string{"Container", "Take"}}, {id: 8, name: "", flags: []string{"Container", "Take"}},
		{id: 9, name: "", flags: []string{"Container", "Take"}}, {id: 10, name: "", flags: []string{"Container", "Take"}},
		{id: tGrass, name: "grass", flags: []string{"Bank"}, attrs: [][2]any{{"Waypoints", 150}}},
		{id: tFloor, name: "stone floor", flags: []string{"Bank"}, attrs: [][2]any{{"Waypoints", 100}}},
		{id: tWall, name: "stone wall", flags: []string{"Bottom", "Unpass", "Unmove", "Unthrow", "Unlay"}},
		{id: tCoin, name: "gold coin", flags: []string{"Cumulative", "Take"}, attrs: [][2]any{{"Weight", 10}, {"Meaning", 1}}},
		{id: tCoinHundred, name: "platinum coin", flags: []string{"Cumulative", "Take"}, attrs: [][2]any{{"Weight", 10}, {"Meaning", 2}}},
		{id: tCoinTenK, name: "crystal coin", flags: []string{"Cumulative", "Take"}, attrs: [][2]any{{"Weight", 10}, {"Meaning", 3}}},
		{id: tBackpack, name: "backpack", flags: []string{"Container", "Take", "Clothes"}, attrs: [][2]any{{"Capacity", 20}, {"Weight", 1800}, {"BodyPosition", 3}}},
		{id: tStartRight, name: "training club", flags: []string{"Take"}, attrs: [][2]any{{"Weight", 2500}, {"Meaning", 10}}},
		{id: tStartLeft, name: "wooden board", flags: []string{"Take"}, attrs: [][2]any{{"Weight", 4000}, {"Meaning", 11}}},
		{id: tStartBodyM, name: "plain tunic", flags: []string{"Take", "Clothes"}, attrs: [][2]any{{"Weight", 1000}, {"BodyPosition", 4}, {"Meaning", 12}}},
		{id: tStartBodyF, name: "plain dress", flags: []string{"Take", "Clothes"}, attrs: [][2]any{{"Weight", 1000}, {"BodyPosition", 4}, {"Meaning", 13}}},
		{id: tStartFood, name: "ration", flags: []string{"Food", "Take", "Cumulative"}, attrs: [][2]any{{"Nutrition", 15}, {"Weight", 50}, {"Meaning", 15}}},
		{id: tSlotBag, name: "bag", flags: []string{"Container", "Take", "Clothes"}, attrs: [][2]any{{"Capacity", 8}, {"Weight", 800}, {"BodyPosition", 3}, {"Meaning", 14}}},
		{id: tAmuletLoss, name: "amulet of loss", flags: []string{"Take", "Clothes"}, attrs: [][2]any{{"Weight", 420}, {"BodyPosition", 2}}},
		{id: tDepotLocker, name: "locker", flags: []string{"Container", "Unmove", "Unpass"}, attrs: [][2]any{{"Capacity", 30}, {"Meaning", 20}}},
		{id: tDepotChest, name: "depot chest", flags: []string{"Container", "Take"}, attrs: [][2]any{{"Capacity", 30}, {"Weight", 1000}, {"Meaning", 21}}},
		{id: tParcel, name: "parcel", flags: []string{"Container", "Take"}, attrs: [][2]any{{"Capacity", 10}, {"Weight", 1800}, {"Meaning", 22}}},
		{id: tParcelSt, name: "parcel", flags: []string{"Container", "Take"}, attrs: [][2]any{{"Capacity", 10}, {"Weight", 1800}, {"Meaning", 23}}},
		{id: tLabel, name: "label", flags: []string{"Text", "Write", "Take"}, attrs: [][2]any{{"MaxLength", 80}, {"Weight", 10}, {"Meaning", 24}}},
		{id: tLetter, name: "letter", flags: []string{"Text", "Write", "Take"}, attrs: [][2]any{{"MaxLength", 1000}, {"Weight", 50}, {"Meaning", 25}}},
		{id: tLetterSt, name: "letter", flags: []string{"Text", "Take"}, attrs: [][2]any{{"Weight", 50}, {"Meaning", 26}}},
		{id: tBloodSplash, name: "blood", flags: []string{"LiquidPool", "Unmove", "Expire"}, attrs: [][2]any{{"TotalExpireTime", 60}, {"Meaning", 30}}},
		{id: tBloodPool, name: "pool", flags: []string{"LiquidPool", "Unmove", "Expire"}, attrs: [][2]any{{"TotalExpireTime", 120}, {"Meaning", 31}}},
		{id: tRuneBlank, name: "blank rune", flags: []string{"Take"}, attrs: [][2]any{{"Weight", 120}, {"Meaning", 40}}},
		{id: tCorpseHuman, name: "dead human", flags: []string{"Container", "Corpse", "Unmove", "Expire", "Text"}, attrs: [][2]any{{"Capacity", 10}, {"TotalExpireTime", 600}}},
		{id: tCorpseRat, name: "dead rat", flags: []string{"Container", "Corpse", "Take", "Expire"}, attrs: [][2]any{{"Capacity", 5}, {"Weight", 1000}, {"TotalExpireTime", 300}}},
		{id: tSword, name: "training sword", flags: []string{"Weapon", "Take"}, attrs: [][2]any{{"WeaponType", 1}, {"WeaponAttackValue", 10}, {"WeaponDefendValue", 8}, {"Weight", 2500}, {"BodyPosition", 6}}},
		{id: tApple, name: "apple", flags: []string{"Food", "Cumulative", "Take"}, attrs: [][2]any{{"Nutrition", 6}, {"Weight", 150}}},
		{id: tSign, name: "sign", flags: []string{"Text", "Unmove", "Unpass"}},
		{id: tDoor, name: "door", flags: []string{"Unpass", "Unmove", "Unthrow", "Unlay", "NameDoor"}, attrs: [][2]any{{"NameDoorTarget", tDoorOpen}}},
		{id: tDoorOpen, name: "open door", flags: []string{"Unmove", "Unlay"}},
		{id: tBed, name: "bed", flags: []string{"Bed", "Unmove"}},
		{id: tDepotFloor, name: "stone floor", flags: []string{"Bank", "CollisionEvent", "SeparationEvent"}, attrs: [][2]any{{"Waypoints", 100}}},
		{id: tMailbox, name: "mailbox", flags: []string{"CollisionEvent", "Unpass", "Unmove"}},
	}
	fields := []string{"fire field", "fire field", "poison field", "poison field", "energy field", "energy field", "magic wall", "rush wood"}
	for i, n := range fields {
		ts = append(ts, objectType{id: tFieldFireD + i, name: n, flags: []string{"MagicField", "Unmove", "Avoid", "Expire"},
			attrs: [][2]any{{"TotalExpireTime", 120}, {"Meaning", 41 + i}}})
	}
	return ts
}

func objectsSrv() string {
	var b strings.Builder
	b.WriteString("# objects.srv sintético (tibia-go, tools/synthworld)\n\n")
	for _, t := range objectTypes() {
		fmt.Fprintf(&b, "TypeID      = %d\nName        = %q\n", t.id, t.name)
		if len(t.flags) > 0 {
			fmt.Fprintf(&b, "Flags       = {%s}\n", strings.Join(t.flags, ","))
		}
		if len(t.attrs) > 0 {
			parts := make([]string, len(t.attrs))
			for i, a := range t.attrs {
				parts[i] = fmt.Sprintf("%s=%v", a[0], a[1])
			}
			fmt.Fprintf(&b, "Attributes  = {%s}\n", strings.Join(parts, ","))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func point(p [3]int) string { return fmt.Sprintf("[%d,%d,%d]", p[0], p[1], p[2]) }

func mapDat() string {
	return fmt.Sprintf(`# map.dat sintético
SectorXMin = %d
SectorXMax = %d
SectorYMin = %d
SectorYMax = %d
SectorZMin = 0
SectorZMax = 15
RefreshedCylinders = 1
Objects = 65536
CacheSize = 65536
Depot = (0, "Synthtown", 1000)
Mark = ("temple", %s)
Mark = ("depot", %s)
NewbieStart = %s
VeteranStart = %s
`, sectorX0, sectorX1, sectorY0, sectorY1, point(templePos), point(depotPos), point(templePos), point(veteran))
}

// fieldContent é o que há em cada campo do mundo (x, y absolutos).
func fieldContent(x, y int) (flags []string, content []string) {
	minX, maxX := sectorX0*sectorSize, (sectorX1+1)*sectorSize-1
	minY, maxY := sectorY0*sectorSize, (sectorY1+1)*sectorSize-1
	inHouse := x >= houseX0 && x <= houseX0+2 && y >= houseY0 && y <= houseY0+2
	switch {
	case x == minX || x == maxX || y == minY || y == maxY:
		return nil, []string{fmt.Sprint(tGrass), fmt.Sprint(tWall)}
	case inHouse:
		c := []string{fmt.Sprint(tFloor)}
		if x == houseX0 && y == houseY0 {
			c = append(c, fmt.Sprint(tBed))
		}
		return []string{"ProtectionZone", "NoLogout"}, c
	case x == houseExit[0] && y == houseY0+3:
		return nil, []string{fmt.Sprint(tFloor), fmt.Sprint(tDoor)}
	case x == depotPos[0] && y == depotPos[1]+1:
		return []string{"ProtectionZone"}, []string{fmt.Sprint(tDepotFloor)}
	case x == mailboxPos[0] && y == mailboxPos[1]:
		return []string{"ProtectionZone"}, []string{fmt.Sprint(tFloor), fmt.Sprint(tMailbox)}
	case x == letterPos[0] && y == letterPos[1]:
		return []string{"ProtectionZone"}, []string{fmt.Sprint(tFloor), fmt.Sprint(tLetter)}
	case x == depotPos[0] && y == depotPos[1]:
		return []string{"ProtectionZone"}, []string{fmt.Sprint(tFloor), fmt.Sprint(tDepotLocker)}
	case x == templePos[0] && y == templePos[1]-2:
		return []string{"ProtectionZone"}, []string{fmt.Sprint(tFloor), fmt.Sprintf(`%d String="Synthtown"`, tSign)}
	case x >= templePos[0]-3 && x <= templePos[0]+5 && y >= templePos[1]-3 && y <= templePos[1]+3:
		return []string{"ProtectionZone"}, []string{fmt.Sprint(tFloor)}
	case x == 32040 && y == 32020:
		return []string{"Refresh"}, []string{fmt.Sprint(tGrass), fmt.Sprintf("%d Amount=3", tApple)}
	}
	return nil, []string{fmt.Sprint(tGrass)}
}

func sector(sx, sy int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# setor %d/%d/%d sintético\n\n", sx, sy, sectorZ)
	for fx := 0; fx < sectorSize; fx++ {
		for fy := 0; fy < sectorSize; fy++ {
			flags, content := fieldContent(sx*sectorSize+fx, sy*sectorSize+fy)
			fmt.Fprintf(&b, "%d-%d: ", fx, fy)
			for _, f := range flags {
				b.WriteString(f + ", ")
			}
			fmt.Fprintf(&b, "Content={%s}\n", strings.Join(content, ", "))
		}
	}
	return b.String()
}

func circlesDat() string {
	// anéis quadrados de 0 a 4 (o anel 4 tem 32 campos, o máximo de um
	// anel); o 99 fica fora de todos
	const size, center = 11, 5
	var b strings.Builder
	fmt.Fprintf(&b, "%d %d %d\n", size, size, center)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			r := max(abs(x-center), abs(y-center))
			if r > 4 {
				r = 99
			}
			fmt.Fprintf(&b, "%3d", r)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

const moveuseDat = `# moveuse.dat sintético
BEGIN "Synthetic"
Use, IsType (Obj1, 134) -> Text (Obj1, "Welcome to Synthtown.", 0)
Use, IsType (Obj1, 133), IsPlayer (User) -> Delete (Obj1)
Collision, IsType (Obj1, 140), IsPlayer (Obj2) -> LoadDepot ([32024,32018,7], 112, Obj2, 0)
Separation, IsType (Obj1, 140), IsPlayer (Obj2) -> SaveDepot ([32024,32018,7], 112, Obj2, 0)
Collision, IsType (Obj1, 141), IsType (Obj2, 117) -> SendMail (Obj2)
END
`

const humanMon = `# raça sintética do jogador
RaceNumber    = 1
Name          = "human"
Article       = "a"
Outfit        = (128, 78-69-58-76)
Corpses       = 130, 130
Blood         = Blood
Experience    = 0
SummonCost    = 0
FleeThreshold = 0
Attack        = 0
Defend        = 0
Armor         = 0
Poison        = 0
LoseTarget    = 0
Strategy      = (100, 0, 0, 0)
Skills        = {(Level, 1, 1, 0, 120, 0, 1),
                 (MagicLevel, 0, 0, 0, 1500, 2500, 0),
                 (HitPoints, 150, 0, 150, 0, 0, 5),
                 (Mana, 0, 0, 0, 0, 0, 5),
                 (GoStrength, 220, 0, 220, 0, 0, 1),
                 (CarryStrength, 450, 0, 450, 0, 0, 10),
                 (Shielding, 10, 10, 0, 90, 1400, 0),
                 (DistanceFighting, 10, 10, 0, 40, 1800, 0),
                 (SwordFighting, 10, 10, 0, 45, 1900, 0),
                 (ClubFighting, 10, 10, 0, 45, 1900, 0),
                 (AxeFighting, 10, 10, 0, 45, 1900, 0),
                 (FistFighting, 10, 10, 0, 45, 1400, 0),
                 (Fishing, 10, 10, 0, 25, 1100, 0)}
`

const ratMon = `# raça sintética de monstro
RaceNumber    = 2
Name          = "rat"
Article       = "a"
Outfit        = (21, 0-0-0-0)
Corpses       = 131, 131
Blood         = Blood
Experience    = 5
SummonCost    = 200
FleeThreshold = 5
Attack        = 8
Defend        = 4
Armor         = 1
Poison        = 0
LoseTarget    = 0
Strategy      = (100, 0, 0, 0)
Flags         = {KickBoxes}
Skills        = {(HitPoints, 20, 0, 20, 0, 0, 0),
                 (GoStrength, 70, 0, 70, 0, 0, 0),
                 (CarryStrength, 1000, 0, 1000, 0, 0, 0),
                 (FistFighting, 15, 15, 15, 50, 1100, 0)}
Talk          = {"Meep!"}
Inventory     = {(133, 2, 300)}
`

func monsterDb() string {
	return fmt.Sprintf("# monster.db sintético: raça x y z raio máximo regeneração\n2 %d %d %d 3 2 60\n0\n",
		nestPos[0], nestPos[1], nestPos[2])
}

func guideNpc() string {
	return fmt.Sprintf(`# NPC sintético
Name      = "Guide Synth"
Sex       = male
Race      = 1
Outfit    = (128, 20-30-40-50)
Home      = %s
Radius    = 2

Behaviour = {
ADDRESS,"hello$",! -> "Hello, %%N. Welcome to Synthtown."
ADDRESS,"hi$",!    -> "Hello, %%N."
ADDRESS,!          -> Idle
BUSY,"hello$",!    -> "Wait, %%N.", Queue
BUSY,!             -> NOP
VANISH,!           -> "Good bye."

"bye"              -> "Good bye, %%N.", Idle
"name"             -> "I am the guide of this synthetic town."
"job"              -> "I show newcomers around."
}
`, point(npcPos))
}

const houseAreasDat = `# houseareas.dat sintético
Synthtown = (1, "Synthtown", 10, 0)
`

func housesDat() string {
	var fields []string
	for x := houseX0; x <= houseX0+2; x++ {
		for y := houseY0; y <= houseY0+2; y++ {
			fields = append(fields, point([3]int{x, y, 7}))
		}
	}
	return fmt.Sprintf(`# houses.dat sintético
ID = 1
Name = "Synthetic Cottage"
Description = "A small synthetic house."
RentOffset = 0
Area = 1
GuildHouse = false
Exit = %s
Center = %s
Fields = {%s}
`, point(houseExit), point([3]int{houseX0 + 1, houseY0 + 1, 7}), strings.Join(fields, ", "))
}

// undisguise é o inverso de config.DisguisePassword: o texto que, lido do
// .tibia, vira a senha.
func undisguise(password string) string {
	out := []byte(password)
	for i := range out {
		for c := byte(33); c <= 126; c++ {
			s, err := config.DisguisePassword(string(c), config.PasswordKey[i:])
			if err == nil && s == string(password[i]) {
				out[i] = c
				break
			}
		}
	}
	return string(out)
}

func dotTibia() string {
	pw := undisguise(qmPassword)
	return fmt.Sprintf(`# .tibia sintético (os caminhos são relativos ao diretório do mundo)
BinPath     = "bin"
MapPath     = "map"
OrigMapPath = "origmap"
DataPath    = "dat"
MonsterPath = "mon"
NPCPath     = "npc"
UserPath    = "usr"
LogPath     = "log"
SavePath    = "save"
SHM         = 10011
DebugLevel  = 2
World       = %q
State       = public
Beat        = 50
QueryManager = {("127.0.0.1", %d, %q)}
`, worldName, qmPort, pw)
}

// Generate escreve o mundo sintético em dir (os diretórios são criados).
func Generate(dir string) error {
	files := map[string]string{
		".tibia":             dotTibia(),
		"dat/objects.srv":    objectsSrv(),
		"dat/conversion.lst": conversionLst(),
		"dat/map.dat":        mapDat(),
		"dat/moveuse.dat":    moveuseDat,
		"dat/circles.dat":    circlesDat(),
		"dat/monster.db":     monsterDb(),
		"dat/houseareas.dat": houseAreasDat,
		"dat/houses.dat":     housesDat(),
		"mon/human.mon":      humanMon,
		"mon/rat.mon":        ratMon,
		"npc/guide.npc":      guideNpc(),
	}
	for sx := sectorX0; sx <= sectorX1; sx++ {
		for sy := sectorY0; sy <= sectorY1; sy++ {
			// o mapa e o mapa original (ORIGMAPPATH), que os patches também
			// atualizam
			name := fmt.Sprintf("%04d-%04d-%02d.sec", sx, sy, sectorZ)
			files["map/"+name] = sector(sx, sy)
			files["origmap/"+name] = sector(sx, sy)
		}
	}
	// os diretórios que o servidor escreve começam vazios
	for _, d := range []string{"bin", "usr", "log", "save"} {
		files[d+"/.keep"] = ""
	}
	// os .usr ficam em USERPATH/NN/ (NN = id % 100); o servidor não cria
	// os diretórios (o original não tem mkdir), eles vêm com o mundo
	for n := 0; n < 100; n++ {
		files[fmt.Sprintf("usr/%02d/.keep", n)] = ""
	}
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// conversionLst é a conversão dos tipos antigos (grupo, número) que o
// código procura: o amuleto da perda (77/12) do TCreature::Damage.
func conversionLst() string { return fmt.Sprintf("77 12 %d\n", tAmuletLoss) }
