package housing

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

const (
	rentPeriod  = 30 * 24 * 3600 // o aluguel paga 30 dias
	gracePeriod = 7 * 24 * 3600  // prazo depois do vencimento
	logName     = "houses"
)

// Textos das cartas deixadas no depot.
const (
	welcomeLetter = "Welcome!\n\nCongratulations on your choice\nfor house \"%s\".\nThe rent for the first month\n" +
		"has already been debited to your\ndepot. The next rent will be\npayable in thirty days.\nHave a good time in your new home!"
	transferLetter = "Warning!\n\nYou have not enough gold to pay\nthe price for house \"%s\".\nTherefore the transfer is cancelled."
	rentLetter     = "Warning!\n\nThe monthly rent of %d gold\nfor your house \"%s\"\nis payable. Have it available\n" +
		"within %d day%s, or you will\nlose this house."
)

// Rents são os leilões, as transferências e os aluguéis, feitos no início
// do jogo (InitHouses).
type Rents struct {
	Houses  *house.Registry
	Store   *world.Store
	Pool    *player.Pool
	Depots  player.Depots
	Cleanup *Cleanup
	Money   Money
	QM      port.HouseAuctions
	Owners  port.HouseDirectory // getHouseOwners
	// World é o nome do mundo (WorldName), nas linhas de SQL do log.
	World string
	// Now é o time() do original.
	Now func() int32
}

func (rt *Rents) errorf(format string, args ...any) {
	rt.Houses.Log.Error(fmt.Sprintf(format, args...))
}

func (rt *Rents) logf(format string, args ...any) {
	rt.Houses.Log.Log(logName, fmt.Sprintf(format, args...))
}

// letterText é o snprintf de 500 bytes do original.
func letterText(format string, args ...any) string {
	s := fmt.Sprintf(format, args...)
	if len(s) > 499 {
		s = s[:499]
	}
	return s
}

// emptyDepot apaga tudo o que está no armário.
func (rt *Rents) emptyDepot(box world.Object) {
	for o := rt.Store.FirstInContainer(box); o != world.None; o = rt.Store.FirstInContainer(box) {
		rt.Store.Delete(o)
	}
}

// letter põe no armário uma carta com o texto.
func (rt *Rents) letter(box world.Object, s string) {
	st := rt.Store
	n := st.AddText(s)
	obj := st.Put(box, rt.Money.Info.Catalog.SpecialObject(item.MeaningLetterStamped), 0)
	st.ChangeAttribute(obj, item.InstanceTextString, n)
}

// FinishAuctions entrega as casas dos leilões que terminaram: quem ganhou
// paga o lance e o primeiro aluguel do depot da cidade da casa e recebe
// uma carta de boas-vindas. Quem não tem o dinheiro é excluído dos
// leilões (banido) e a casa fica sem dono.
//
// QUIRK: a exclusão vale para toda casa com dono e PaidUntil 0, não só
// para as deste leilão.
//
// origin: FinishAuctions @0x080630a0 (houses.c)
func (rt *Rents) FinishAuctions() error {
	box := rt.Cleanup.depotBox()
	rt.logf("Bearbeite beendete Auktionen...\n")
	results, err := rt.QM.FinishAuctions(len(rt.Houses.Houses))
	if err != nil {
		rt.errorf("FinishAuctions: Kann Versteigerungen nicht ermitteln.\n")
		rt.Store.Delete(box)
		return nil
	}
	world := text.AddSlashes(rt.World)
	now := rt.Now()
	for _, a := range results {
		rt.logf("Auktion f\xfcr Haus %d beendet: Ersteigert von %s f\xfcr %d Gold.\n", a.HouseID, a.Name, a.Price)
		rt.logf("bei Reset: INSERT INTO HouseAssignments VALUES ('%s',%d,%d,%d);\n", world, a.HouseID, int32(a.CharacterID), a.Price)
		h := rt.Houses.House(a.HouseID)
		if h == nil {
			rt.errorf("FinishAuctions: Haus mit Nummer %d existiert nicht.\n", a.HouseID)
			continue
		}
		if h.OwnerID != 0 {
			rt.errorf("FinishAuctions: Haus mit Nummer %d geh\xf6rt schon Charakter %d.\n", a.HouseID, int32(h.OwnerID))
			continue
		}
		d := rt.Pool.Assign(a.CharacterID, false)
		if d == nil {
			rt.errorf("FinishAuctions: Kann keinen Slot f\xfcr Spielerdaten zuweisen.\n")
			continue
		}
		if err := rt.Depots.Load(d, h.DepotNr, box); err != nil {
			return err
		}
		if rt.Money.Info.Money(rt.Store.FirstInContainer(box)) >= int32(h.Rent)+a.Price {
			rt.logf("Ersteigerer hat gen\xfcgend Geld.\n")
			rt.Money.DeleteMoney(box, int32(h.Rent)+a.Price)
			rt.letter(box, letterText(welcomeLetter, h.Name))
			if err := rt.Depots.Save(d, h.DepotNr, box); err != nil {
				return err
			}
			h.OwnerID, h.OwnerName = a.CharacterID, a.Name
			h.LastTransition = now
			h.PaidUntil = now + rentPeriod
		} else {
			rt.logf("Ersteigerer hat nicht gen\xfcgend Geld.\n")
			h.OwnerID, h.OwnerName = a.CharacterID, a.Name
			h.PaidUntil = 0
		}
		rt.emptyDepot(box)
		rt.Pool.Release(d)
	}
	for i := range rt.Houses.Houses {
		h := &rt.Houses.Houses[i]
		if h.PaidUntil != 0 || h.OwnerID == 0 {
			continue
		}
		if rt.QM.ExcludeFromAuctions(h.OwnerID, true) != nil {
			rt.errorf("FinishAuctions: Kann Ersteigerer nicht verbannen.\n")
		}
		h.Clear()
	}
	rt.Store.Delete(box)
	return nil
}

// evict despeja a casa (as coisas vão para o depot do dono) e a marca
// para sair do banco.
func (rt *Rents) evict(h *house.House) error {
	if err := rt.Cleanup.CleanHouse(h, nil); err != nil {
		return err
	}
	h.Clear()
	h.Help = 1
	return nil
}

// CollectRents faz as transferências pedidas pelos donos, despeja as casas
// de contas não pagas, de personagens apagados e de ex-líderes de guilda,
// e cobra os aluguéis vencidos do depot (com carta de aviso no prazo, e
// despejo e exclusão dos leilões depois dele).
//
// origin: CollectRents @0x08063760 (houses.c)
func (rt *Rents) CollectRents() error {
	st, reg := rt.Store, rt.Houses
	box := rt.Cleanup.depotBox()
	for i := range reg.Houses {
		reg.Houses[i].Help = 0
	}
	rt.logf("Bearbeite freiwillige K\xfcndigungen...\n")
	transfers, err := rt.QM.TransferHouses(len(reg.Houses))
	if err != nil {
		rt.errorf("CollectRents: Kann K\xfcndigungen nicht ermitteln.\n")
		st.Delete(box)
		return nil
	}
	world := text.AddSlashes(rt.World)
	now := rt.Now()
	for _, tr := range transfers {
		if err := rt.transfer(box, tr, world, now); err != nil {
			return err
		}
	}
	free, err := rt.QM.EvictFreeAccounts(len(reg.Houses))
	if err != nil {
		rt.errorf("CollectRents: Kann Zahlungsdaten nicht ermitteln.\n")
		st.Delete(box)
		return nil
	}
	for _, e := range free {
		h := reg.House(e.HouseID)
		if h == nil {
			rt.errorf("CollectRents: Haus mit Nummer %d existiert nicht.\n", e.HouseID)
			continue
		}
		rt.logf("Account von Haus %d ist nicht mehr bezahlt.\n", e.HouseID)
		if e.OwnerID != h.OwnerID {
			rt.logf("... aber Haus wurde eben noch \xfcbertragen.\n")
			continue
		}
		if err := rt.evict(h); err != nil {
			return err
		}
	}
	deleted, err := rt.QM.EvictDeletedCharacters(len(reg.Houses))
	if err != nil {
		rt.errorf("CollectRents: Kann gel\xf6schte Charaktere nicht ermitteln.\n")
		st.Delete(box)
		return nil
	}
	for _, id := range deleted {
		h := reg.House(id)
		if h == nil {
			rt.errorf("CollectRents: Haus mit Nummer %d existiert nicht.\n", id)
			continue
		}
		rt.logf("Besitzer von Haus %d ist gel\xf6scht.\n", id)
		if err := rt.evict(h); err != nil {
			return err
		}
	}
	var guild []port.HouseEviction
	for i := range reg.Houses {
		if h := &reg.Houses[i]; h.GuildHouse && h.OwnerID != 0 {
			guild = append(guild, port.HouseEviction{HouseID: h.ID, OwnerID: h.OwnerID})
		}
	}
	if len(guild) > 0 {
		ex, err := rt.QM.EvictExGuildleaders(guild, len(deleted))
		if err != nil {
			rt.errorf("CollectRents: Kann Gildenr\xe4nge nicht ermitteln.\n")
			ex = nil
		}
		for _, id := range ex {
			h := reg.House(id)
			if h == nil {
				rt.errorf("CollectRents: Haus mit Nummer %d existiert nicht.\n", id)
				continue
			}
			rt.logf("Mieter von Gildenhaus %d ist kein Gildenf\xfchrer mehr.\n", id)
			if err := rt.evict(h); err != nil {
				return err
			}
		}
	}
	for i := range reg.Houses {
		if h := &reg.Houses[i]; h.Help == 1 && rt.QM.DeleteHouseOwner(h.ID) != nil {
			rt.errorf("CollectRents: Kann Haus %d nicht aus HouseOwners austragen.\n", h.ID)
		}
	}
	rt.logf("Treibe Mieten ein...\n")
	for i := range reg.Houses {
		h := &reg.Houses[i]
		if h.OwnerID == 0 || h.PaidUntil > now {
			continue
		}
		if err := rt.collect(box, h, now); err != nil {
			return err
		}
	}
	st.Delete(box)
	return nil
}

// transfer faz uma transferência pedida pelo dono: o comprador paga do
// depot dele (sem o dinheiro, recebe uma carta e a transferência é
// cancelada) e o vendedor recebe as moedas no dele; a casa é esvaziada
// se ninguém a recebe.
func (rt *Rents) transfer(box world.Object, tr port.HouseTransfer, world string, now int32) error {
	st := rt.Store
	h := rt.Houses.House(tr.HouseID)
	if h == nil {
		rt.errorf("CollectRents: Haus mit Nummer %d existiert nicht.\n", tr.HouseID)
		return nil
	}
	if tr.NewOwner != 0 && tr.Price > 0 {
		rt.logf("Verkaufe Haus %d an %d f\xfcr %d Gold.\n", tr.HouseID, int32(tr.NewOwner), tr.Price)
		d := rt.Pool.Assign(tr.NewOwner, false)
		if d == nil {
			rt.errorf("CollectRents: Kann keinen Slot f\xfcr Spielerdaten zuweisen (1a).\n")
			return nil
		}
		if err := rt.Depots.Load(d, h.DepotNr, box); err != nil {
			return err
		}
		if rt.Money.Info.Money(st.FirstInContainer(box)) < tr.Price {
			rt.logf("K\xe4ufer hat nicht gen\xfcgend Geld.\n")
			rt.letter(box, letterText(transferLetter, h.Name))
			if err := rt.Depots.Save(d, h.DepotNr, box); err != nil {
				return err
			}
			rt.emptyDepot(box)
			rt.Pool.Release(d)
			rt.logf("bei Reset: UPDATE HouseOwners SET Termination=null,NewOwner=null,Accepted=0,Price=null "+
				"WHERE World='%s' AND HouseID=%d;\n", world, tr.HouseID)
			_ = rt.QM.CancelHouseTransfer(tr.HouseID) // o original não confere
			return nil
		}
		rt.Money.DeleteMoney(box, tr.Price)
		if err := rt.Depots.Save(d, h.DepotNr, box); err != nil {
			return err
		}
		rt.emptyDepot(box)
		rt.Pool.Release(d)
		if d = rt.Pool.Assign(h.OwnerID, false); d == nil {
			rt.errorf("CollectRents: Kann keinen Slot f\xfcr Spielerdaten zuweisen (1b).\n")
			return nil
		}
		if err := rt.Depots.Load(d, h.DepotNr, box); err != nil {
			return err
		}
		rt.payOut(box, tr.Price)
		if err := rt.Depots.Save(d, h.DepotNr, box); err != nil {
			return err
		}
		rt.emptyDepot(box)
		rt.Pool.Release(d)
	}
	rt.logf("R\xe4ume Haus %d von %d.\n", tr.HouseID, int32(h.OwnerID))
	if tr.NewOwner == 0 {
		if err := rt.Cleanup.CleanHouse(h, nil); err != nil {
			return err
		}
	}
	h.Clear()
	h.Help = 1
	if tr.NewOwner == 0 {
		rt.logf("bei Reset: UPDATE HouseOwners SET Termination=%d,NewOwner=null,Accepted=0,Price=0 "+
			"WHERE World='%s' AND HouseID=%d;\n", now, world, tr.HouseID)
		return nil
	}
	rt.logf("\xdcbertrage Haus %d an %d.\n", tr.HouseID, int32(tr.NewOwner))
	h.OwnerID, h.LastTransition, h.OwnerName = tr.NewOwner, now, tr.Name
	rt.logf("bei Reset: UPDATE HouseOwners SET Termination=%d,NewOwner=%d,Accepted=1,Price=%d "+
		"WHERE World='%s' AND HouseID=%d;\n", now, int32(tr.NewOwner), tr.Price, world, tr.HouseID)
	return nil
}

// payOut põe amount em moedas no armário: as de 10.000 em pilhas de até
// 100, depois as de 100 e as de 1.
func (rt *Rents) payOut(box world.Object, amount int32) {
	st, cat := rt.Store, rt.Money.Info.Catalog
	put := func(m item.SpecialMeaning, n int32) {
		obj := st.Put(box, cat.SpecialObject(m), 0)
		st.ChangeAttribute(obj, item.InstanceAmount, uint32(n))
	}
	for amount > 9999 {
		n := min(amount/10000, 100)
		put(item.MeaningMoneyTenThousand, n)
		amount -= n * 10000
	}
	if amount > 99 {
		put(item.MeaningMoneyHundred, amount/100)
	}
	if amount%100 > 0 {
		put(item.MeaningMoneyOne, amount%100)
	}
}

// collect cobra o aluguel vencido da casa h.
func (rt *Rents) collect(box world.Object, h *house.House, now int32) error {
	rt.logf("Treibe Miete f\xfcr Haus %d von %d ein.\n", h.ID, int32(h.OwnerID))
	deadline := max(h.PaidUntil+gracePeriod, rt.Houses.PaymentExtension)
	d := rt.Pool.Assign(h.OwnerID, false)
	if d == nil {
		rt.errorf("CollectRents: Kann keinen Slot f\xfcr Spielerdaten zuweisen (2).\n")
		return nil
	}
	if err := rt.Depots.Load(d, h.DepotNr, box); err != nil {
		return err
	}
	switch {
	case rt.Money.Info.Money(rt.Store.FirstInContainer(box)) >= int32(h.Rent):
		rt.logf("Mieter hat gen\xfcgend Geld.\n")
		rt.Money.DeleteMoney(box, int32(h.Rent))
		if err := rt.Depots.Save(d, h.DepotNr, box); err != nil {
			return err
		}
		h.PaidUntil += rentPeriod
	case now < deadline:
		rt.logf("Mieter erh\xe4lt Mahnung.\n")
		days := (deadline-now-3600)/86400 + 1
		plural := "s"
		if days == 1 {
			plural = ""
		}
		rt.letter(box, letterText(rentLetter, int32(h.Rent), h.Name, days, plural))
		if err := rt.Depots.Save(d, h.DepotNr, box); err != nil {
			return err
		}
	default:
		rt.logf("Mieter wird hinausgeworfen.\n")
		if rt.QM.ExcludeFromAuctions(h.OwnerID, false) != nil {
			rt.errorf("CollectRents: Kann Mieter nicht verbannen.\n")
		}
		if err := rt.Cleanup.CleanHouse(h, d); err != nil {
			return err
		}
		h.Clear()
	}
	rt.emptyDepot(box)
	rt.Pool.Release(d)
	return nil
}

// StartAuctions põe em leilão as casas sem dono que ainda não estão (e
// que podem ser leiloadas) e acerta a lista de donos do banco: tira as
// que ficaram sem dono, põe as novas e atualiza as que mudaram.
//
// QUIRK: uma casa sem dono cujo registro no banco difere é tirada e
// depois "atualizada" com o dono 0.
//
// origin: StartAuctions @0x08064b30 (houses.c)
func (rt *Rents) StartAuctions() {
	reg := rt.Houses
	rt.logf("Starte neue Versteigerungen...\n")
	for i := range reg.Houses {
		reg.Houses[i].Help = 0
	}
	running, err := rt.QM.GetAuctions(len(reg.Houses))
	if err != nil {
		rt.errorf("StartAuctions: Kann laufende Versteigerungen nicht ermitteln.\n")
		return
	}
	for _, id := range running {
		if h := reg.House(id); h != nil {
			h.Help = 1
		} else {
			rt.errorf("StartAuctions: Haus mit Nummer %d existiert nicht (1).\n", id)
		}
	}
	world := text.AddSlashes(rt.World)
	for i := range reg.Houses {
		h := &reg.Houses[i]
		if h.OwnerID != 0 || h.Help != 0 || h.NoAuction {
			continue
		}
		rt.logf("Trage Haus %d zur Versteigerung ein.\n", h.ID)
		rt.logf("bei Reset: DELETE FROM Auctions WHERE World='%s' AND HouseID=%d;\n", world, h.ID)
		if rt.QM.StartAuction(h.ID) != nil {
			rt.errorf("StartAuctions: Kann Haus %d nicht zur Versteigerung eintragen.\n", h.ID)
		}
	}
	for i := range reg.Houses {
		reg.Houses[i].Help = 0
	}
	owners, err := rt.Owners.GetHouseOwners(len(reg.Houses))
	if err != nil {
		rt.errorf("StartAuctions: Kann eingetragene vermietete H\xe4user nicht ermitteln.\n")
		return
	}
	for _, o := range owners {
		h := reg.House(o.HouseID)
		if h == nil {
			rt.errorf("StartAuctions: Haus mit Nummer %d existiert nicht (2).\n", o.HouseID)
			continue
		}
		h.Help = 1
		if o.OwnerID != h.OwnerID || o.PaidUntil != h.PaidUntil {
			h.Help = 2
		}
	}
	rt.logf("Aktualisiere Liste der Mieter...\n")
	for i := range reg.Houses {
		h := &reg.Houses[i]
		if h.OwnerID == 0 && h.Help != 0 {
			rt.logf("Trage nicht mehr vermietetes Haus %d aus.\n", h.ID)
			if rt.QM.DeleteHouseOwner(h.ID) != nil {
				rt.errorf("StartAuctions: Kann nicht mehr vermietetes Haus %d nicht austragen.\n", h.ID)
			}
		}
		if h.OwnerID != 0 && h.Help == 0 {
			rt.logf("Trage vermietetes Haus %d ein.\n", h.ID)
			if rt.QM.InsertHouseOwner(h.ID, h.OwnerID, h.PaidUntil) != nil {
				rt.errorf("StartAuctions: Kann vermietetes Haus %d nicht eintragen.\n", h.ID)
			}
		}
		if h.Help == 2 {
			rt.logf("Aktualisiere vermietetes Haus %d.\n", h.ID)
			if rt.QM.UpdateHouseOwner(h.ID, h.OwnerID, h.PaidUntil) != nil {
				rt.errorf("StartAuctions: Kann Daten des vermieteten Hauses %d nicht aktualisieren.\n", h.ID)
			}
		}
	}
}
