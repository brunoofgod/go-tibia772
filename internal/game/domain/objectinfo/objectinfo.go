// Package objectinfo: o que o jogo pergunta sobre os objetos do mapa:
// nome, peso, onde estão, quantos há de um tipo, quanto dinheiro, o troco,
// o que uma criatura carrega e o que ela alcança, campos livres, arremesso,
// spawn, fuga, luz e os direitos dos jogadores.
//
// Módulo game, camada domain (1: entidades e regras puras).
//
// Origem no binário original: info.c (as criaturas entram por
// Info.Creature). O mapeamento função a função está em specs/inventory/tracking.csv.
package objectinfo

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Log recebe as mensagens do original: Error é o error() e Print o print().
type Log interface {
	Error(text string)
	Print(level int32, text string)
}

// Info responde sobre os objetos de Store.
type Info struct {
	Store   *world.Store
	Catalog *item.Catalog
	Log     Log
	// CreatureName devolve o nome da criatura do objeto (GetCreature de
	// crmain.c, que ainda não existe aqui); ok = false se ela não existe.
	CreatureName func(obj world.Object) (name string, ok bool)
	// Creature é GetCreature(id) (crmain.c): nil se a criatura não existe.
	Creature func(id uint32) *Creature
	// IsPlayerObject diz se o objeto de criatura é de um jogador
	// (GetCreature(obj) existe e é TPlayer).
	IsPlayerObject func(obj world.Object) bool
	// Rand é o rand() do original (random de utils.c).
	Rand kernel.RandomSource
	// PlayerRights é GetPlayer(id) (crplayer.c, com o erro de uma criatura
	// que não é jogador) e o TPlayer.Rights dele; nil sem jogador.
	PlayerRights func(id uint32) *[NumRightBytes]byte
}

func (n Info) errorf(format string, args ...any) { n.Log.Error(fmt.Sprintf(format, args...)) }

// Pesos de objetos que não se levam mas que o jogo precisa pesar (os
// cadáveres e corpos que o jogador arrasta).
var fixedWeights = map[int32]int32{2904: 19500, 3458: 50000, 3510: 22800, 4311: 80000}

// Name devolve o nome do objeto, no plural quando há mais de um (moedas),
// com o líquido de um recipiente ou de uma poça ("a vial of water"). Uma
// criatura dá o nome dela.
//
// Não reproduzido: nomes com 50 bytes ou mais estouram o buffer do
// original.
//
// origin: GetName @0x0806df00 (info.c)
func (n Info) Name(obj world.Object) string {
	st := n.Store
	name := ""
	t := st.Type(obj)
	if t.IsCreature() {
		if s, ok := n.CreatureName(obj); ok {
			name = truncate(s, 49) // snprintf(…, 50, "%s", …)
		} else {
			n.errorf("GetName: Kreatur %d existiert nicht.\n", int32(st.CreatureID(obj)))
		}
	} else {
		if s, ok := t.Name(1); ok {
			name = s
		}
		if t.HasFlag(item.FlagLiquidContainer) {
			if l := st.Attribute(obj, item.InstanceContainerLiquidType); l != 0 {
				name += " of " + n.LiquidName(l)
			}
		}
		if st.Type(obj).HasFlag(item.FlagLiquidPool) {
			if l := st.Attribute(obj, item.InstancePoolLiquidType); l != 0 {
				name += " of " + n.LiquidName(l)
			}
		}
	}
	count := int32(1)
	if st.Type(obj).HasFlag(item.FlagCumulative) {
		count = int32(st.Attribute(obj, item.InstanceAmount))
	}
	return text.Plural(name, count)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Description devolve a descrição do tipo do objeto ("" sem descrição).
//
// origin: GetInfo @0x0806e100 (info.c)
func (n Info) Description(obj world.Object) (string, bool) {
	if !n.Store.Exists(obj) {
		n.errorf("GetInfo: \xdcbergebenes Objekt existiert nicht.\n")
		return "", false
	}
	return n.Store.Type(obj).Description()
}

// Weight devolve o peso do objeto (count unidades de um cumulativo; -1 =
// o Amount dele). Um objeto que não se leva pesa 0 (com erro), a não ser
// os corpos de fixedWeights.
//
// origin: GetWeight @0x0806e150 (info.c)
func (n Info) Weight(obj world.Object, count int32) int32 {
	st := n.Store
	if !st.Exists(obj) {
		n.errorf("GetWeight: \xdcbergebenes Objekt existiert nicht.\n")
		return 0
	}
	t := st.Type(obj)
	if !t.HasFlag(item.FlagTake) {
		if w, ok := fixedWeights[t.ID()]; ok {
			return w
		}
		n.errorf("GetWeight: Objekttyp %d ist nicht nehmbar.\n", t.ID())
		return 0
	}
	w := int32(t.Attribute(item.AttrWeight))
	if !t.HasFlag(item.FlagCumulative) {
		return w
	}
	if count == -1 {
		count = int32(st.Attribute(obj, item.InstanceAmount))
	}
	return w * count
}

// holds diz se o tipo guarda objetos dentro (container ou baú).
func holds(t item.ObjectType) bool {
	return t.HasFlag(item.FlagContainer) || t.HasFlag(item.FlagChest)
}

// RowWeight soma o peso de obj e dos objetos seguintes na lista, com o que
// têm dentro.
//
// origin: GetRowWeight @0x0806e2e0 (info.c)
func (n Info) RowWeight(obj world.Object) int32 {
	st := n.Store
	sum := int32(0)
	for ; obj != world.None; obj = st.Next(obj) {
		w := n.Weight(obj, -1)
		if holds(st.Type(obj)) {
			w += n.RowWeight(st.FirstInContainer(obj))
		}
		sum += w
	}
	return sum
}

// CompleteWeight é o peso do objeto com o que tem dentro.
//
// origin: GetCompleteWeight @0x0806e3f0 (info.c)
func (n Info) CompleteWeight(obj world.Object) int32 {
	w := n.Weight(obj, -1)
	if holds(n.Store.Type(obj)) {
		w += n.RowWeight(n.Store.FirstInContainer(obj))
	}
	return w
}

// CreatureID devolve a criatura que carrega o objeto (subindo pelos
// containers), ou 0 se ele está no chão.
//
// origin: GetObjectCreatureID @0x0806e490 (info.c)
func (n Info) CreatureID(obj world.Object) uint32 {
	st := n.Store
	if !st.Exists(obj) {
		n.errorf("GetObjectCreatureID: \xdcbergebenes Objekt existiert nicht.\n")
		return 0
	}
	for {
		t := st.Type(obj)
		if t.IsCreature() {
			return st.CreatureID(obj)
		}
		if t.ID() == item.MapContainer {
			return 0
		}
		obj = st.Container(obj)
	}
}

// BodyPosition devolve a posição do corpo (1–10) onde o objeto está,
// subindo pelos containers, ou 0 se ele está no chão.
//
// origin: GetObjectBodyPosition @0x0806e520 (info.c)
func (n Info) BodyPosition(obj world.Object) int32 {
	st := n.Store
	if !st.Exists(obj) {
		n.errorf("GetObjectBodyPosition: \xdcbergebenes Objekt existiert nicht.\n")
		return 0
	}
	for {
		id := st.Type(obj).ID()
		if id == item.MapContainer || (id >= 1 && id <= 10) {
			return id
		}
		obj = st.Container(obj)
	}
}

// RNum devolve a posição do objeto no container dele (0 = o primeiro).
//
// origin: GetObjectRNum @0x0806e5d0 (info.c)
func (n Info) RNum(obj world.Object) int32 {
	st := n.Store
	if !st.Exists(obj) {
		n.errorf("GetObjectRNum: \xdcbergebenes Objekt existiert nicht.\n")
		return 0
	}
	if st.Type(obj).ID() == item.MapContainer {
		n.errorf("GetObjectRNum: Objekt ist MapContainer.\n")
		return 0
	}
	k := int32(0)
	for o := st.FirstInContainer(st.Container(obj)); o != obj; o = st.Next(o) {
		if o == world.None {
			n.errorf("GetObjectRNum: Objekt liegt nicht in Container\n")
			return 0
		}
		k++
	}
	return k
}

// liquidNames e liquidColors são os líquidos 0–12 (o nome e a cor no
// cliente).
var (
	liquidNames = [...]string{"nothing", "water", "wine", "beer", "mud", "blood", "slime", "oil", "urine",
		"milk", "manafluid", "lifefluid", "lemonade"}
	liquidColors = [...]int32{0, 1, 7, 3, 3, 2, 4, 3, 5, 6, 7, 2, 5}
)

// LiquidName devolve o nome do líquido ("unknown" se não existe).
//
// origin: GetLiquidName @0x0806ea50 (info.c)
func (n Info) LiquidName(l uint32) string {
	if l < uint32(len(liquidNames)) {
		return liquidNames[l]
	}
	n.errorf("GetLiquidName: Ung\xfcltiger Fl\xfcssigkeitstyp %d\n", int32(l))
	return "unknown"
}

// LiquidColor devolve a cor do líquido no cliente (0 se não existe).
//
// origin: GetLiquidColor @0x0806eae0 (info.c)
func (n Info) LiquidColor(l uint32) int32 {
	if l < uint32(len(liquidColors)) {
		return liquidColors[l]
	}
	n.errorf("GetLiquidColor: Ung\xfcltiger Fl\xfcssigkeitstyp %d\n", int32(l))
	return 0
}

// Distance devolve a distância entre os dois objetos no mapa (a maior das
// diferenças em x e y), ou 2^31−1 se estão em andares diferentes.
//
// origin: ObjectDistance @0x0806eb50 (info.c)
func (n Info) Distance(a, b world.Object) int32 {
	st := n.Store
	if !st.Exists(a) || !st.Exists(b) {
		n.errorf("ObjectDistance: \xdcbergebene Objekte existieren nicht.\n")
		return 0x7fffffff
	}
	ax, ay, az := st.Coordinates(a)
	bx, by, bz := st.Coordinates(b)
	if az != bz {
		return 0x7fffffff
	}
	return max(abs(ax-bx), abs(ay-by))
}

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// TopObject devolve o objeto de cima do campo: o primeiro que não é chão
// nem fica embaixo ou em cima de tudo (BANK, CLIP, BOTTOM, TOP) e, com
// move, que não é criatura. O último objeto do campo vale sempre.
//
// origin: GetTopObject @0x0806edd0 (info.c)
func (n Info) TopObject(x, y, z int32, move bool) world.Object {
	st := n.Store
	obj := st.FirstObject(x, y, z)
	for obj != world.None {
		if st.Next(obj) == world.None {
			return obj
		}
		t := st.Type(obj)
		if !t.HasFlag(item.FlagBank) && !t.HasFlag(item.FlagClip) && !t.HasFlag(item.FlagBottom) &&
			!t.HasFlag(item.FlagTop) && !(move && t.IsCreature()) {
			return obj
		}
		obj = st.Next(obj)
	}
	return world.None
}

// CountInContainer devolve quantos objetos estão direto no container.
//
// origin: CountObjectsInContainer @0x0806f740 (info.c)
func (n Info) CountInContainer(con world.Object) int32 {
	st := n.Store
	if !st.Exists(con) {
		n.errorf("CountObjectsInContainer: Container existiert nicht.\n")
		return 0
	}
	k := int32(0)
	for o := st.FirstInContainer(con); o != world.None; o = st.Next(o) {
		k++
	}
	return k
}

// CountAll devolve quantos objetos há: obj e tudo dentro dele.
//
// origin: CountObjects(Object) @0x0806f7d0 (info.c)
func (n Info) CountAll(obj world.Object) int32 {
	st := n.Store
	if !st.Exists(obj) {
		return 0
	}
	k := int32(1)
	if st.Type(obj).HasFlag(item.FlagContainer) {
		for o := st.FirstInContainer(obj); o != world.None; o = st.Next(o) {
			k += n.CountAll(o)
		}
	}
	return k
}

// Count conta, de first em diante na lista (e dentro dos containers),
// os objetos do tipo t: a quantidade de um cumulativo, e só os com o
// líquido (recipiente) ou o número de chave value.
//
// QUIRK: dentro dos containers a busca usa value 0, não o value pedido.
//
// origin: CountObjects(Object, ObjectType, unsigned long) @0x0806f8a0 (info.c)
func (n Info) Count(first world.Object, t item.ObjectType, value uint32) int32 {
	st := n.Store
	if !st.Exists(first) {
		return 0
	}
	k := int32(0)
	for o := first; o != world.None; o = st.Next(o) {
		if st.Type(o).HasFlag(item.FlagContainer) {
			k += n.Count(st.FirstInContainer(o), t, 0)
		}
		if st.Type(o).ID() != t.ID() {
			continue
		}
		if t.HasFlag(item.FlagLiquidContainer) && st.Attribute(o, item.InstanceContainerLiquidType) != value {
			continue
		}
		if t.HasFlag(item.FlagKey) && st.Attribute(o, item.InstanceKeyNumber) != value {
			continue
		}
		if st.Type(o).HasFlag(item.FlagCumulative) {
			k += int32(st.Attribute(o, item.InstanceAmount))
		} else {
			k++
		}
	}
	return k
}

// Money soma o dinheiro de first em diante na lista (e dentro dos
// containers), em moedas de ouro.
//
// origin: CountMoney @0x0806fb40 (info.c)
func (n Info) Money(first world.Object) int32 {
	st := n.Store
	if !st.Exists(first) {
		return 0
	}
	coins := []struct {
		m     item.SpecialMeaning
		value int32
	}{{item.MeaningMoneyOne, 1}, {item.MeaningMoneyHundred, 100}, {item.MeaningMoneyTenThousand, 10000}}
	sum := int32(0)
	for o := first; o != world.None; o = st.Next(o) {
		for _, c := range coins {
			if st.Type(o).ID() == n.Catalog.SpecialObject(c.m).ID() {
				sum += int32(st.Attribute(o, item.InstanceAmount)) * c.value
			}
		}
		if st.Type(o).HasFlag(item.FlagContainer) {
			sum += n.Money(st.FirstInContainer(o))
		}
	}
	return sum
}

// Change calcula quantas moedas de 1, 100 e 10.000 usar para pagar amount
// com as que há (one, hundred, tenThousand, que são trocados pelo
// resultado). Um valor negativo é o troco a receber nessa moeda.
//
// QUIRK: com moedas pequenas que não bastam para o resto, usa uma moeda a
// mais da maior e devolve o troco nas menores; com poucas moedas da maior,
// usa todas e cobre o resto com as menores.
//
// origin: CalculateChange @0x0806fd70 (info.c)
func (n Info) Change(amount int32, one, hundred, tenThousand *int32) {
	n.Log.Print(3, fmt.Sprintf("Zahle %d mit %d/%d/%d M\xfcnzen...\n", amount, *one, *hundred, *tenThousand))
	if *tenThousand*10000+*hundred*100+*one < amount {
		n.errorf("CalculateChange: %d/%d/%d M\xfcnzen reichen nicht zur Bezahlung von %d.\n", *one, *hundred, *tenThousand, amount)
		return
	}
	q, rest := amount/10000, amount%10000
	if *hundred*100+*one < rest {
		*tenThousand = q + 1
		r := rest - 10000
		*hundred, *one = r/100, r%100
	} else {
		if *tenThousand < q {
			rest = amount - *tenThousand*10000
		} else {
			*tenThousand = q
		}
		q2, r2 := rest/100, rest%100
		switch {
		case *one < r2:
			*hundred, *one = q2+1, r2-100
		case *hundred < q2:
			*one = rest - *hundred*100
		default:
			*hundred, *one = q2, r2
		}
	}
	n.Log.Print(3, fmt.Sprintf("Verwende %d/%d/%d M\xfcnzen.\n", *one, *hundred, *tenThousand))
	if *tenThousand*10000+*hundred*100+*one != amount {
		n.errorf("CalculateChange: Fehlerhafte Berechnung: %d/%d/%d M\xfcnzen f\xfcr %d.\n", *one, *hundred, *tenThousand, amount)
	}
}

// Height soma a elevação dos objetos do campo com a flag HEIGHT (as pilhas
// sobre as quais se sobe).
//
// origin: GetHeight @0x0806ff60 (info.c)
func (n Info) Height(x, y, z int32) int32 {
	st := n.Store
	h := int32(0)
	for o := st.FirstObject(x, y, z); o != world.None; o = st.Next(o) {
		if t := st.Type(o); t.HasFlag(item.FlagHeight) {
			h += int32(t.Attribute(item.AttrElevation))
		}
	}
	return h
}
