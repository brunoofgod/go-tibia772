package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Mais campos do TPlayer e da TPlayerData para a fatia 3e.
const (
	tpAttackDest = 0xe8 // TCombat.AttackDest
	tpLoggingOut = 0x298
	tpLogoutOK   = 0x299
	tpPZEarliest = 0x2a0
	tpGuild      = 0x320
	tpRank       = 0x33f
	tpTitle      = 0x35e
	tpRights     = 0x38d
	tpRequest    = 0x3c0 // Request, RequestTimestamp, RequestProcessingGamemaster
	pdSex        = 0xf38
	pdRights     = 0xf5a
	pdGuild      = 0xf66
	pdRank       = 0xf85
	pdTitle      = 0xfa4
	tlPoolSlots  = 12
	tlAvoid      = 212
	tlHouse      = 7
)

var tlSrv = tiSrv + `TypeID = 212
Name = "a fire"
Flags = {Avoid}
`

// Os Env da fatia 3e.
func (w *tpWorld) PlayerList() *[]*player.Player { return &w.list }
func (w *tpWorld) PlayerMutex() player.Locker    { return noLock{} }
func (w *tpWorld) SetInCrList(p *player.Player) {
	w.rec(map[string]any{"fn": "SetInCrList", "cr": w.addr[p]})
}

// online espelha a lista; um jogador repetido é a mesma entrada.
func (w *tpWorld) online() []*player.Online {
	var out []*player.Online
	seen := map[*player.Player]*player.Online{}
	for _, q := range w.list {
		if o := seen[q]; o != nil {
			out = append(out, o)
			continue
		}
		o := &player.Online{ID: q.ID, Name: q.Name, Data: q.Data, Request: q.Request,
			RequestProcessingGamemaster: q.RequestProcessingGamemaster}
		if c := w.conn[q]; c != 0 {
			o.Connection = c
		}
		seen[q] = o
		out = append(out, o)
	}
	return out
}
func (w *tpWorld) NotifyBuddies(id uint32, name string, online bool) {
	l := &player.List{Players: w.online(), Mutex: noLock{}, Log: w.plog}
	l.NotifyBuddies(id, name, online, w, tpSender{w})
}
func (w *tpWorld) CloseProcessedRequests(gm uint32) {
	on := w.online()
	l := &player.List{Players: on, Mutex: noLock{}, Log: w.plog}
	l.CloseProcessedRequests(gm, tpSender{w})
	for i, q := range w.list {
		q.Request = on[i].Request
	}
}
func (w *tpWorld) IncrementPlayersOnline() { w.rec(map[string]any{"fn": "IncrementPlayersOnline"}) }
func (w *tpWorld) DecrementPlayersOnline() { w.rec(map[string]any{"fn": "DecrementPlayersOnline"}) }
func (w *tpWorld) SendFinishRequest(gm *player.Player, name string) {
	c := w.conn[gm]
	if !gm.Connected {
		c = 0
	}
	w.rec(map[string]any{"fn": "SendFinishRequest", "conn": c, "name": fromLatin1(name)})
}
func (w *tpWorld) DeleteGamemasterRequest(name string) {
	w.rec(map[string]any{"fn": "DeleteGamemasterRequest", "name": fromLatin1(name)})
}
func (w *tpWorld) ToDoAttack(p *player.Player) result.Result {
	w.rec(map[string]any{"fn": "ToDoAttack", "cr": w.addr[p]})
	return popResult(&w.attackSeq)
}
func (w *tpWorld) ToDoStart(p *player.Player) result.Result {
	w.rec(map[string]any{"fn": "ToDoStart", "cr": w.addr[p]})
	return popResult(&w.startSeq)
}
func (w *tpWorld) ToDoClear(p *player.Player) {
	w.rec(map[string]any{"fn": "ToDoClear", "cr": w.addr[p]})
}
func (w *tpWorld) ToDoWait(p *player.Player, ms int32) {
	w.rec(map[string]any{"fn": "ToDoWait", "cr": w.addr[p], "ms": ms})
}
func (w *tpWorld) StopAttack(p *player.Player) {
	w.rec(map[string]any{"fn": "StopAttack", "combat": w.addr[p] + tpCombat, "delay": 0})
}
func (w *tpWorld) DistributeExperience(p *player.Player, exp int32) {
	w.rec(map[string]any{"fn": "DistributeExperiencePoints", "combat": w.addr[p] + tpCombat, "exp": uint32(exp)})
}
func (w *tpWorld) CreatureDeath(p *player.Player) {
	w.rec(map[string]any{"fn": "CreatureDeath", "cr": w.addr[p]})
}
func (w *tpWorld) IsInvited(house uint16, p *player.Player, since int32) bool {
	w.rec(map[string]any{"fn": "IsInvited", "house": house, "char": p.ID, "time": since})
	return w.houseInvited[fmt.Sprintf("%d:%d", house, p.ID)]
}
func (w *tpWorld) EnterGame(p *player.Player) {
	w.rec(map[string]any{"fn": "EnterGame", "conn": w.conn[p]})
}
func (w *tpWorld) IPAddress(p *player.Player) string {
	w.rec(map[string]any{"fn": "GetIPAddress", "conn": w.conn[p]})
	return w.ips[w.conn[p]]
}
func (w *tpWorld) ConnectionDie(p *player.Player) {
	w.rec(map[string]any{"fn": "Die", "conn": w.conn[p]})
}
func (w *tpWorld) Pool() *player.Pool { return w.pool }
func (w *tpWorld) LeaveAllChannels(id uint32) {
	w.rec(map[string]any{"fn": "LeaveAllChannels", "char": id})
}
func (w *tpWorld) SendInitGame(p *player.Player) {
	w.rec(map[string]any{"fn": "SendInitGame", "conn": w.conn[p], "char": p.ID})
}
func (w *tpWorld) SendRights(p *player.Player) {
	w.rec(map[string]any{"fn": "SendRights", "conn": w.conn[p]})
}
func (w *tpWorld) SendFullScreen(p *player.Player) {
	w.rec(map[string]any{"fn": "SendFullScreen", "conn": w.conn[p]})
}
func (w *tpWorld) SendBodyInventory(p *player.Player) {
	w.rec(map[string]any{"fn": "SendBodyInventory", "conn": w.conn[p], "char": p.ID})
}
func (w *tpWorld) SendAmbiente(p *player.Player) {
	w.rec(map[string]any{"fn": "SendAmbiente", "conn": w.conn[p]})
}

// tpSender são os envios da lista de jogadores, no formato dos stubs.
type tpSender struct{ w *tpWorld }

// connOf é a conexão opaca como o stub a registra (NULL é 0).
func connOf(conn any) any {
	if conn == nil {
		return 0
	}
	return conn
}

func (s tpSender) SendCloseRequest(conn any) {
	s.w.rec(map[string]any{"fn": "SendCloseRequest", "conn": connOf(conn)})
}
func (s tpSender) SendBuddyData(conn any, id uint32, name string, online bool) {
	s.w.rec(map[string]any{"fn": "SendBuddyData", "conn": connOf(conn), "id": id, "name": fromLatin1(name), "online": b01(online)})
}
func (s tpSender) SendBuddyStatus(conn any, id uint32, online bool) {
	s.w.rec(map[string]any{"fn": "SendBuddyStatus", "conn": connOf(conn), "id": id, "online": b01(online)})
}
func (s tpSender) SendTalk(conn any, id uint32, name string, mode int32, text string, data int32) {
	s.w.t.Fatalf("SendTalk inesperado")
}

type tlWorld struct {
	*tpSkillWorld
	pk     *tpPKWorld
	slotOf map[*player.Player]int // o slot do pool de cada um (-1: nenhum)
	crObj  map[string]any         // GetCreature(Object): objeto -> TCreature
	crPlay map[world.Object]bool  // os objetos de criatura de jogadores
	fields [][3]int32
}

func newTLWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tlWorld {
	t.Helper()
	sk := newTPSkillWorldSrv(t, emu, r, tlSrv)
	pk := &tpPKWorld{tpWorld: sk.tpWorld}
	pk.setup(r, false) // NotifyBuddies não aceita NULL na lista
	w := &tlWorld{tpSkillWorld: sk, pk: pk, slotOf: map[*player.Player]int{}, crObj: map[string]any{},
		crPlay: map[world.Object]bool{}}
	for _, fn := range []string{"_ZN9TCreature11SetInCrListEv", "_Z22IncrementPlayersOnlinev", "_Z22DecrementPlayersOnlinev",
		"_Z17SendFinishRequestP11TConnectionPc", "_Z23DeleteGamemasterRequestPc", "_ZN9TCreature10ToDoAttackEv",
		"_ZN9TCreature9ToDoStartEv", "_ZN9TCreature9ToDoClearEv", "_ZN9TCreature8ToDoWaitEi", "_ZN7TCombat10StopAttackEi",
		"_ZN7TCombat26DistributeExperiencePointsEm", "_ZN9TCreature5DeathEv", "_Z9IsInvitedtP7TPlayeri",
		"_ZN11TConnection9EnterGameEv", "_ZN11TConnection12GetIPAddressEv", "_ZN11TConnection3DieEv",
		"_Z16LeaveAllChannelsm", "_Z12SendInitGameP11TConnectionm", "_Z10SendRightsP11TConnection",
		"_Z14SendFullScreenP11TConnection", "_Z17SendBodyInventoryP11TConnectionm", "_Z12SendAmbienteP11TConnection",
		"_Z15SendBuddyStatusP11TConnectionmb", "_Z16SendCloseRequestP11TConnection", "_Z14SendCloseTradeP11TConnection",
		"_Z10SendResultP11TConnection6RESULT", "_Z22DecrementNewbiesOnlinev", "_Z11GetCreature6Object"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.info = &objectinfo.Info{Store: w.st, Catalog: w.cat, Log: w.plog,
		IsPlayerObject: func(obj world.Object) bool { return w.crPlay[obj] }}
	w.pool = &player.Pool{Log: w.plog, Thread: func() int32 { return selfPID }, Mutex: noLock{}}
	w.ips, w.houseInvited = map[uint32]string{}, map[string]bool{}
	// o mapa: chão, paredes, fogo, zonas de proteção e uma casa
	for k := 0; k < 30; k++ {
		x, y := 32000+r.Int32N(16), 32000+r.Int32N(16)
		con := w.mapCon(x, y)
		w.fields = append(w.fields, [3]int32{x, y, 7})
		if r.IntN(5) != 0 {
			w.put(con, 110)
		}
		if r.IntN(4) == 0 { // uma criatura: um jogador ou um monstro
			id := w.someID(r)
			cr := w.st.Put(con, w.cat.Type(item.CreatureContainer), id)
			o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), emuclient.Bytes(le32(int32(con))),
				emuclient.Bytes(le32(item.CreatureContainer)), int(id))
			if world.Object(o.OutInt(0)) != cr {
				t.Fatalf("SetObject: Go %d, original %d", cr, o.OutInt(0))
			}
			w.same("SetObject", o)
			if q := w.byID[id]; q != nil {
				w.crObj[strconv.Itoa(int(cr))], w.crPlay[cr] = w.addr[q], true
			} else if a, ok := w.creatures[fmt.Sprint(id)]; ok {
				w.crObj[strconv.Itoa(int(cr))] = a
			}
		}
		switch r.IntN(6) {
		case 0:
			w.put(con, tiStone) // UNPASS
		case 1:
			w.put(con, tlAvoid)
		}
		if r.IntN(3) == 0 {
			w.fieldFlags(con, world.FieldProtectionZone) // a zona de proteção
		}
		if r.IntN(4) == 0 {
			o := call(t, emu, "_Z10SetHouseIDiiit", int(x), int(y), 7, tlHouse)
			w.st.SetHouseID(x, y, 7, tlHouse)
			w.same("SetHouseID", o)
		}
	}
	slots := r.Perm(tlPoolSlots)
	for i, p := range w.players {
		a := w.addr[p]
		p.Position = world.Point{X: 32000 + r.Int32N(16), Y: 32000 + r.Int32N(16), Z: 7}
		w.write(a+tpPos, append(append(le32(p.Position.X), le32(p.Position.Y)...), le32(p.Position.Z)...))
		w.slotOf[p] = -1
		if r.IntN(5) != 0 {
			w.slotOf[p] = slots[i]
			d := &w.pool.Slots[slots[i]]
			*d = player.Data{CharacterID: p.ID, Locked: []int32{selfPID, selfPID, otherPID, 0}[r.IntN(4)],
				Sticky: []int32{0, 1, 2, 2, 3, 7}[r.IntN(6)], Sex: int32(r.IntN(2)),
				Name: []string{"Old Name", p.Name, ""}[r.IntN(3)], Guild: []string{"", "Red Rose", "The Long Guild Name Of Thirty!"}[r.IntN(3)],
				Rank: []string{"", "Member", "Leader"}[r.IntN(3)], Title: []string{"", "the Brave"}[r.IntN(2)]}
			for k := range d.Rights {
				d.Rights[k] = byte(r.IntN(256))
			}
			w.writeSlot(slots[i])
		}
		w.randomState(r, p)
	}
	w.pushQM()
	w.log.to = &w.plog.errors // daqui em diante, os erros do mapa na ordem dos outros
	return w
}

func (w *tlWorld) mapCon(x, y int32) world.Object {
	con := w.st.MapContainer(x, y, 7)
	w.same("GetMapContainer", call(w.t, w.emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, 7))
	return con
}

func (w *tlWorld) put(con world.Object, tp int32) {
	obj := w.st.Append(con, w.cat.Type(tp))
	o := call(w.t, w.emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), emuclient.Bytes(le32(int32(con))),
		emuclient.Bytes(le32(tp)))
	if world.Object(o.OutInt(0)) != obj {
		w.t.Fatalf("AppendObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("AppendObject", o)
}

func (w *tlWorld) fieldFlags(con world.Object, f byte) {
	acc := call(w.t, w.emu, "_Z12AccessObject6Object", emuclient.Bytes(le32(int32(con))))
	w.write(acc.EAX+0x1d, []byte{f})
	w.st.SetFieldFlags(con, f)
}

// writeSlot escreve no emulador os campos do slot k que TakeOver usa.
func (w *tlWorld) writeSlot(k int) {
	d := &w.pool.Slots[k]
	b := make([]byte, pdSize)
	put := func(off int, v int32) { binary.LittleEndian.PutUint32(b[off:], uint32(v)) }
	put(0, int32(d.CharacterID))
	put(pdLocked, d.Locked)
	put(pdSticky, d.Sticky)
	put(pdSex, d.Sex)
	copy(b[pdName:pdName+29], d.Name)
	copy(b[pdRights:], d.Rights[:])
	copy(b[pdGuild:pdGuild+30], d.Guild)
	copy(b[pdRank:pdRank+30], d.Rank)
	copy(b[pdTitle:pdTitle+30], d.Title)
	w.write(poolBase+uint32(k)*pdSize, b)
}

// randomState sorteia o pedido, o ataque, a zona de proteção e o logout
// de p.
func (w *tlWorld) randomState(r *rand.Rand, p *player.Player) {
	a := w.addr[p]
	p.Request, p.RequestTimestamp, p.RequestProcessingGamemaster = 0, r.Uint32N(5000), 0
	if r.IntN(2) == 0 {
		p.Request = 1 + r.Uint32N(50)
		if r.IntN(2) == 0 {
			p.RequestProcessingGamemaster = w.someID(r)
		}
	}
	w.write(a+tpRequest, append(append(le32(int32(p.Request)), le32(int32(p.RequestTimestamp))...),
		le32(int32(p.RequestProcessingGamemaster))...))
	p.AttackDest = 0
	if r.IntN(2) == 0 {
		p.AttackDest = w.someID(r)
	}
	w.write(a+tpAttackDest, le32(int32(p.AttackDest)))
	p.EarliestProtectionZoneRound = w.round - 2 + r.Uint32N(5)
	w.write(a+tpPZEarliest, le32(int32(p.EarliestProtectionZoneRound)))
	p.LoggingOut, p.LogoutAllowed = r.IntN(2) == 0, r.IntN(2) == 0
	w.write(a+tpLoggingOut, []byte{byte(b01(p.LoggingOut)), byte(b01(p.LogoutAllowed))})
	for _, rt := range []player.Right{player.RightInvulnerable, player.RightPremiumAccount, player.RightReadGamemasterChannel,
		player.RightEnterHouses, player.RightNoStatistics} {
		w.rights[fmt.Sprintf("%d:%d", p.ID, rt)] = r.IntN(4) == 0
	}
	w.houseInvited[fmt.Sprintf("%d:%d", tlHouse, p.ID)] = r.IntN(3) == 0
	for _, q := range []int32{101, 102, 103, 104, 105} { // as bênçãos
		v := int32(0)
		if r.IntN(3) == 0 {
			v = 1 + r.Int32N(3)
		}
		p.QuestValues[q] = v
		w.write(a+tpQuests+4*uint32(q), le32(v))
	}
	for _, nr := range []int{skill.NrLevel, skill.NrMagicLevel, skill.NrSword, skill.NrFishing, skill.NrHitpoints} {
		s := p.Skills.Skills[nr]
		s.Exp = []int32{0, 99, 1000, 4200, 123456, 1 << 30}[r.IntN(6)]
		w.write(w.skAddr[s]+48, le32(s.Exp))
	}
}

func (w *tlWorld) pushQM() {
	var rights, invited, houses []string
	for k, v := range w.rights {
		if v {
			rights = append(rights, k)
		}
	}
	for k := range w.invited {
		invited = append(invited, k)
	}
	for k, v := range w.houseInvited {
		if v {
			houses = append(houses, k)
		}
	}
	known := map[string]any{}
	for k, v := range w.known {
		known[k] = v
	}
	ips := map[string]any{}
	for k, v := range w.ips {
		ips[strconv.Itoa(int(k))] = v
	}
	ints := func(q []result.Result) []int32 {
		out := []int32{}
		for _, v := range q {
			out = append(out, int32(v))
		}
		return out
	}
	d := map[string]any{"CheckRight": rights, "GetCreatureID": w.creatures, "Invited": invited, "Known": known,
		"HouseInvited": houses, "IP": ips, "GetCreature": w.crObj, "ToDoAttackSeq": ints(w.attackSeq), "ToDoStartSeq": ints(w.startSeq)}
	for k, v := range w.qmExtra {
		d[k] = v
	}
	if err := w.emu.QMData(d); err != nil {
		w.t.Fatal(err)
	}
}

// compareAll confere a lista de jogadores, o pool e, de todos, os campos
// desta fatia.
func (w *tlWorld) compareAll(where string) {
	t := w.t
	t.Helper()
	if n := int(int32(w.u32(firstFree))); n != len(w.list) {
		t.Fatalf("%s: FirstFreePlayer Go %d, original %d", where, len(w.list), n)
	}
	for i, p := range w.list {
		if g := w.u32(call(t, w.emu, plVectorElem, uint32(playerList), int32(i)).EAX); g != w.addr[p] {
			t.Fatalf("%s: PlayerList[%d] Go %#x, original %#x", where, i, w.addr[p], g)
		}
	}
	for _, p := range w.players {
		a := w.addr[p]
		b, err := w.emu.Read(a, tpSize)
		if err != nil {
			t.Fatal(err)
		}
		u := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
		g := fmt.Sprint(cstr(b[tpName:tpName+30]), u(tpConn) != 0, b[tpLoggingOut], b[tpLogoutOK], cstr(b[tpIP:tpIP+16]), b[tpRights:tpRights+12],
			u(tpSex), cstr(b[tpGuild:tpGuild+31]), cstr(b[tpRank:tpRank+31]), cstr(b[tpTitle:tpTitle+31]),
			u(tpRequest), u(tpRequest+4), u(tpRequest+8), u(tpTradeObject), u(tpOldState))
		e := fmt.Sprint(p.Name, p.Connected, b01(p.LoggingOut), b01(p.LogoutAllowed), p.IPAddress, p.Rights[:], p.Sex, p.Guild,
			p.Rank, p.Title, p.Request, p.RequestTimestamp, p.RequestProcessingGamemaster, uint32(p.TradeObject), p.OldState)
		if g != e {
			t.Fatalf("%s: jogador %d Go %s, original %s (nome, conexão, logout, IP, direitos, sexo, guilda, pedido, troca, estado)",
				where, p.ID, e, g)
		}
		if k := w.slotOf[p]; k >= 0 {
			d := &w.pool.Slots[k]
			raw, err := w.emu.Read(poolBase+uint32(k)*pdSize, pdSize)
			if err != nil {
				t.Fatal(err)
			}
			if gs, gn := int32(binary.LittleEndian.Uint32(raw[pdSticky:])), cstr(raw[pdName:pdName+30]); gs != d.Sticky || gn != d.Name {
				t.Fatalf("%s: slot de %d Go %d/%q, original %d/%q (Sticky, nome)", where, p.ID, d.Sticky, d.Name, gs, gn)
			}
		}
		w.compareSkills(where, p)
	}
	for _, p := range w.players { // o índice
		o := call(t, w.emu, "_Z14GetCharacterIDPc", emuclient.Str(p.Name))
		if g := w.idx.CharacterID(p.Name); g != o.EAX {
			t.Fatalf("%s: GetCharacterID(%q) Go %d, original %d", where, p.Name, g, o.EAX)
		}
	}
	w.compareState(where)
}

func (w *tlWorld) op(r *rand.Rand, where string) {
	t := w.t
	p := w.players[r.IntN(len(w.players))]
	a := w.addr[p]
	switch r.IntN(12) {
	case 0: // SetInList (às vezes de quem já está)
		if slices.Contains(w.list, p) && r.IntN(3) != 0 {
			return
		}
		where += " SetInList"
		o := call(t, w.emu, "_ZN7TPlayer9SetInListEv", a)
		p.SetInList()
		w.sameAll(where, p, o)
	case 1: // DelInList (às vezes de quem não está)
		where += " DelInList"
		o := call(t, w.emu, "_ZN7TPlayer9DelInListEv", a)
		p.DelInList()
		w.sameAll(where, p, o)
	case 2:
		where += " ClearConnection"
		o := call(t, w.emu, "_ZN7TPlayer15ClearConnectionEv", a)
		p.ClearConnection()
		w.sameAll(where, p, o)
		delete(w.conn, p)
	case 3:
		w.attackSeq, w.startSeq = nil, nil
		if r.IntN(2) == 0 {
			w.attackSeq = []result.Result{[]result.Result{result.NoWay, result.OutOfRange, result.TargetLost}[r.IntN(3)]}
		} else if r.IntN(2) == 0 {
			w.startSeq = []result.Result{[]result.Result{result.NoWay, result.Exhausted}[r.IntN(2)]}
		}
		if len(w.attackSeq)+len(w.startSeq) > 0 && r.IntN(4) == 0 { // o ToDoStart depois da espera também falha
			w.startSeq = append(w.startSeq, result.TargetLost)
			if len(w.startSeq) == 1 {
				w.startSeq = []result.Result{result.TargetLost}
			}
		}
		w.pushQM()
		where += " IdleStimulus"
		o := call(t, w.emu, "_ZN7TPlayer12IdleStimulusEv", a)
		res := p.IdleStimulus()
		w.sameThrown(where, res, &o)
		w.sameAll(where, p, o)
	case 4, 5: // MovePossible
		f := w.fields[r.IntN(len(w.fields))]
		x, y := f[0], f[1]
		if r.IntN(8) == 0 {
			x, y = p.Position.X, p.Position.Y
		}
		exec, jump := r.IntN(3) != 0, r.IntN(4) == 0
		where += fmt.Sprintf(" MovePossible(%d,%d,7,%v,%v)", x, y, exec, jump)
		o := call(t, w.emu, "_ZN7TPlayer12MovePossibleEiiibb", a, int(x), int(y), 7, b01(exec), b01(jump))
		ok, res := p.MovePossible(x, y, 7, exec, jump)
		w.sameThrown(where, res, &o)
		if res == result.NoError && (o.EAX&0xff != 0) != ok {
			t.Fatalf("%s: Go %v, original %d", where, ok, o.EAX&0xff)
		}
		w.sameAll(where, p, o)
	case 6, 7: // TakeOver com uma conexão nova
		c := 0x9000 + uint32(r.IntN(1000))*16
		w.conn[p] = c
		w.ips[c] = []string{"host-1", "", "host-15-chars-x"}[r.IntN(3)]
		w.pushQM()
		where += " TakeOver"
		o := call(t, w.emu, "_ZN7TPlayer8TakeOverEP11TConnection", a, c)
		p.TakeOver()
		w.sameAll(where, p, o)
	case 8, 9:
		where += " Death"
		o := call(t, w.emu, "_ZN7TPlayer5DeathEv", a)
		p.Death()
		w.sameAll(where, p, o)
	case 10: // o estado muda
		w.randomState(r, p)
		if r.IntN(3) == 0 {
			w.setWorldType(int32(r.IntN(3)))
		}
		w.pushQM()
		return
	case 11: // uma troca aberta (TakeOver a cancela)
		q := w.players[r.IntN(len(w.players))]
		p.TradeObject, p.TradePartner = w.objs[r.IntN(3)], q.ID
		w.write(a+tpTradeObject, append(le32(int32(p.TradeObject)), le32(int32(q.ID))...))
		if q != p && r.IntN(2) == 0 {
			q.TradeObject, q.TradePartner = w.objs[r.IntN(3)], p.ID
			w.write(w.addr[q]+tpTradeObject, append(le32(int32(q.TradeObject)), le32(int32(p.ID))...))
		}
		return
	}
	w.compareAll(where)
}

// sameThrown confere o RESULT lançado (NOERROR: nenhum) e o tira de o.
func (w *tlWorld) sameThrown(where string, res result.Result, o *emuclient.Result) {
	w.t.Helper()
	if res == result.NoError {
		if o.Thrown != nil {
			w.t.Fatalf("%s: o original lançou %+v", where, o.Thrown)
		}
		return
	}
	if o.Thrown == nil || o.Thrown.Type != "_ZTI6RESULT" || o.ThrownText() != strconv.Itoa(int(res)) {
		w.t.Fatalf("%s: Go lança %d, original %+v", where, res, o.Thrown)
	}
	o.Thrown = nil
}

func TestTPlayerLifeAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 60
	if testing.Short() {
		worlds = 6
	}
	inShards(t, 3, worlds, 251, 252, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTLWorld(t, emu, r)
			w.compareAll(fmt.Sprintf("mundo %d início", k))
			for n := 0; n < 200; n++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
