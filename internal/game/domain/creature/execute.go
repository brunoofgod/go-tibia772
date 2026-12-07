package creature

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// A execução da fila (cract.c): Execute faz as ações uma a uma, enquanto
// não precisam esperar, e cada ação (Go, Rotate, Use, Turn, Attack...) as
// faz no mundo. Um erro (a exceção RESULT do original) esvazia a fila e
// avisa o jogador.

// ExecEnv é o que a execução pede, além das ações na fila e do ataque: a
// altura, o dono, o corpo e a contagem dos objetos (info.c), as operações
// e as verificações de destino (operate.c), as strings dinâmicas, a troca
// dos jogadores (crplayer.c), os avisos ao cliente e o estímulo virtual.
type ExecEnv interface {
	ActionEnv
	AttackEnv
	Height(x, y, z int32) int32               // GetHeight (info.c)
	ObjectCreatureID(obj world.Object) uint32 // GetObjectCreatureID (info.c)
	AnnounceChangedObject(obj world.Object, kind int32)
	Use(cr uint32, obj, obj2 world.Object, extra uint8) result.Result
	Turn(cr uint32, obj world.Object) result.Result
	Talk(cr uint32, mode int32, addressee, text *string, checkSpamming bool) result.Result
	DynamicString(n uint32) (string, bool) // GetDynamicString (strings.c); false: NULL
	SendResult(c *Creature, res result.Result)
	IdleStimulus(c *Creature)                        // virtual
	BodyContainer(id uint32, pos int32) world.Object // GetBodyContainer (info.c)
	BodyObject(id uint32, pos int32) world.Object    // GetBodyObject (info.c)
	ObjectAccessible(id uint32, obj world.Object, rng int32) bool
	CountObjects(obj world.Object) int32
	CheckInventoryDestination(obj, con world.Object, split bool) result.Result
	CheckContainerDestination(obj, con world.Object) result.Result
	Merge(cr uint32, obj, dest world.Object, count int32, ignore world.Object) result.Result
	GetPlayer(id uint32) *Creature // GetPlayer (crplayer.c): o jogador, ou nil
	// PlayerTrade e SetPlayerTrade são TradeObject e TradePartner do
	// TPlayer (SetPlayerTrade também zera TradeAccepted).
	PlayerTrade(p *Creature) (obj world.Object, partner uint32)
	SetPlayerTrade(p *Creature, obj world.Object, partner uint32)
	SendTradeOffer(c *Creature, name string, own bool, obj world.Object) // sending.c, à conexão de c
}

const (
	nrDrunken       = 20 // o skill da bebedeira
	drunkenChance   = 7  // tropeça com chance 1/(7 - TimerValue)
	climbHeight     = 23 // acima desta altura dá para subir (e descer)
	maxClimbFloor   = 14 // o andar mais fundo de onde se desce
	announceChange  = 2  // AnnounceChangedObject: a criatura girou
	exhaustedWait   = 1000
	multiuseDelay   = 1000
	multiuseRange   = 7
	talkSay         = 1    // o modo da fala "Hicks!"
	talkMonsterSay  = 0x10 // e o dos monstros
	drunkenSentence = "Hicks!"
)

// Execute faz as ações da fila enquanto ela está em execução, a criatura
// vive e a hora chegou. Uma ação que ainda espera põe a criatura de novo
// na ToDoQueue; a fila acabada chama o IdleStimulus.
// origin: TCreature::Execute @0x080c1af0 (cract.c)
func (r *Registry) Execute(c *Creature, races *Races, env ExecEnv) {
	for c.LockToDo && !c.IsDead && c.NextWakeup <= env.Milliseconds() {
		if c.ActToDo >= c.NrToDo {
			r.ToDoClear(c, env)
			env.IdleStimulus(c)
			return
		}
		if d := r.CalculateDelay(c, env); d > 0 {
			if c.Stop {
				r.executeStopped(c, env)
				return
			}
			ms := env.Milliseconds()
			r.ToDo.Insert(ms+uint32(d), c.ID)
			c.NextWakeup = ms + uint32(d)
			return
		}
		e := *c.toDo(c.ActToDo)
		c.ActToDo++
		if res := r.executeEntry(c, e, races, env); res != result.NoError {
			r.executeFailed(c, res, env)
			return
		}
		if c.Stop {
			r.executeStopped(c, env)
			return
		}
	}
}

// executeStopped é a fila parada (ToDoStop): esvazia, e o jogador recebe o
// aviso.
func (r *Registry) executeStopped(c *Creature, env ExecEnv) {
	r.ToDoClear(c, env)
	if c.Type == TypePlayer {
		env.SendSnapback(c)
	}
}

// executeEntry faz uma ação (o switch de Execute).
func (r *Registry) executeEntry(c *Creature, e ToDoEntry, races *Races, env ExecEnv) result.Result {
	d := e.Data
	switch e.Code {
	case TDGo:
		return r.Go(c, int32(d[0]), int32(d[1]), int32(d[2]), env)
	case TDRotate:
		r.Rotate(c, uint8(d[0]), env)
	case TDMove:
		return r.Move(c, world.Object(d[0]), int32(d[1]), int32(d[2]), int32(d[3]), uint8(d[4]), env)
	case TDTrade:
		return r.Trade(c, world.Object(d[0]), d[1], env)
	case TDUse:
		return r.Use(c, world.Object(d[0]), world.Object(d[1]), uint8(d[2]), env)
	case TDTurn:
		return r.Turn(c, world.Object(d[0]), env)
	case TDAttack:
		return r.CreatureAttack(c, races, env)
	case TDTalk:
		if d[0] == 0 {
			r.errorf("TCreature::Execute: TD.Text ist Null bei %s.\n", c.Name)
		} else if _, ok := env.DynamicString(d[0]); !ok {
			r.errorf("TCreature::Execute: Text ist NULL bei %s.\n", c.Name)
		}
		text, ok := env.DynamicString(d[0])
		to, okTo := env.DynamicString(d[2])
		var pt, pto *string
		if ok {
			pt = &text
		}
		if okTo {
			pto = &to
		}
		return env.Talk(c.ID, int32(d[1]), pto, pt, uint8(d[3]) != 0)
	case TDChangeState:
		if c.Type == TypeNPC {
			env.ChangeNPCState(c, int32(d[0]), true)
		}
	}
	return result.NoError
}

// executeFailed é o catch de Execute: esvazia a fila, põe uma espera (de
// 1 s se o erro foi EXHAUSTED) e recomeça; o jogador recebe o erro e, se
// um passo foi jogado fora, o aviso (menos nos erros de passo).
//
// QUIRK: o original confere de novo se a fila está em execução (para
// esvaziá-la), mas a ToDoClear acabou de destravá-la.
func (r *Registry) executeFailed(c *Creature, res result.Result, env ExecEnv) {
	pending := r.ToDoClear(c, env)
	wait := env.Milliseconds()
	if res == result.Exhausted {
		wait += exhaustedWait
	}
	*c.toDo(c.NrToDo) = ToDoEntry{Code: TDWait, Data: [5]uint32{wait}}
	c.NrToDo++
	r.ToDoStart(c, env)
	if c.Type != TypePlayer {
		return
	}
	env.SendResult(c, res)
	if pending && res != result.EnterProtectionZone && res != result.NotInvited && res != result.MoveNotPossible {
		env.SendSnapback(c)
	}
}

// Go dá um passo para x/y/z (um campo vizinho no mesmo andar). Bêbada, a
// criatura pode tropeçar para outro lado e dizer "Hicks!". Um jogador que
// não pode andar ainda tenta subir (de um campo alto) ou descer (para um
// campo alto), sem diagonal.
// origin: TCreature::Go @0x080bf1c0 (cract.c)
func (r *Registry) Go(c *Creature, x, y, z int32, env ExecEnv) result.Result {
	p := c.Position
	if z != p.Z || absInt32(x-p.X) > 1 || absInt32(y-p.Y) > 1 {
		return result.NotAccessible
	}
	if d := c.Skills.Skills[nrDrunken]; d != nil && d.TimerValue() > 0 && d.Get() == 0 &&
		env.Rand().Int31()%(drunkenChance-d.TimerValue()) == 0 {
		dx, dy := int32(0), int32(0)
		switch env.Rand().Int31() % 4 {
		case 0:
			dx = 1
		case 1:
			dx = -1
		case 2:
			dy = 1
		case 3:
			dy = -1
		}
		x, y = p.X+dx, p.Y+dy
		if r.ToDoClear(c, env) && c.Type == TypePlayer {
			env.SendSnapback(c)
		}
		mode := int32(talkSay)
		if c.Type == TypeMonster {
			mode = talkMonsterSay
		}
		hicks := drunkenSentence
		r.ToDoTalk(c, mode, nil, &hicks, false, env)
		r.ToDoStart(c, env)
	}
	// o RESULT que o virtual MovePossible lança sai do Go (o catch do
	// Execute o pega)
	thrown := result.NoError
	mp := func(x, y, z int32, jump bool) bool {
		ok, res := env.MovePossible(c, x, y, z, true, jump)
		if res != result.NoError {
			thrown = res
			return false
		}
		return ok
	}
	if ok := mp(x, y, z, false); thrown != result.NoError {
		return thrown
	} else if !ok {
		straight := p.X == x || p.Y == y
		if c.Type == TypePlayer {
			if z > 0 && env.Height(p.X, p.Y, p.Z) > climbHeight && straight &&
				!env.CoordinateFlag(p.X, p.Y, z-1, item.FlagBank) && !env.CoordinateFlag(p.X, p.Y, z-1, item.FlagUnpass) &&
				mp(x, y, z-1, true) {
				z--
			}
			if thrown != result.NoError {
				return thrown
			}
			if z <= maxClimbFloor && env.Height(x, y, z+1) > climbHeight && straight &&
				!env.CoordinateFlag(x, y, z, item.FlagBank) && !env.CoordinateFlag(x, y, z, item.FlagUnpass) &&
				mp(x, y, z+1, true) {
				z++
			}
			if thrown != result.NoError {
				return thrown
			}
		}
		if z == p.Z || !mp(x, y, z, true) {
			if thrown != result.NoError {
				return thrown
			}
			return result.MoveNotPossible
		}
	}
	return env.Move(c.ID, c.Object, env.MapContainerAt(x, y, z), -1, false, world.None)
}

// Rotate gira a criatura para a direção.
// origin: TCreature::Rotate(unsigned char) @0x080bf6d0 (cract.c)
func (r *Registry) Rotate(c *Creature, direction uint8, env ExecEnv) {
	c.Direction = int32(direction)
	env.AnnounceChangedObject(c.Object, announceChange)
}

// RotateTo gira a criatura para t: no eixo mais longe (no empate, o x).
// origin: TCreature::Rotate(TCreature*) @0x080bf710 (cract.c)
func (r *Registry) RotateTo(c, t *Creature, env ExecEnv) {
	if t == nil {
		r.errorf("TCreature::Rotate: Target ist NULL.\n")
		return
	}
	dx, dy := t.Position.X-c.Position.X, t.Position.Y-c.Position.Y
	var dir uint8
	switch {
	case absInt32(dx) < absInt32(dy) && dy >= 0:
		dir = 2
	case absInt32(dx) < absInt32(dy):
		dir = 0
	case dx < 0:
		dir = 3
	default:
		dir = 1
	}
	r.Rotate(c, dir, env)
}

// Use usa obj (sobre obj2, se não é NONE). Longe do segundo objeto, e sem
// DISTUSE, a criatura pega o primeiro (se não é ela mesma), anda até o
// segundo e põe o uso de novo na fila; com DISTUSE, o segundo tem de estar
// a 7 campos. Usar sobre outro objeto marca o próximo multiuso (1 s).
// origin: TCreature::Use @0x080c0630 (cract.c)
func (r *Registry) Use(c *Creature, obj, obj2 world.Object, extra uint8, env ExecEnv) result.Result {
	st := r.Store
	if !st.Exists(obj) || obj2 != world.None && !st.Exists(obj2) {
		return result.Destroyed
	}
	if obj2 != world.None && !st.Type(obj).HasFlag(item.FlagDistUse) && !env.ObjectInRange(c.ID, obj2, actionRange) {
		x, y, z := env.ObjectCoordinates(obj2)
		if r.ToDoClear(c, env) && c.Type == TypePlayer {
			env.SendSnapback(c)
		}
		if env.ObjectCreatureID(obj) != c.ID {
			if res := r.ToDoMoveObject(c, obj, inventoryX, 0, 0, 1, env); res != result.NoError {
				return res
			}
		}
		if res := r.ToDoGo(c, x, y, z, false, flightGoMax, env); res != result.NoError {
			return res
		}
		if res := r.ToDoUseObjects(c, 2, obj, obj2, env); res != result.NoError {
			return res
		}
		r.ToDoStart(c, env)
		return result.NoError
	}
	if obj2 != world.None && st.Type(obj).HasFlag(item.FlagDistUse) && !env.ObjectInRange(c.ID, obj2, multiuseRange) {
		return result.OutOfRange
	}
	if obj2 != world.None {
		c.EarliestMultiuseTime = env.Milliseconds() + multiuseDelay
	}
	return env.Use(c.ID, obj, obj2, extra)
}

// Turn gira o objeto.
// origin: TCreature::Turn @0x080c09c0 (cract.c)
func (r *Registry) Turn(c *Creature, obj world.Object, env ExecEnv) result.Result {
	if !r.Store.Exists(obj) {
		return result.Destroyed
	}
	return env.Turn(c.ID, obj)
}

// CreatureAttack é o ataque da fila: o do combate.
// origin: TCreature::Attack @0x080c0a40 (cract.c)
func (r *Registry) CreatureAttack(c *Creature, races *Races, env ExecEnv) result.Result {
	return r.Attack(c, races, env)
}
