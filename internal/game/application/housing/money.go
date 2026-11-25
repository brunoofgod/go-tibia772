package housing

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Money tira dinheiro de um container (o depot onde o aluguel é pago).
type Money struct {
	Houses *house.Registry // Change, o Change de operate.c
	Store  *world.Store
	Info   objectinfo.Info
}

// DeleteCoins tira amount moedas do tipo t de con (e dos containers
// dentro dele) e devolve quanto faltou. Uma pilha maior que o que falta é
// diminuída (Change); as outras são apagadas, e a busca recomeça do
// primeiro objeto.
//
// origin: DeleteCoins @0x08062620 (houses.c)
func (m Money) DeleteCoins(con world.Object, t item.ObjectType, amount int32) int32 {
	st := m.Store
restart:
	if amount == 0 {
		return 0
	}
	for obj := st.FirstInContainer(con); obj != world.None; obj = st.Next(obj) {
		if st.Type(obj).ID() == t.ID() {
			a := int32(st.Attribute(obj, item.InstanceAmount))
			if a > amount {
				m.Houses.Change(obj, item.InstanceAmount, uint32(a-amount))
				return 0
			}
			amount -= a
			st.Delete(obj)
			goto restart
		}
		if st.Type(obj).HasFlag(item.FlagContainer) {
			if amount = m.DeleteCoins(obj, t, amount); amount == 0 {
				return 0
			}
		}
	}
	return amount
}

// DeleteMoney tira amount em ouro de con: calcula as moedas de cada valor
// (CalculateChange), tira as que entram e põe o troco.
//
// QUIRK: o troco em moedas de 10.000 (negativo) não é posto.
//
// origin: DeleteMoney @0x080627a0 (houses.c)
func (m Money) DeleteMoney(con world.Object, amount int32) {
	st, cat := m.Store, m.Info.Catalog
	count := func(mn item.SpecialMeaning) int32 {
		return m.Info.Count(st.FirstInContainer(con), cat.SpecialObject(mn), 0)
	}
	tenThousand := count(item.MeaningMoneyTenThousand)
	hundred := count(item.MeaningMoneyHundred)
	one := count(item.MeaningMoneyOne)
	m.Info.Change(amount, &one, &hundred, &tenThousand)
	settle := func(mn item.SpecialMeaning, n int32) {
		if n > 0 {
			m.DeleteCoins(con, cat.SpecialObject(mn), n)
		}
		if n < 0 {
			obj := st.Put(con, cat.SpecialObject(mn), 0)
			st.ChangeAttribute(obj, item.InstanceAmount, uint32(-n))
		}
	}
	settle(item.MeaningMoneyOne, one)
	settle(item.MeaningMoneyHundred, hundred)
	if tenThousand > 0 {
		m.DeleteCoins(con, cat.SpecialObject(item.MeaningMoneyTenThousand), tenThousand)
	}
}
