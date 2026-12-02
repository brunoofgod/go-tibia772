package npc

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
)

// Nonplayer é o que os NPCs e os monstros têm em comum (TNonplayer): a
// criatura e o estado.
type Nonplayer struct {
	Creature *creature.Creature
	State    int32
	Self     any // o dono (*NPC ou *monster.Monster): o despacho dos virtuais
}

// Nonplayers é a NonplayerList (até FirstFreeNonplayer): os NPCs e os
// monstros, na ordem em que entraram (a saída põe o último no lugar).
type Nonplayers struct {
	List    []*Nonplayer
	Current int32 // CurrentNonplayer: onde ProcessNonplayers parou
}

// ListEnv é o mundo da lista e dos destrutores.
type ListEnv interface {
	Error(text string)                    // error()
	SetInCrList(c *creature.Creature)     // TCreature::SetInCrList (crmain.c)
	DestroyCreature(c *creature.Creature) // TCreature::~TCreature (crmain.c)
}

// Init é o construtor de TNonplayer: o de TCreature e o estado 0.
//
// origin: TNonplayer::TNonplayer @0x080b60c0 (crnonpl.c)
func (np *Nonplayer) Init(master skill.Owner, log skill.Log) {
	np.Creature.Init(master, log)
	np.State = StateSleeping
}

// SetInList põe a criatura na CreatureList e no fim da NonplayerList.
//
// origin: TNonplayer::SetInList @0x080b6330 (crnonpl.c)
func (l *Nonplayers) SetInList(np *Nonplayer, env ListEnv) {
	env.SetInCrList(np.Creature)
	l.List = append(l.List, np)
}

// DelInList tira o nonplayer da NonplayerList: o último vai para o lugar
// dele. Sem ele na lista, o erro.
//
// origin: TNonplayer::DelInList @0x080b6370 (crnonpl.c)
func (l *Nonplayers) DelInList(np *Nonplayer, env ListEnv) {
	for i, x := range l.List {
		if x == np {
			last := len(l.List) - 1
			l.List[i] = l.List[last]
			l.List[last] = nil
			l.List = l.List[:last]
			return
		}
	}
	env.Error("TNonplayer::DelInList: Kreatur nicht gefunden.\n")
}

// Destroy é o destrutor de TNonplayer: DelInList e o de TCreature.
//
// origin: TNonplayer::~TNonplayer @0x080b6120 (crnonpl.c)
func (np *Nonplayer) Destroy(l *Nonplayers, env ListEnv) {
	l.DelInList(np, env)
	env.DestroyCreature(np.Creature)
}

// Destroy é o destrutor de TNPC: o banco de regras, a fila e o de
// TNonplayer.
//
// origin: TNPC::~TNPC @0x080b71c0 (crnonpl.c)
func (n *NPC) Destroy(l *Nonplayers, env ListEnv) {
	n.Behaviour, n.Queue = nil, nil
	n.Nonplayer.Destroy(l, env)
}

// Exit destrói os nonplayers, sempre o primeiro da lista (o destrutor
// virtual o tira dela). A NodeTable do banco de regras não existe aqui.
//
// QUIRK (não reproduzido): um NULL na lista faria o original repetir para
// sempre; a lista do Go não tem nil.
//
// origin: ExitNonplayer @0x080bc720 (crnonpl.c)
func (l *Nonplayers) Exit(destroy func(np *Nonplayer)) {
	for len(l.List) > 0 {
		destroy(l.List[0])
	}
}
