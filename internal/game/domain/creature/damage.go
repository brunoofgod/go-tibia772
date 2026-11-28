package creature

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Os tipos de dano (DAMAGE_*).
const (
	DamagePhysical       = 0x001
	DamagePoison         = 0x002
	DamageFire           = 0x004
	DamageEnergy         = 0x008
	DamagePoisonPeriodic = 0x020 // o veneno que fica (um campo, uma magia)
	DamageFirePeriodic   = 0x040
	DamageEnergyPeriodic = 0x080
	DamageLifeDrain      = 0x100
	DamageManaDrain      = 0x200
)

// Os skills de estado que o dano liga ou usa.
const (
	nrIllusion   = 16
	nrPoison     = 17
	nrBurning    = 18
	nrEnergy     = 19
	nrManaShield = 21
)

// As mensagens, os efeitos e as cores do dano.
const (
	messageDamage     = 0x15
	effectBlock       = 4 // a armadura ou a imunidade segurou
	effectPuff        = 3 // nenhum dano
	effectManaShield  = 2
	effectManaDrain   = 14
	colorMana         = 5
	announceHealth    = 1 // AnnounceChangedCreature: a vida
	announceOutfit    = 3 // a roupa
	notifyOutfit      = 2 // NotifyAllCreatures
	logoutFight       = 60
	logoutKill        = 900
	rightInvulnerable = 61 // INVULNERABLE
	amuletGroup       = 77 // o Amulet of Loss no formato antigo
	amuletNumber      = 12
)

// O efeito e a cor do número de cada sangue (dano físico).
var bloodEffects = [...]struct{ effect, color int32 }{
	BloodRed: {1, 180}, BloodSlime: {17, 30}, BloodBones: {10, 129}, BloodFire: {1, 198}, BloodEnergy: {12, 35},
}

// DamageEnv é o que o dano pede ao resto do jogo, além do que a morte pede.
type DamageEnv interface {
	Env
	DeathEnv
	SendMarkCreature(c *Creature, id uint32, mark int32) // sending.c, à conexão de c
	Master(c *Creature) uint32                           // virtual GetMaster
	DamageStimulus(c *Creature, attacker uint32, damage, kind int32)
	Death(c *Creature) // virtual Death
	// O que crplayer.c faz com o jogador p.
	RecordAttack(p *Creature, victim uint32)
	IsAttackJustified(p *Creature, victim uint32) bool
	RecordMurder(p *Creature, victim uint32)
	// O combate (crcombat.c).
	ArmorStrength(c *Creature) uint16
	AddDamageToCombatList(c *Creature, attacker uint32, damage uint16)
	MostDangerousAttacker(c *Creature) uint32
	// O mapa e os envios (operate.c, sending.c, crmain.c).
	ChangeType(obj world.Object, t item.ObjectType, value uint32) result.Result
	GraphicalEffect(obj world.Object, effect int32)
	TextualEffect(obj world.Object, color int32, text string)
	SendMessage(c *Creature, mode int32, text string)
	AnnounceChanged(id uint32, kind int32)
	NotifyAllCreatures(obj world.Object, kind int32, ignore world.Object)
	CharacterDeathOrder(c *Creature, level int32, killer uint32, remark string, unjustified bool) // writer.c
}

// Damage é o dano que attacker (nil: nenhum) faz em c: o dano que ficou,
// e o RESULT que o original lança (só o desgaste de uma armadura com usos
// lança daqui).
//
// Um jogador atacado por outro leva a metade (menos os danos que ficam); o
// atacante e quem o comanda não podem sair por 60 rodadas (e um jogador
// que ataca outro tem o ataque registrado). Sem dano, ou num jogador
// INVULNERABLE, nada acontece; a armadura de um jogador tira do dano a
// parte que protege desse tipo (e se gasta); as imunidades da raça
// seguram; os danos que ficam viram temporizadores; um monstro invisível
// aparece. O dreno de mana tira mana; o escudo de mana paga com mana; o
// resto tira vida, entra na lista de quem lutou, mostra o sangue e avisa o
// jogador. Quem morre (o Amulet of Loss salva o inventário) bloqueia o
// logout de quem matou por 900 rodadas, entra nas estatísticas e, se é um
// jogador, vai ao banco com quem matou e quem mais feriu.
//
// QUIRK: um dano de tipo inválido já tirou a vida antes do erro.
// QUIRK: o erro do desgaste da armadura escreve o tipo e 0 no lugar do
// RESULT e do objeto.
// QUIRK: a redução da armadura é feita sem sinal.
//
// origin: TCreature::Damage @0x080a0c40 (crmain.c)
func (r *Registry) Damage(c, attacker *Creature, damage, kind int32, env DamageEnv, races *Races, kills *KillStatistics,
	self func(*Creature) Virtuals) (int32, result.Result) {
	if c.IsDead || c.Type == TypeNPC {
		return 0, result.NoError
	}
	if c.Type == TypePlayer {
		if c.Connected && attacker != nil {
			env.SendMarkCreature(c, attacker.ID, 0)
		}
		if attacker != nil && attacker.Type == TypePlayer && kind != DamagePoisonPeriodic && kind != DamageFirePeriodic &&
			kind != DamageEnergyPeriodic {
			damage = (damage + 1) / 2
		}
	}
	master := attacker
	var attackerID uint32
	if attacker != nil {
		if env.Master(attacker) != 0 { // QUIRK: GetMaster duas vezes
			master = r.Get(env.Master(attacker))
		}
		attackerID = attacker.ID
		attacker.BlockLogout(env, self(attacker), logoutFight, c.Type == TypePlayer)
	}
	if master != nil {
		master.BlockLogout(env, self(master), logoutFight, c.Type == TypePlayer)
		if master.Type == TypePlayer && c.Type == TypePlayer {
			env.RecordAttack(master, c.ID)
		}
	}
	if damage <= 0 {
		return r.puff(c, env)
	}
	if c.Type == TypePlayer {
		if env.CheckRight(c.ID, rightInvulnerable) {
			return r.puff(c, env)
		}
		var res result.Result
		if damage, res = r.armor(c, damage, kind, env); res != result.NoError {
			return 0, res
		}
	}
	if damage <= 0 {
		return r.puff(c, env)
	}
	rd := &races.Data[c.Race]
	block := func() (int32, result.Result) {
		env.GraphicalEffect(c.Object, effectBlock)
		return 0, result.NoError
	}
	periodic := func(origin *uint32, nr uint16, cycle, count int32) (int32, result.Result) {
		*origin = attackerID
		c.Skills.SetTimer(nr, cycle, count, count, -1)
		env.DamageStimulus(c, attackerID, damage, kind)
		return damage, result.NoError
	}
	switch kind {
	case DamagePoisonPeriodic:
		if rd.NoPoison {
			return 0, result.NoError
		}
		if damage > c.Skills.Skills[nrPoison].TimerValue() {
			c.PoisonDamageOrigin = attackerID
			c.Skills.SetTimer(nrPoison, damage, 3, 3, -1)
		}
		env.DamageStimulus(c, attackerID, damage, kind)
		return damage, result.NoError
	case DamageFirePeriodic:
		if rd.NoBurning {
			return 0, result.NoError
		}
		return periodic(&c.FireDamageOrigin, nrBurning, damage/10, 8)
	case DamageEnergyPeriodic:
		if rd.NoEnergy {
			return 0, result.NoError
		}
		return periodic(&c.EnergyDamageOrigin, nrEnergy, damage/20, 10)
	}
	if kind == DamagePhysical {
		if damage -= int32(env.ArmorStrength(c)); damage <= 0 {
			return block()
		}
	}
	if (kind == DamagePoison && rd.NoPoison) || (kind == DamageFire && rd.NoBurning) ||
		(kind == DamageEnergy && rd.NoEnergy) || (kind == DamagePhysical && rd.NoHit) ||
		(kind == DamageLifeDrain && rd.NoLifeDrain) {
		return block()
	}
	env.DamageStimulus(c, attackerID, damage, kind)
	if c.Outfit.ID == 0 && c.Outfit.ObjectType == 0 && c.Type != TypePlayer { // invisível: aparece
		c.Skills.SetTimer(nrIllusion, 0, 0, 0, -1)
		c.Outfit = c.OrgOutfit
		env.AnnounceChanged(c.ID, announceOutfit)
		env.NotifyAllCreatures(c.Object, notifyOutfit, world.None)
	}
	sk := c.Skills.Skills
	mana := sk[3]
	if kind == DamageManaDrain {
		damage = min(damage, mana.Get())
		if damage == 0 {
			return 0, result.NoError
		}
		mana.Change(-damage)
		if c.Type == TypePlayer && c.Connected {
			env.SendMessage(c, messageDamage, fmt.Sprintf("You lose %d mana.", damage))
		}
		env.GraphicalEffect(c.Object, effectManaDrain)
		env.TextualEffect(c.Object, colorMana, fmt.Sprint(damage))
		return damage, result.NoError
	}
	if ms := sk[nrManaShield]; ms.TimerValue() > 0 || ms.Get() > 0 {
		if mana.Get() >= damage {
			mana.Change(-damage)
			env.GraphicalEffect(c.Object, effectManaShield)
			env.TextualEffect(c.Object, colorMana, fmt.Sprint(damage))
			if c.Type == TypePlayer && c.Connected {
				if attacker != nil {
					env.SendMessage(c, messageDamage, fmt.Sprintf("You lose %d mana blocking an attack by %s.", damage, attacker.Name))
				} else {
					env.SendMessage(c, messageDamage, fmt.Sprintf("You lose %d mana.", damage))
				}
				env.SendPlayerData(c)
			}
			return damage, result.NoError
		}
		damage -= mana.Get()
		mana.Set(0)
	}
	hp := sk[2]
	damage = min(damage, hp.Get())
	hp.Change(-damage)
	if attacker == master {
		if attacker != nil {
			env.AddDamageToCombatList(c, attacker.ID, uint16(damage))
		}
	} else {
		if master != nil {
			env.AddDamageToCombatList(c, master.ID, uint16(damage/2))
		}
		if attacker != nil {
			env.AddDamageToCombatList(c, attacker.ID, uint16(damage/2))
		}
	}
	if !r.damageEffect(c, damage, kind, env, rd) {
		return damage, result.NoError
	}
	if c.Type == TypePlayer && c.Connected {
		s := "s"
		if damage == 1 {
			s = ""
		}
		if attacker != nil {
			env.SendMessage(c, messageDamage, fmt.Sprintf("You lose %d hitpoint%s due to an attack by %s.", damage, s, attacker.Name))
		} else {
			env.SendMessage(c, messageDamage, fmt.Sprintf("You lose %d hitpoint%s.", damage, s))
		}
		env.SendPlayerData(c)
	}
	if hp.Get() <= 0 {
		r.die(c, attacker, master, kind, env, races, kills, self)
	}
	env.AnnounceChanged(c.ID, announceHealth)
	return damage, result.NoError
}

// puff é o fim sem dano: o efeito de nada.
func (r *Registry) puff(c *Creature, env DamageEnv) (int32, result.Result) {
	env.GraphicalEffect(c.Object, effectPuff)
	return 0, result.NoError
}

// armor tira do dano o que a armadura do jogador protege desse tipo, com o
// desgaste de cada peça que protege; para quando não sobra dano.
func (r *Registry) armor(c *Creature, damage, kind int32, env DamageEnv) (int32, result.Result) {
	st := r.Store
	for pos := int32(1); pos <= 10 && damage > 0; pos++ {
		obj := env.BodyObject(c.ID, pos)
		if obj == world.None || !st.Type(obj).HasFlag(item.FlagProtection) {
			continue
		}
		t := st.Type(obj)
		if !t.HasFlag(item.FlagClothes) {
			r.errorf("TCreature::Damage: Objekt %d hat PROTECTION, aber nicht CLOTHES.\n", t.ID())
			continue
		}
		if int32(t.Attribute(item.AttrBodyPosition)) != pos || int32(t.Attribute(item.AttrProtectionDamageTypes))&kind == 0 {
			continue
		}
		damage = int32(uint32(damage*(100-int32(t.Attribute(item.AttrDamageReduction)))) / 100)
		if !t.HasFlag(item.FlagWearOut) {
			continue
		}
		if uses := st.Attribute(obj, item.InstanceRemainingUses); uses > 1 {
			if res := env.Change(obj, item.InstanceRemainingUses, uses-1); res != result.NoError {
				return 0, res // não pego: sobe para quem chamou
			}
			continue
		}
		target := env.Catalog().Type(int32(t.Attribute(item.AttrWearOutTarget)))
		if res := env.ChangeType(obj, target, 0); res != result.NoError {
			r.errorf("TCreature::Damage: Exception %d beim Abnutzen von Objekt %d.\n", t.ID(), 0)
		}
	}
	return damage, result.NoError
}

// damageEffect mostra o dano (o efeito, o número e, num dano físico, o
// sangue); false com um tipo inválido (o dano já foi tirado).
func (r *Registry) damageEffect(c *Creature, damage, kind int32, env DamageEnv, rd *Race) bool {
	show := func(effect, color int32) {
		env.GraphicalEffect(c.Object, effect)
		env.TextualEffect(c.Object, color, fmt.Sprint(damage))
	}
	switch kind {
	case DamagePhysical:
		if uint32(rd.Blood) > uint32(BloodEnergy) {
			r.errorf("TCreature::Damage: Ung\xfcltiger Bluttyp %d f\xfcr Rasse %d.\n", rd.Blood, c.Race)
			break
		}
		b := bloodEffects[rd.Blood]
		show(b.effect, b.color)
		if rd.Blood == BloodRed || rd.Blood == BloodSlime {
			liquid := uint32(liquidBlood)
			if rd.Blood == BloodSlime {
				liquid = liquidSlime
			}
			con := r.Store.MapContainerOf(c.Object)
			env.CreatePool(con, env.Catalog().SpecialObject(item.MeaningBloodSplash), liquid) // um RESULT é ignorado
		}
	case DamagePoison:
		show(9, 30)
	case DamageFire:
		show(16, 198)
	case DamageEnergy:
		show(12, 35)
	case DamageLifeDrain:
		show(14, 180)
	default:
		r.errorf("TCreature::Damage: Ung\xfcltiger Schadenstyp %d.\n", kind)
		return false
	}
	return true
}

// die é a morte pelo dano: o Amulet of Loss (de um jogador), a morte, o
// bloqueio de logout de quem matou, as estatísticas, o assassino e, de um
// jogador, as mortes que vão ao banco.
func (r *Registry) die(c, attacker, master *Creature, kind int32, env DamageEnv, races *Races, kills *KillStatistics,
	self func(*Creature) Virtuals) {
	st := r.Store
	if c.Type == TypePlayer {
		for pos := int32(1); pos <= 10; pos++ {
			obj := env.BodyObject(c.ID, pos)
			if obj == world.None {
				continue
			}
			t := st.Type(obj)
			if !t.HasFlag(item.FlagClothes) || int32(t.Attribute(item.AttrBodyPosition)) != pos ||
				t != env.Catalog().NewType(amuletGroup, amuletNumber) {
				continue
			}
			env.Log("game", fmt.Sprintf("%s stirbt mit Amulett of Loss.\n", c.Name))
			c.LoseInventory = 0
			if res := env.Delete(obj, -1); res != result.NoError {
				r.errorf("TCreature::Damage: Exception %d beim L\xf6schen von Objekt %d.\n", res, t.ID())
			}
		}
	}
	level := c.Skills.Skills[0].Get()
	env.Death(c)
	if attacker != nil && c.Type == TypePlayer {
		attacker.BlockLogout(env, self(attacker), logoutKill, true)
	}
	if master != nil && c.Type == TypePlayer {
		master.BlockLogout(env, self(master), logoutKill, true)
	}
	remark := ""
	var masterPlayer uint32
	if attacker != nil {
		kills.Add(races, attacker.Race, c.Race)
		c.Murderer = attacker.Name
		if master != nil && master.Type == TypePlayer {
			masterPlayer = master.ID
		}
		if attacker.Type != TypePlayer {
			remark = attacker.Name
		}
	} else {
		kills.Add(races, 0, c.Race)
		switch kind {
		case DamagePoison:
			remark = "poison"
		case DamagePhysical:
			remark = "a hit"
		case DamageFire:
			remark = "fire"
		case DamageEnergy:
			remark = "energy"
		default:
			r.errorf("TCreature::Damage: Ung\xfcltiger Schadenstyp %d als Todesursache.\n", kind)
		}
	}
	if c.Type != TypePlayer {
		return
	}
	for i := 1; i <= 2; i++ {
		killer := masterPlayer
		if i == 2 {
			killer = env.MostDangerousAttacker(c)
			if killer == 0 || killer == masterPlayer || killer > maxPlayerID {
				continue
			}
		}
		unjustified := false
		if killer-1 < maxPlayerID {
			p := r.player(killer)
			if p == nil {
				continue
			}
			unjustified = !env.IsAttackJustified(p, c.ID)
			env.RecordMurder(p, c.ID)
		}
		env.CharacterDeathOrder(c, level, killer, remark, killer != c.ID && unjustified)
		remark = ""
	}
}

// maxPlayerID é o maior ID de jogador (os de monstros começam depois).
const maxPlayerID = 0x3fffffff

// player é GetPlayer(id) (crplayer.c): o jogador, ou nil (com o erro se a
// criatura não é um jogador).
func (r *Registry) player(id uint32) *Creature {
	p := r.Get(id)
	if p != nil && p.Type != TypePlayer {
		r.errorf("GetPlayer: Kreatur ist kein Spieler.\n")
		return nil
	}
	return p
}
