package connection

// A tabela das criaturas que o cliente conhece (connections.c): cada
// entrada também está na lista, a partir da criatura, de todas as conexões
// que a conhecem (TCreature::FirstKnowingConnection).

// Links é o lado da criatura: se ela existe, a cabeça da lista de quem a
// conhece e a posição.
type Links interface {
	Exists(id uint32) bool // GetCreature(id) != NULL
	Head(id uint32) *KnownCreature
	SetHead(id uint32, k *KnownCreature)
	Position(id uint32) (x, y, z int32)
}

// Os estados de uma entrada.
const (
	KnownFree    = 0
	KnownCurrent = 1
	KnownOutdate = 2 // o cliente tem dados velhos dela
)

// KnownCreature diz o que o cliente sabe da criatura id (0: nada) e, com
// update, marca os dados velhos como atualizados (devolvendo ainda o estado
// antigo).
//
// origin: TConnection::KnownCreature @0x080cbae0 (connections.c)
func (c *Conn) KnownCreature(id uint32, update bool) int32 {
	for i := range c.Known {
		k := &c.Known[i]
		if k.CreatureID != id {
			continue
		}
		st := k.State
		if st == KnownOutdate && update {
			k.State = KnownCurrent
		}
		return st
	}
	return KnownFree
}

// NewKnownCreature põe a criatura id na tabela: na entrada dela, numa
// livre ou no lugar da primeira que o cliente não vê mais (esquecida). Devolve
// a criatura que estava na entrada (0: nenhuma), para o cliente esquecer.
// QUIRK: com a tabela cheia de criaturas visíveis, o print e 0.
//
// origin: TConnection::NewKnownCreature @0x080cbb30 (connections.c)
func (c *Conn) NewKnownCreature(id uint32, env Env, links Links) uint32 {
	slot, old := -1, uint32(0)
	for i := range c.Known {
		if c.Known[i].CreatureID == id {
			slot, old = i, id
			break
		}
	}
	if slot == -1 {
		for i := range c.Known {
			if c.Known[i].State == KnownFree {
				slot, old = i, c.Known[i].CreatureID
				break
			}
		}
	}
	if slot == -1 {
		for i := range c.Known {
			cid := c.Known[i].CreatureID
			exists := links.Exists(cid)
			if !exists {
				c.errorf(env, "TUserCom::NewKnownCreature: Bekannte Kreatur existiert nicht.\n")
			} else if c.visible(cid, env, links) || c.visible(cid, env, links) {
				continue
			}
			slot, old = i, cid
			c.UnchainKnownCreature(cid, env, links)
			break
		}
	}
	if slot == -1 {
		env.Print(3, "KnownCreatureTable ausgelastet.\n")
		return 0
	}
	k := &c.Known[slot]
	if k.State != KnownFree {
		c.errorf(env, "TUserCom::NewKnownCreature: Slot ist nicht gel\xf6scht.\n")
	}
	k.CreatureID, k.State = id, KnownCurrent
	if !links.Exists(id) {
		c.errorf(env, "TUserCom::NewKnownCreature: Kreatur %d existiert nicht.\n", id)
		return old
	}
	k.Next = links.Head(id)
	links.SetHead(id, k)
	return old
}

// visible diz se o cliente vê a posição da criatura.
func (c *Conn) visible(id uint32, env Env, links Links) bool {
	x, y, z := links.Position(id)
	return c.IsVisible(x, y, z, env)
}

// ClearKnownCreatureTable esvazia a tabela (com unchain, tirando cada
// entrada da lista da criatura).
//
// origin: TConnection::ClearKnownCreatureTable @0x080cbd40 (connections.c)
func (c *Conn) ClearKnownCreatureTable(unchain bool, env Env, links Links) {
	for i := range c.Known {
		k := &c.Known[i]
		if unchain && k.State != KnownFree {
			c.UnchainKnownCreature(k.CreatureID, env, links)
		}
		k.Connection, k.State, k.CreatureID = c, KnownFree, 0
	}
}

// UnchainKnownCreature tira a entrada desta conexão da lista de quem
// conhece a criatura id.
//
// origin: TConnection::UnchainKnownCreature @0x080cbdb0 (connections.c)
func (c *Conn) UnchainKnownCreature(id uint32, env Env, links Links) {
	if !links.Exists(id) {
		c.errorf(env, "TUserCom::UnchainKnownCreature: Kreatur %d existiert nicht.\n", id)
		return
	}
	head := links.Head(id)
	if head == nil {
		c.errorf(env, "TUserCom::UnchainKnownCreature: Kreatur %d kennt niemand.\n", id)
		return
	}
	if head.Connection == c {
		head.State = KnownFree
		links.SetHead(id, head.Next)
		return
	}
	for prev, e := head, head.Next; e != nil; prev, e = e, e.Next {
		if e.Connection == c {
			e.State = KnownFree
			prev.Next = e.Next
			return
		}
	}
	c.errorf(env, "TUserCom::UnchainKnownCreature: Kreatur %d ist nicht bekannt.\n", id)
}
