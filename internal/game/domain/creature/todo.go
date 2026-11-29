package creature

import "github.com/brunoofgod/go-tibia772/internal/game/domain/result"

// A fila de ações da criatura (cract.c): o que ela vai fazer, em ordem
// (andar, girar, mover, usar, atacar, falar...), executado aos poucos pela
// ToDoQueue do registro.

// ToDoType é o tipo de uma ação.
type ToDoType int32

// Os tipos das ações (ToDoType).
const (
	TDWait        ToDoType = 0
	TDGo          ToDoType = 1
	TDRotate      ToDoType = 2
	TDMove        ToDoType = 3
	TDTrade       ToDoType = 4
	TDUse         ToDoType = 5
	TDTurn        ToDoType = 6
	TDAttack      ToDoType = 7
	TDTalk        ToDoType = 8
	TDChangeState ToDoType = 9
)

// ToDoEntry é uma ação: o tipo e os 20 bytes da união do original, que
// cada tipo lê do seu jeito (Wait: a hora; Go: x, y, z; Rotate: a
// direção; Talk: o texto, o modo, o destinatário e o teste de spam;
// ChangeState: o estado).
//
// origin: TToDoEntry (cract.c)
type ToDoEntry struct {
	Code ToDoType
	Data [5]uint32
}

// ToDoEnv é o que a fila pede: a hora, o aviso ao cliente de que o passo
// foi desfeito, as strings dinâmicas (strings.c) e o estado dos NPCs
// (crnonpl.c).
type ToDoEnv interface {
	Milliseconds() uint32
	SendSnapback(c *Creature) // sending.c, à conexão de c
	AddDynamicString(s string) uint32
	DeleteDynamicString(n uint32)
	ChangeNPCState(c *Creature, state int32, stimulus bool)
}

// ToDoAttackEnv é o que ToDoAttack pede: a fila e o ataque.
type ToDoAttackEnv interface {
	ToDoEnv
	AttackEnv
}

const (
	attackWaitDelay = 100 // ToDoAttack de longe espera 100 ms
	rotateMax       = 3   // as quatro direções
)

// toDo é ToDoList(i): o vector cresce até i. As posições novas ficam com
// zero; no original, sem valor inicial, ficam com o que estava na memória.
//
// origin: vector<TToDoEntry>::operator() @0x080c3a50 (cract.c)
func (c *Creature) toDo(i int32) *ToDoEntry {
	for int32(len(c.ToDoList)) <= i {
		c.ToDoList = append(c.ToDoList, ToDoEntry{})
	}
	return &c.ToDoList[i]
}

// ToDoClear esvazia a fila: os textos das falas voltam à tabela, os NPCs
// que ainda iam mudar de estado mudam já, e diz se um passo ainda não
// dado foi jogado fora.
// origin: TCreature::ToDoClear @0x080c2070 (cract.c)
func (r *Registry) ToDoClear(c *Creature, env ToDoEnv) bool {
	pending := false
	for i := int32(0); i < c.NrToDo; i++ {
		e := c.toDo(i)
		switch e.Code {
		case TDGo:
			if i >= c.ActToDo {
				pending = true
			}
		case TDTalk:
			env.DeleteDynamicString(e.Data[0])
			env.DeleteDynamicString(e.Data[2])
		case TDChangeState:
			if i >= c.ActToDo && c.Type == TypeNPC {
				env.ChangeNPCState(c, int32(e.Data[0]), false)
			}
		}
	}
	c.LockToDo, c.ActToDo, c.NrToDo, c.Stop = false, 0, 0, false
	return pending
}

// ToDoStop para a fila: a que está sendo executada para depois da ação
// atual; senão o jogador recebe o aviso.
// origin: TCreature::ToDoStop @0x080c2150 (cract.c)
func (r *Registry) ToDoStop(c *Creature, env ToDoEnv) {
	if c.LockToDo {
		c.Stop = true
		return
	}
	if c.Type == TypePlayer {
		env.SendSnapback(c)
	}
}

// ToDoAdd põe a ação no fim da fila. Uma fila que já está sendo
// executada é jogada fora antes (e o jogador recebe o aviso se tinha um
// passo).
// origin: TCreature::ToDoAdd @0x080c2190 (cract.c)
func (r *Registry) ToDoAdd(c *Creature, e ToDoEntry, env ToDoEnv) {
	if c.LockToDo && r.ToDoClear(c, env) && c.Type == TypePlayer {
		env.SendSnapback(c)
	}
	*c.toDo(c.NrToDo) = e
	c.NrToDo++
}

// ToDoStart começa a executar a fila (se tem algo): a primeira ação entra
// na ToDoQueue depois do atraso dela (pelo menos 1 ms).
// origin: TCreature::ToDoStart @0x080c2220 (cract.c)
func (r *Registry) ToDoStart(c *Creature, env ToDoEnv) {
	if c.NrToDo == 0 {
		return
	}
	c.LockToDo, c.ActToDo = true, 0
	d := r.CalculateDelay(c, env)
	if d < 1 {
		d = 1
	}
	r.ToDo.Insert(env.Milliseconds()+uint32(d), c.ID)
	c.NextWakeup = env.Milliseconds() + uint32(d)
}

// ToDoYield põe uma espera de agora e começa (se a fila não está sendo
// executada). Os outros campos da ação ficam com o lixo da pilha do
// original; aqui, zero.
// origin: TCreature::ToDoYield @0x080c22a0 (cract.c)
func (r *Registry) ToDoYield(c *Creature, env ToDoEnv) {
	if c.LockToDo {
		return
	}
	*c.toDo(c.NrToDo) = ToDoEntry{Code: TDWait, Data: [5]uint32{env.Milliseconds()}}
	c.NrToDo++
	r.ToDoStart(c, env)
}

// ToDoWait põe uma espera de ms milissegundos.
// origin: TCreature::ToDoWait @0x080c2320 (cract.c)
func (r *Registry) ToDoWait(c *Creature, ms int32, env ToDoEnv) {
	r.ToDoAdd(c, ToDoEntry{Code: TDWait, Data: [5]uint32{env.Milliseconds() + uint32(ms)}}, env)
}

// ToDoTalk põe uma fala: o texto e o destinatário vão para a tabela de
// strings dinâmicas. Sem texto, o original morre no strlen(NULL); aqui,
// os dois erros e um texto vazio.
// origin: TCreature::ToDoTalk @0x080c23d0 (cract.c)
func (r *Registry) ToDoTalk(c *Creature, mode int32, addressee, text *string, checkSpamming bool, env ToDoEnv) {
	var to uint32
	if addressee != nil {
		to = env.AddDynamicString(*addressee)
	}
	if text == nil {
		r.errorf("TCreature::ToDoTalk: Text ist NULL bei %s.\n", c.Name)
	}
	var t uint32
	if text != nil {
		t = env.AddDynamicString(*text)
	}
	if t == 0 {
		r.errorf("TCreature::ToDoTalk: TD.Text ist Null bei %s.\n", c.Name)
	}
	var check uint32
	if checkSpamming {
		check = 1
	}
	r.ToDoAdd(c, ToDoEntry{Code: TDTalk, Data: [5]uint32{t, uint32(mode), to, check}}, env)
}

// ToDoChangeState põe a mudança de estado (dos NPCs).
// origin: TCreature::ToDoChangeState @0x080c24f0 (cract.c)
func (r *Registry) ToDoChangeState(c *Creature, state int32, env ToDoEnv) {
	r.ToDoAdd(c, ToDoEntry{Code: TDChangeState, Data: [5]uint32{uint32(state)}}, env)
}

// ToDoRotate põe o giro para a direção (0 a 3; acima, lança -1).
// origin: TCreature::ToDoRotate @0x080c2880 (cract.c)
func (r *Registry) ToDoRotate(c *Creature, direction int32, env ToDoEnv) result.Result {
	if direction > rotateMax {
		return result.Error
	}
	r.ToDoAdd(c, ToDoEntry{Code: TDRotate, Data: [5]uint32{uint32(direction)}}, env)
	return result.NoError
}

// ToDoAttack põe o ataque: primeiro confere o alvo e anda até ele
// (CanToDoAttack); de longe, espera 100 ms antes.
// origin: TCreature::ToDoAttack @0x080c3870 (cract.c)
func (r *Registry) ToDoAttack(c *Creature, env ToDoAttackEnv) result.Result {
	if res := r.CanToDoAttack(c, env); res != result.NoError {
		return res
	}
	if r.GetDistance(c) != closeAttackRange {
		r.ToDoWait(c, attackWaitDelay, env)
	}
	r.ToDoAdd(c, ToDoEntry{Code: TDAttack}, env)
	return result.NoError
}

// CalculateDelay é quanto falta para a ação atual poder ser feita: andar
// espera o próximo passo; esperar, a hora dela (e o passo); usar com dois
// objetos, o próximo uso; atacar, o ataque e a magia. As outras, já.
// origin: TCreature::CalculateDelay @0x080c19d0 (cract.c)
func (r *Registry) CalculateDelay(c *Creature, env ToDoEnv) int32 {
	e := *c.toDo(c.ActToDo)
	ms := env.Milliseconds()
	if e.Code == TDGo && ms < c.EarliestWalkTime {
		return int32(c.EarliestWalkTime - ms)
	}
	if e.Code == TDUse && e.Data[1] != 0 && ms < c.EarliestMultiuseTime {
		return int32(c.EarliestMultiuseTime - ms)
	}
	if e.Code == TDAttack && (ms < c.EarliestAttackTime || ms < c.EarliestSpellTime) {
		return max(int32(c.EarliestAttackTime-ms), int32(c.EarliestSpellTime-ms))
	}
	if e.Code == TDWait && (ms < c.EarliestWalkTime || ms < e.Data[0]) {
		return int32(max(c.EarliestWalkTime, e.Data[0]) - ms)
	}
	return 0
}
