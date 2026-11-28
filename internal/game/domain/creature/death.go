package creature

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// KnownCreature é uma entrada da lista das conexões que conhecem a
// criatura (communication.c): o estado (0: livre, 2: fora da vista), a
// criatura e a conexão.
//
// origin: TKnownCreature (communication.c)
type KnownCreature struct {
	State      int32
	CreatureID uint32
	Next       *KnownCreature
	Conn       any // a TConnection (opaca)
}

// DeathEnv é o que o destrutor pede ao resto do jogo: o que ainda não foi
// portado de operate.c (os que lançam devolvem o RESULT), o corpo (info.c),
// o mapa da criatura (cract.c) e as tarefas (crmove.c).
type DeathEnv interface {
	Catalog() *item.Catalog
	CreatePool(con world.Object, t item.ObjectType, liquid uint32) result.Result
	Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result)
	Delete(obj world.Object, count int32) result.Result
	Change(obj world.Object, attr item.InstanceAttribute, value uint32) result.Result
	Move(cr uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result
	BodyObject(id uint32, pos int32) world.Object // GetBodyObject (info.c)
	Random(min, max int32) int32                  // random (utils.c)
	Log(file, text string)                        // Log (writer.c)
	SaveInventory(c *Creature)                    // TPlayer::SaveInventory (só jogadores)
	DelOnMap(c *Creature)                         // TCreature::DelOnMap (cract.c)
	ToDoClear(c *Creature)                        // TCreature::ToDoClear (crmove.c)
	ConnectionLogout(c *Creature, delay int32)    // TConnection::Logout(delay, true)
}

// Os líquidos das poças de sangue (CreatePool) e os RESULT que não são
// registrados ao pôr a poça.
const (
	liquidBlood      = 5
	liquidSlime      = 6
	poolSilentNoRoom = result.Result(4)  // o campo não aceita a poça
	poolSilentPZ     = result.Result(31) // nem esta
	logoutDelay      = 30                // o Logout da conexão de um jogador apagado
	bodyFirst        = 1                 // as posições do corpo
	bodyLast         = 10
)

// Destroy é o destrutor de TCreature. Uma criatura morta deixa a poça de
// sangue (vermelho ou gosma, conforme a raça) e o cadáver (do sexo dela),
// num campo sem os campos mágicos se o cadáver é um; o cadáver de um
// jogador diz quem é e quem o matou; o inventário vai para o cadáver (tudo
// com LoseInventory 2, senão os containers e 1 em 10 das outras coisas) e
// o de um jogador que não perde tudo é gravado. Depois a criatura sai do
// mapa, das tarefas, da conexão (um jogador), da lista, do hash e das
// conexões que a conheciam, e os skills são destruídos.
//
// QUIRK: um RESULT ao pôr a poça (menos 4 e 31) só é registrado; um ao pôr
// o cadáver ou o inventário para o resto da morte (inclusive a gravação),
// e um ao apagar um campo só é registrado.
//
// origin: TCreature::~TCreature @0x0809f2a0 (crmain.c)
func (r *Registry) Destroy(c *Creature, env DeathEnv, races *Races) {
	if c.IsDead {
		r.blood(c, env, races)
		if res := r.corpse(c, env, races); res != result.NoError {
			r.errorf("TCreature::~TCreature: Kann Leiche/Inventory nicht ablegen (Exc %d, Pos [%d,%d,%d], %s).\n",
				res, c.Position.X, c.Position.Y, c.Position.Z, c.Name)
		}
	}
	if c.Object != world.None && r.Store.Exists(c.Object) {
		env.DelOnMap(c)
	}
	env.ToDoClear(c)
	if c.Type == TypePlayer && c.Connected {
		env.ConnectionLogout(c, logoutDelay)
	}
	r.DelInCrList(c)
	if c.ID != 0 {
		r.DelID(c)
	}
	for k := c.FirstKnowingConnection; k != nil; k = k.Next {
		if k.CreatureID != c.ID {
			r.errorf("TCreature::~TCreature: Verkettungsfehler bei Kreatur %d.\n", c.ID)
		}
		k.State = 0
	}
	c.Skills.Destroy()
}

// blood põe a poça de sangue da raça no campo da criatura.
func (r *Registry) blood(c *Creature, env DeathEnv, races *Races) {
	var liquid uint32
	switch races.Data[c.Race].Blood {
	case BloodRed:
		liquid = liquidBlood
	case BloodSlime:
		liquid = liquidSlime
	default:
		return
	}
	t := env.Catalog().SpecialObject(item.MeaningBloodPool)
	con := r.Store.MapContainerOf(c.Object)
	if res := env.CreatePool(con, t, liquid); res != result.NoError && res != poolSilentNoRoom && res != poolSilentPZ {
		r.errorf("TCreature::~TCreature: Kann Blutlache nicht setzen (Exc %d, Pos [%d,%d,%d]).\n",
			res, c.Position.X, c.Position.Y, c.Position.Z)
	}
}

// corpse põe o cadáver e o inventário; para no primeiro RESULT.
func (r *Registry) corpse(c *Creature, env DeathEnv, races *Races) result.Result {
	st, pos := r.Store, c.Position
	rd := &races.Data[c.Race]
	t := rd.FemaleCorpse
	if c.Sex == 1 {
		t = rd.MaleCorpse
	}
	if t.HasFlag(item.FlagMagicField) { // o cadáver é um campo: tira os outros
		for obj := st.FirstObject(pos.X, pos.Y, pos.Z); obj != world.None; {
			cur := obj
			obj = st.Next(cur)
			if st.Type(cur).HasFlag(item.FlagMagicField) {
				if res := env.Delete(cur, -1); res != result.NoError {
					r.errorf("TCreature::~TCreature: Exception %d beim L\xf6schen eines Feldes.\n", res)
				}
			}
		}
	}
	corpse, res := env.Create(st.MapContainer(pos.X, pos.Y, pos.Z), t, 0)
	if res != result.NoError {
		return res
	}
	env.Log("game", fmt.Sprintf("Tod von %s: LoseInventory=%d.\n", c.Name, c.LoseInventory))
	if c.Type == TypePlayer {
		help := "You recognize " + c.Name
		if c.Murderer != "" {
			if c.Sex == 1 {
				help += ". He "
			} else {
				help += ". She "
			}
			help += "was killed by " + c.Murderer
		}
		if res := env.Change(corpse, item.InstanceTextString, st.AddText(help)); res != result.NoError {
			return res
		}
	}
	if c.LoseInventory != 0 {
		for p := int32(bodyFirst); p <= bodyLast; p++ {
			obj := env.BodyObject(c.ID, p)
			if obj == world.None {
				continue
			}
			if c.LoseInventory == 2 || st.Type(obj).HasFlag(item.FlagContainer) || env.Random(0, 9) == 0 {
				if res := env.Move(0, obj, corpse, -1, false, world.None); res != result.NoError {
					return res
				}
			}
		}
	}
	if c.Type == TypePlayer && c.LoseInventory != 2 {
		env.SaveInventory(c)
	}
	return result.NoError
}
