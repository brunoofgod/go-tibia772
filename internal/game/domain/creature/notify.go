package creature

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// A criatura no mapa e os avisos que ela recebe (cract.c): pôr e tirar o
// objeto dela, andar (a tela do jogador, os containers abertos, a troca e
// o próximo passo), girar, sumir, aparecer, mudar o inventário e ver o
// alvo se mexer.

// NotifyEnv é o que os avisos pedem, além da execução: o campo de login e
// as casas (info.c, map.c, houses.c), criar o objeto (operate.c), o Beat,
// as janelas e a troca do TPlayer, e o que vai ao cliente (sending.c).
type NotifyEnv interface {
	ExecEnv
	SearchLoginField(x, y, z *int32, maxDist int32, player bool) bool
	IsHouse(x, y, z int32) bool
	HouseID(x, y, z int32) uint16
	ExitPosition(house uint16, x, y, z *int32) // GetExitPosition (houses.c)
	Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result)
	Beat() int32
	OpenContainer(p *Creature, window int32) world.Object // TPlayer::GetOpenContainer
	SetOpenContainer(p *Creature, window int32, con world.Object)
	RejectTrade(p *Creature)      // TPlayer::RejectTrade
	PlayerCheckState(p *Creature) // TPlayer::CheckState
	ConnectionLogout(c *Creature, delay int32)
	AnnounceChangedCreature(id uint32, kind int32) // crmain.c
	// À conexão de c (sending.c).
	SendRow(c *Creature, direction int32)
	SendFloors(c *Creature, up bool)
	SendFullScreen(c *Creature)
	SendCloseContainer(c *Creature, window int32)
	SendCloseTrade(c *Creature)
	SendPlayerSkills(c *Creature)
	SendPlayerData(c *Creature)
}

const (
	loginSearchDistance = 1
	openContainers      = 16
	tradeCancelledMode  = 0x17
	deleteLogoutDelay   = 30
	moveStimulusKind    = 2   // CreatureMoveStimulus: a criatura andou
	moveStimulusWait    = 200 // o ataque espera o alvo
	nrGoStrengthSkill   = 4
	announceSpeed       = 4 // AnnounceChangedCreature: a velocidade
	diagonalFactor      = 3
	millisecond         = 1000
	maxSkillNumber      = 24
	skillModSign        = 0x8000 // SKILLMODIFICATION é de 16 bits com sinal
)

// SetOnMap põe o objeto da criatura no mapa, no campo de login mais perto
// (de uma casa, a saída; senão o início). Sem o container do campo, o erro
// e falso; um erro do Create é registrado, o jogador o recebe, e falso.
// origin: TCreature::SetOnMap @0x080beed0 (cract.c)
func (r *Registry) SetOnMap(c *Creature, env NotifyEnv) bool {
	p := &c.Position
	player := c.Type == TypePlayer
	if !env.SearchLoginField(&p.X, &p.Y, &p.Z, loginSearchDistance, player) {
		found := false
		if env.IsHouse(p.X, p.Y, p.Z) {
			env.ExitPosition(env.HouseID(p.X, p.Y, p.Z), &p.X, &p.Y, &p.Z)
			found = env.SearchLoginField(&p.X, &p.Y, &p.Z, loginSearchDistance, c.Type == TypePlayer)
		}
		if !found {
			*p = c.Start
		}
	}
	con := env.MapContainerAt(p.X, p.Y, p.Z)
	if con == world.None {
		r.errorf("TCreature::SetOnMap: Kartencontainer f\xfcr Punkt [%d,%d,%d] existiert nicht.\n", p.X, p.Y, p.Z)
		return false
	}
	if _, res := env.Create(con, env.Catalog().Type(typeCreature), c.ID); res != result.NoError {
		r.errorf("TCreature::SetOnMap: Kann Kreatur nicht setzen ([%d,%d,%d] - Exception %d).\n", p.X, p.Y, p.Z, res)
		c.Object = world.None
		if c.Type == TypePlayer {
			env.SendResult(c, res)
		}
		return false
	}
	return true
}

// DelOnMap tira o objeto da criatura do mapa; um erro do Delete é
// registrado e dá falso.
// origin: TCreature::DelOnMap @0x080bf130 (cract.c)
func (r *Registry) DelOnMap(c *Creature, env NotifyEnv) bool {
	if c.Object == world.None {
		return true
	}
	obj := c.Object
	c.Object = world.None
	if res := env.Delete(obj, -1); res != result.NoError {
		r.errorf("TCreature::DelOnMap: Error Deleting CreatureObject: %d\n", res)
		return false
	}
	return true
}

// NotifyGo é o aviso de que a criatura andou: a posição vai para a do
// objeto (o jogador recebe as linhas, os andares ou a tela toda); o
// jogador fecha os containers que ficaram longe e perde a troca que ficou
// longe; e o próximo passo espera o chão (três vezes na diagonal) pela
// velocidade, em Beats inteiros.
// origin: TCreature::NotifyGo @0x080c0a80 (cract.c)
func (r *Registry) NotifyGo(c *Creature, env NotifyEnv) {
	p := &c.Position
	nx, ny, nz := env.ObjectCoordinates(c.Object)
	old := *p
	dx, dy, dz := nx-p.X, ny-p.Y, nz-p.Z
	diagonal := dz == 0 && dx != 0 && dy != 0
	r.MoveChain(c, nx, ny)
	if c.Type == TypePlayer && c.Connected {
		r.notifyScreen(c, dx, dy, dz, env)
	} else {
		p.X, p.Y, p.Z = p.X+dx, p.Y+dy, p.Z+dz
	}
	if c.Type == TypePlayer {
		r.notifyContainers(c, old, env)
		r.notifyTrade(c, env)
	}
	st := r.Store
	ground := st.FirstObject(p.X, p.Y, p.Z)
	for !st.Type(ground).HasFlag(item.FlagBank) && ground != world.None {
		ground = st.Next(ground)
	}
	if ground == world.None {
		r.errorf("TCreature::NotifyGo: Auf Feld [%d,%d,%d] befindet sich kein Bank.\n", p.X, p.Y, p.Z)
		return
	}
	wp := int32(st.Type(ground).Attribute(item.AttrWaypoints))
	if diagonal {
		wp *= diagonalFactor
	}
	beat := env.Beat()
	t := wp * millisecond / c.Speed(r.Log)
	c.EarliestWalkTime = env.Milliseconds() + uint32((beat+t-1)/beat*beat)
}

// notifyScreen leva a posição do jogador até a nova: um passo (com um
// andar) vai linha a linha; mais longe, a tela toda.
func (r *Registry) notifyScreen(c *Creature, dx, dy, dz int32, env NotifyEnv) {
	p := &c.Position
	if absInt32(dz) > 1 || absInt32(dx) > 1 || absInt32(dy) > 1 {
		p.X, p.Y, p.Z = p.X+dx, p.Y+dy, p.Z+dz
		env.SendFullScreen(c)
		return
	}
	switch dz {
	case 1: // desce: a tela anda uma diagonal para cima
		p.Z++
		p.X--
		p.Y--
		dx, dy = dx+1, dy+1
		env.SendFloors(c, false)
	case -1:
		p.Z--
		p.X++
		p.Y++
		dx, dy = dx-1, dy-1
		env.SendFloors(c, true)
	}
	for ; dx > 0; dx-- {
		p.X++
		env.SendRow(c, 1)
	}
	for ; dx < 0; dx++ {
		p.X--
		env.SendRow(c, 3)
	}
	for ; dy > 0; dy-- {
		p.Y++
		env.SendRow(c, 2)
	}
	for ; dy < 0; dy++ {
		p.Y--
		env.SendRow(c, 0)
	}
}

// notifyContainers fecha os containers abertos que sumiram (com o erro) ou
// ficaram fora de alcance.
func (r *Registry) notifyContainers(c *Creature, old world.Point, env NotifyEnv) {
	for i := int32(0); i < openContainers; i++ {
		con := env.OpenContainer(c, i)
		if con == world.None {
			continue
		}
		if !r.Store.Exists(con) {
			r.errorf("TCreature::NotifyGo: OpenContainer existiert nicht. (%s, [%d,%d,%d]->[%d,%d,%d])\n",
				c.Name, old.X, old.Y, old.Z, c.Position.X, c.Position.Y, c.Position.Z)
		} else if env.ObjectAccessible(c.ID, con, actionRange) {
			continue
		}
		env.SetOpenContainer(c, i, world.None)
		env.SendCloseContainer(c, i)
	}
}

// notifyTrade cancela a troca se o objeto ficou longe ou o parceiro sumiu,
// ficou longe ou fora da vista.
func (r *Registry) notifyTrade(c *Creature, env NotifyEnv) {
	obj, partner := env.PlayerTrade(c)
	if obj == world.None {
		return
	}
	p := env.GetPlayer(partner)
	if !r.Store.Exists(obj) {
		r.errorf("TCreature::NotifyGo: Handelsobjekt existiert nicht mehr.\n")
		r.errorf("# H\xe4ndler %s an [%d,%d,%d]\n", c.Name, c.Position.X, c.Position.Y, c.Position.Z)
		if p != nil {
			r.errorf("# Partner %s an [%d,%d,%d]\n", p.Name, p.Position.X, p.Position.Y, p.Position.Z)
		}
	}
	if p != nil && env.ObjectAccessible(c.ID, obj, actionRange) && env.ObjectDistance(c.Object, p.Object) <= tradeDistance &&
		env.ThrowPossible(c.Position.X, c.Position.Y, c.Position.Z, p.Position.X, p.Position.Y, p.Position.Z, 0) {
		return
	}
	env.SendCloseTrade(c)
	env.SendMessage(c, tradeCancelledMode, "Trade cancelled.")
	env.RejectTrade(c)
}

// NotifyTurn vira a criatura para obj: o x manda, depois o y; no mesmo
// campo, não muda.
// origin: TCreature::NotifyTurn @0x080c10d0 (cract.c)
func (r *Registry) NotifyTurn(c *Creature, obj world.Object, env NotifyEnv) {
	x, y, _ := env.ObjectCoordinates(obj)
	dx, dy := x-c.Position.X, y-c.Position.Y
	switch {
	case dx > 0:
		c.Direction = 1
	case dx < 0:
		c.Direction = 3
	case dy < 0:
		c.Direction = 0
	case dy > 0:
		c.Direction = 2
	}
}

// NotifyDelete é o aviso de que a criatura sumiu: o jogador conectado sai
// (em 30 s) e perde a troca; ela sai da cadeia do campo.
// origin: TCreature::NotifyDelete @0x080c1160 (cract.c)
func (r *Registry) NotifyDelete(c *Creature, env NotifyEnv) {
	if c.Type == TypePlayer {
		if c.Connected {
			env.ConnectionLogout(c, deleteLogoutDelay)
			c.LoggingOut = true
		}
		if c.Type == TypePlayer {
			env.RejectTrade(c)
		}
	}
	r.DeleteChain(c)
}

// NotifyCreate é o aviso de que a criatura apareceu: entra na cadeia.
// origin: TCreature::NotifyCreate @0x080c11d0 (cract.c)
func (r *Registry) NotifyCreate(c *Creature) {
	r.InsertChain(c, 0, 0)
}

// NotifyChangeInventory refaz as armas e, num jogador, os bônus das roupas
// no corpo (SKILLBOOST na posição certa): cada skill que mudou; a
// velocidade é anunciada; a ilusão some com um bônus (e o temporizador
// para) e volta sem ele (se não há temporizador). O jogador recebe os
// skills (se algo mudou) e os dados.
// origin: TCreature::NotifyChangeInventory @0x080c1200 (cract.c)
func (r *Registry) NotifyChangeInventory(c *Creature, env NotifyEnv) {
	if c.Object == world.None {
		return
	}
	st := r.Store
	if !st.Exists(c.Object) {
		r.errorf("TCreature::NotifyChangeInventory: Kreatur-Objekt existiert nicht.\n")
		r.errorf("# Kreatur: %s, Position: %d/%d/%d.\n", c.Name, c.Position.X, c.Position.Y, c.Position.Z)
		return
	}
	r.CheckCombatValues(c, env)
	if c.Type != TypePlayer {
		return
	}
	var boost [maxSkillNumber + 1]int32
	for pos := int32(firstBodyPosition); pos <= lastBodyPosition; pos++ {
		obj := env.BodyObject(c.ID, pos)
		if obj == world.None || !st.Type(obj).HasFlag(item.FlagSkillBoost) {
			continue
		}
		t := st.Type(obj)
		if !t.HasFlag(item.FlagClothes) {
			r.errorf("TCreature::NotifyChangeInventory: Objekt %d hat SKILLBOOST, aber nicht CLOTHES.\n", t.ID())
			continue
		}
		if int32(t.Attribute(item.AttrBodyPosition)) != pos {
			continue
		}
		nr := int32(t.Attribute(item.AttrSkillNumber))
		if nr > maxSkillNumber {
			r.errorf("TCreature::NotifyChangeInventory: Objekt %d hat ung\xfcltige SKILLNUMBER %d.\n", t.ID(), nr)
			continue
		}
		mod := int32(t.Attribute(item.AttrSkillModification))
		if mod >= skillModSign {
			mod -= 2 * skillModSign
		}
		boost[nr] += mod
	}
	changed := false
	for i, b := range boost {
		s := c.Skills.Skills[i]
		if s.DAct == b {
			continue
		}
		s.DAct = b
		if i == nrGoStrengthSkill {
			env.AnnounceChangedCreature(c.ID, announceSpeed)
		}
		if i == nrIllusion {
			r.illusionBoost(c, b, env)
		}
		changed = true
	}
	if changed {
		env.SendPlayerSkills(c)
		env.PlayerCheckState(c)
	}
	env.SendPlayerData(c)
}

// illusionBoost é a roupa quando o bônus de ilusão muda: com bônus, some
// (o temporizador da ilusão para, se a roupa não é já a vazia); sem, volta
// à original se não há ilusão em curso.
//
// QUIRK: só o ID e as duas primeiras cores são zeradas ou conferidas.
func (r *Registry) illusionBoost(c *Creature, b int32, env NotifyEnv) {
	o := &c.Outfit
	ill := c.Skills.Skills[nrIllusion]
	if b > 0 {
		if !(o.ID == 0 && o.Colors[0] == 0 && o.Colors[1] == 0) && ill.TimerValue() != 0 {
			c.Skills.SetTimer(nrIllusion, 0, 0, 0, -1)
		}
		o.ID, o.Colors[0], o.Colors[1] = 0, 0, 0
	} else if ill.TimerValue() == 0 {
		*o = c.OrgOutfit
	}
	env.AnnounceChangedCreature(c.ID, announceOutfit)
}

// CreatureMoveStimulus é o aviso de que a criatura id se mexeu (kind 2):
// se é o alvo de um ataque em curso de quem persegue, que ainda espera
// mais de 200 ms, e o alvo se afastou, a fila é refeita: esperar 200 ms e
// ir atacar (ToDoAttack). Um erro esvazia a fila, avisa o jogador e espera
// o próximo ataque.
// origin: TCreature::CreatureMoveStimulus @0x080c15c0 (cract.c)
func (r *Registry) CreatureMoveStimulus(c *Creature, id uint32, kind int32, env NotifyEnv) {
	if id == c.ID || id == 0 || id != c.AttackDest || kind != moveStimulusKind {
		return
	}
	if !c.LockToDo || c.IsDead || c.ActToDo >= c.NrToDo || c.toDo(c.ActToDo).Code != TDAttack ||
		c.ChaseMode != followChaseMode {
		return
	}
	ms := env.Milliseconds()
	if ms >= c.EarliestAttackTime || int32(c.EarliestAttackTime-ms) <= moveStimulusWait {
		return
	}
	t := r.Get(c.AttackDest)
	if t == nil || env.ObjectDistance(c.Object, t.Object) <= closeAttackRange {
		return
	}
	if r.ToDoClear(c, env) && c.Type == TypePlayer {
		env.SendSnapback(c)
	}
	r.ToDoWait(c, moveStimulusWait, env)
	if res := r.ToDoAttack(c, env); res != result.NoError {
		r.ToDoClear(c, env)
		if c.Type == TypePlayer {
			env.SendResult(c, res)
		}
		r.ToDoAdd(c, ToDoEntry{Code: TDWait, Data: [5]uint32{c.EarliestAttackTime}}, env)
	}
	r.ToDoStart(c, env)
}
