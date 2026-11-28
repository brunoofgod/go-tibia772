package creature

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// AttackWave é uma onda de uma invasão: onde (com o espalhamento), a raça
// e quantos, o raio, quanto tempo vivem, a mensagem (texto dinâmico, 0:
// nenhuma) e os objetos que os monstros levam.
//
// origin: TAttackWave (crmain.c)
type AttackWave struct {
	Position           world.Point
	Spread             int32
	Race               int32 // -1: nenhuma
	MinCount, MaxCount int32
	Radius             int32
	Lifetime           int32 // em rodadas (0: para sempre)
	Message            uint32
	ExtraItems         []ItemData
}

// NewAttackWave é a onda vazia, como o construtor a deixa.
// origin: TAttackWave::TAttackWave @0x080a3ba0 (crmain.c)
func NewAttackWave() *AttackWave { return &AttackWave{Race: -1, Radius: 1<<31 - 1} }

// Destroy é o destrutor: a mensagem é apagada.
// origin: TAttackWave::~TAttackWave @0x080a3cc0 (crmain.c)
func (w *AttackWave) Destroy(st *world.Store) {
	if w.Message != 0 {
		st.DeleteText(w.Message)
	}
}

// RaidQueue é AttackWaveQueue: as ondas pela rodada em que atacam.
//
// origin: AttackWaveQueue, priority_queue<unsigned long, TAttackWave*> (crmain.c)
type RaidQueue = Heap[*AttackWave]

// RaidEnv é o que as invasões pedem ao resto do jogo.
type RaidEnv interface {
	Round() uint32
	Random(min, max int32) int32 // random (utils.c)
	Print(level int32, text string)
	// BroadcastMessage manda a todos (communication.c) o formato com um
	// argumento texto.
	BroadcastMessage(mode int32, format, arg string)
	SearchFreeField(x, y, z *int32, maxDist int32, house uint16, jump bool) bool // info.c
	// CreateMonster cria o monstro (crnonpl.c): nil se não deu.
	CreateMonster(race, x, y, z, home int32, master uint32, effect bool) *Creature
	BodyObject(id uint32, pos int32) world.Object    // info.c
	BodyContainer(id uint32, pos int32) world.Object // info.c
	Catalog() *item.Catalog
	// O que ainda vem de operate.c (o RESULT que lança, ou NOERROR).
	Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result)
	CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result)
	Delete(obj world.Object, count int32) result.Result
}

// As constantes das invasões.
const (
	raidBroadcast = 0x13 // o modo da mensagem
	raidBagPos    = 3    // a posição da mochila no corpo
	raidChance    = 999  // a probabilidade de um objeto vai de 0 a 999
)

// raidOwnCreate são as flags dos objetos que vão direto na mochila (os
// outros são criados na criatura, que acha o lugar).
var raidOwnCreate = [...]item.Flag{item.FlagWeapon, item.FlagShield, item.FlagBow, item.FlagThrow, item.FlagWand,
	item.FlagWearOut, item.FlagExpire, item.FlagExpireStop}

// ProcessRaids faz cada onda que já chegou: a mensagem, de MinCount a
// MaxCount monstros, cada um num campo livre fora da zona de proteção perto
// da posição (com o tempo de vida e o raio), e os objetos sorteados na
// mochila de um deles (criada se não há). Devolve o RESULT que o original
// lança (os que não são pegos).
//
// QUIRK: o formato da mensagem é "%s%" (o % sobra).
// QUIRK: um objeto que cai no chão (a criatura não aguenta o peso) é
// apagado; a falha ao criar na mochila para os objetos daquele tipo.
//
// origin: ProcessMonsterRaids @0x080a4a40 (crmain.c)
func (r *Registry) ProcessRaids(q *RaidQueue, env RaidEnv) result.Result {
	for q.N != 0 && q.Min().Key <= env.Round() {
		w := q.Min().Data
		q.DeleteMin(r.Log)
		env.Print(2, fmt.Sprintf("Angriff von Monstern der Rasse %d.\n", w.Race))
		if w.Message != 0 {
			text, _ := r.Store.Text(w.Message)
			env.BroadcastMessage(raidBroadcast, "%s%", text)
		}
		var monsters []*Creature
		for n := env.Random(w.MinCount, w.MaxCount); n > 0; n-- {
			x := w.Position.X + env.Random(-w.Spread, w.Spread)
			y := w.Position.Y + env.Random(-w.Spread, w.Spread)
			z := w.Position.Z
			if !env.SearchFreeField(&x, &y, &z, 1, 0, false) || r.Store.IsProtectionZone(x, y, z) {
				continue
			}
			m := env.CreateMonster(w.Race, x, y, z, 0, 0, true)
			if m == nil {
				continue
			}
			if w.Lifetime != 0 {
				m.LifeEndRound = env.Round() + uint32(w.Lifetime)
			}
			m.Radius = w.Radius
			monsters = append(monsters, m)
		}
		for k := range w.ExtraItems {
			if len(monsters) == 0 {
				break
			}
			if res := r.raidItem(&w.ExtraItems[k], monsters, env); res != result.NoError {
				return res
			}
		}
		w.Destroy(r.Store)
	}
	return result.NoError
}

// raidItem sorteia se o objeto vai e para qual monstro, e o põe na mochila
// dele.
func (r *Registry) raidItem(it *ItemData, monsters []*Creature, env RaidEnv) result.Result {
	st := r.Store
	if env.Random(0, raidChance) > it.Probability {
		return result.NoError
	}
	m := monsters[env.Random(0, int32(len(monsters))-1)]
	bag := env.BodyObject(m.ID, raidBagPos)
	if bag == world.None {
		var res result.Result
		t := env.Catalog().SpecialObject(item.MeaningInventoryContainer) // antes do corpo, como no original
		bag, res = env.Create(env.BodyContainer(m.ID, raidBagPos), t, 0)
		if res != result.NoError {
			r.errorf("ProcessMonsterRaids: Exception %d bei Rasse %d beim Erstellen des Rucksacks.\n", res, m.Race)
			return result.NoError
		}
	}
	amount := env.Random(1, it.Maximum)
	env.Print(2, fmt.Sprintf("Verteile %d Objekte vom Typ %d.\n", amount, it.Type.ID()))
	times := int32(1)
	if !it.Type.HasFlag(item.FlagCumulative) {
		times, amount = amount, 0
	}
	for j := int32(0); j < times; j++ {
		own := false
		for _, f := range raidOwnCreate {
			own = own || it.Type.HasFlag(f)
		}
		var obj world.Object
		var res result.Result
		if own {
			if obj, res = env.Create(bag, it.Type, 0); res != result.NoError {
				r.errorf("ProcessMonsterRaids: Exception %d bei Rasse %d, ggf. CarryStrength erh\xf6hen.\n", res, m.Race)
				break
			}
		} else if obj, res = env.CreateAtCreature(m.ID, it.Type, uint32(amount)); res != result.NoError {
			return res
		}
		if st.Type(st.Container(obj)).ID() == item.MapContainer {
			r.errorf("ProcessMonsterRaids: Objekt f\xe4llt auf die Karte. CarryStrength f\xfcr Rasse %d erh\xf6hen.\n", m.Race)
			if res := env.Delete(obj, -1); res != result.NoError {
				return res
			}
		}
	}
	if st.FirstInContainer(bag) == world.None {
		return env.Delete(bag, -1)
	}
	return result.NoError
}
