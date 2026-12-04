// Package decode lê os comandos que o cliente manda (receiving.c) e os
// passa ao jogo.
package decode

import (
	"errors"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// Conn é a conexão (o TConnection do original), opaca; nil é o NULL.
type Conn any

// Env é o mundo dos comandos (fatia 1): o log, a conexão, o mapa e a fila
// de ações do jogador. Os que lançam RESULT no original devolvem error (um
// result.Result).
type Env interface {
	Error(text string)
	Print(level int32, text string)
	State(c Conn) int32               // TConnection::State
	Player(c Conn) *creature.Creature // TConnection::GetPlayer (nil: nenhum)
	Position(c Conn) (x, y, z int32)  // TConnection::GetPosition
	IsVisible(c Conn, x, y, z int32) bool
	IsOnMap(x, y, z int32) bool
	ObjectTypeExists(t int32) bool
	ToDoClear(p *creature.Creature) (bool, error)
	ToDoAdd(p *creature.Creature, e creature.ToDoEntry) error
	ToDoStart(p *creature.Creature) error
	ToDoYield(p *creature.Creature)
	ToDoStop(p *creature.Creature)
	ToDoRotate(p *creature.Creature, direction int32) error
	SendSnapback(c Conn)
	SendResult(c Conn, r result.Result)
	SendFieldData(c Conn, x, y, z int32)
	GetObject(id uint32, x, y, z, rnum int32, t item.ObjectType) world.Object
	ObjectExists(obj world.Object) bool
	Look(id uint32, obj world.Object) error
	ObjectType(t int32) item.ObjectType // o ObjectType do número
}

// Os estados da conexão (TConnection::State) que importam aos comandos.
const (
	stateGame  = 4 // no jogo
	stateDying = 5
	stateDead  = 6
)

// Os comandos (o primeiro byte do pacote) que esta fatia usa.
const (
	cmdLogout      = 0x14
	cmdPing        = 0x1e
	cmdLookAtPoint = 0x8c
	cmdGetObject   = 0x78 // o número que GetObjectType põe no log
	cmdRefresh     = 0xc9
	cmdBugReport   = 0xe6
	cmdErrorFile   = 0xe8
	specialX       = 0xffff // x das coordenadas especiais (corpo, containers)
	printLevel     = 3
)

// Commands é o leitor de comandos.
type Commands struct {
	Env      Env
	Chat     ChatEnv     // as falas e os canais (fatia 2)
	Objects  ObjectEnv   // os objetos (fatia 3a)
	Use      UseEnv      // usar com outro (fatia 3b)
	Player   PlayerEnv   // o jogador e o grupo (fatia 4)
	Report   ReportEnv   // os relatórios (fatia 5a)
	Dispatch DispatchEnv // o despacho (fatia 5b)
}

func (m Commands) errorf(format string, args ...any) { m.Env.Error(fmt.Sprintf(format, args...)) }
func (m Commands) printf(format string, args ...any) {
	m.Env.Print(printLevel, fmt.Sprintf(format, args...))
}

// caught diz se err é um RESULT, que o comando pega; o resto (o erro de
// leitura) sobe.
func caught(err error) (result.Result, bool) {
	var r result.Result
	return r, errors.As(err, &r)
}

// CommandAllowed diz se o comando cmd vale no estado da conexão: no jogo,
// todos menos os do login (10 e 11); morrendo ou morto, só sair, o ping,
// o relatório de erro e a entrada no arquivo de erros.
//
// origin: CommandAllowed @0x080d6770 (receiving.c)
func (m Commands) CommandAllowed(c Conn, cmd uint16) bool {
	if c == nil {
		m.errorf("CommandAllowed: Connection ist NULL.\n")
		return false
	}
	switch state := m.Env.State(c); {
	case state == stateGame:
		return cmd-10 > 1
	case state < stateGame || state > stateDead:
		m.errorf("CommandAllowed: Ung\xfcltiger Verbindungsstatus %d bei Kommando %d.\n", state, cmd)
		return false
	}
	return cmd == cmdBugReport || cmd == cmdErrorFile || cmd == cmdPing || cmd == cmdLogout
}

// CheckSpecialCoordinates confere as coordenadas de um comando: as do mapa
// precisam estar nele; as especiais (x 0xffff) são o corpo (y 1–10) e os
// containers (y 64–79), e y 0 vale só com allowZero.
//
// origin: CheckSpecialCoordinates @0x080d6800 (receiving.c)
func (m Commands) CheckSpecialCoordinates(cmd, x, y, z int32, allowZero bool) bool {
	if x != specialX {
		return m.Env.IsOnMap(x, y, z)
	}
	if y == 0 {
		return allowZero
	}
	if uint32(y-11) <= 0x34 || y > 0x4f {
		m.printf("CheckSpecialCoordinates: Ung\xfcltige Koordinaten [%d,%d,%d] bei Kommando %d.\n", x, y, z, cmd)
		return false
	}
	return true
}

// CheckVisibility diz se a conexão vê o campo; senão registra.
//
// origin: CheckVisibility @0x080d6890 (receiving.c)
func (m Commands) CheckVisibility(cmd int32, c Conn, x, y, z int32) bool {
	if c == nil {
		m.errorf("CheckVisibility: Connection ist NULL.\n")
		return false
	}
	if m.Env.IsVisible(c, x, y, z) {
		return true
	}
	px, py, pz := m.Env.Position(c)
	m.printf("CheckVisibility: Feld [%d,%d,%d] ist von [%d,%d,%d] aus nicht sichtbar bei Kommando %d.\n",
		x, y, z, px, py, pz, cmd)
	return false
}

// CheckObjectType diz se o tipo existe; senão registra.
//
// origin: CheckObjectType @0x080d6950 (receiving.c)
func (m Commands) CheckObjectType(cmd, t int32) bool {
	if m.Env.ObjectTypeExists(t) {
		return true
	}
	m.printf("CheckObjectType: Ung\xfcltiger Objekttyp %d bei Kommando %d.\n", t, cmd)
	return false
}

// GetObjectType é o tipo t do cliente, ou o tipo 0 se não existe.
//
// origin: GetObjectType @0x080d69a0 (receiving.c)
func (m Commands) GetObjectType(t uint16) item.ObjectType {
	if m.CheckObjectType(cmdGetObject, int32(t)) {
		return m.Env.ObjectType(int32(t))
	}
	return m.Env.ObjectType(0)
}

// goTo é o corpo comum de CGoDirection e CGoPath: esvazia a fila (o passo
// jogado fora volta ao cliente), põe os passos de add e começa; o RESULT
// volta ao cliente e o jogador espera.
func (m Commands) goTo(c Conn, p *creature.Creature, add func() error) error {
	err := func() error {
		pending, err := m.Env.ToDoClear(p)
		if err != nil {
			return err
		}
		if pending {
			m.Env.SendSnapback(c)
		}
		if err := add(); err != nil {
			return err
		}
		return m.Env.ToDoStart(p)
	}()
	if r, ok := caught(err); ok {
		m.Env.SendResult(c, r)
		m.Env.ToDoYield(p)
		return nil
	}
	return err
}

// goStep é a ação de andar até o campo.
func goStep(x, y, z int32) creature.ToDoEntry {
	return creature.ToDoEntry{Code: creature.TDGo, Data: [5]uint32{uint32(x), uint32(y), uint32(z)}}
}

// CGoDirection anda um passo na direção (dx, dy).
//
// origin: CGoDirection @0x080d6a20 (receiving.c)
func (m Commands) CGoDirection(c Conn, dx, dy int32) error {
	if c == nil {
		m.errorf("CGoDirection: Connection ist NULL.\n")
		return nil
	}
	x, y, z := m.Env.Position(c)
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	return m.goTo(c, p, func() error { return m.Env.ToDoAdd(p, goStep(x+dx, y+dy, z)) })
}

// pathSteps são os passos de CGoPath (1 leste, 2 nordeste, 3 norte, 4
// noroeste, 5 oeste, 6 sudoeste, 7 sul, 8 sudeste); o 0 e os outros não
// andam.
var pathSteps = [...][2]int32{1: {1, 0}, 2: {1, -1}, 3: {0, -1}, 4: {-1, -1}, 5: {-1, 0}, 6: {-1, 1},
	7: {0, 1}, 8: {1, 1}}

// CGoPath anda o caminho que o cliente mandou: quantos passos e a direção
// de cada um.
//
// origin: CGoPath @0x080d6b20 (receiving.c)
func (m Commands) CGoPath(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CGoPath: Connection ist NULL.\n")
		return nil
	}
	n, err := rb.ReadByte()
	if err != nil {
		return err
	}
	x, y, z := m.Env.Position(c)
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	return m.goTo(c, p, func() error {
		for i := 0; i < int(n); i++ {
			d, err := rb.ReadByte()
			if err != nil {
				return err
			}
			if d == 0 || int(d) >= len(pathSteps) {
				continue
			}
			x, y = x+pathSteps[d][0], y+pathSteps[d][1]
			if err := m.Env.ToDoAdd(p, goStep(x, y, z)); err != nil {
				return err
			}
		}
		return nil
	})
}

// CStop para o jogador.
//
// origin: CStop @0x080d6ca0 (receiving.c)
func (m Commands) CStop(c Conn) {
	if c == nil {
		m.errorf("CGoStop: Connection ist NULL.\n")
		return
	}
	if p := m.Env.Player(c); p != nil {
		m.Env.ToDoStop(p)
	}
}

// CRotate vira o jogador para a direção (0 a 3; as outras não fazem nada).
//
// origin: CRotate @0x080d7cb0 (receiving.c)
func (m Commands) CRotate(c Conn, direction int32) error {
	if c == nil {
		m.errorf("CRotate: Connection ist NULL.\n")
		return nil
	}
	if uint32(direction) > 3 {
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	err := m.Env.ToDoRotate(p, direction)
	if err == nil {
		err = m.Env.ToDoStart(p)
	}
	if r, ok := caught(err); ok {
		m.Env.SendResult(c, r)
		m.Env.ToDoYield(p)
		return nil
	}
	return err
}

// readPoint lê as coordenadas de um comando: x e y (2 bytes) e z.
func readPoint(rb *stream.ReadBuffer) (x, y, z int32, err error) {
	wx, err := rb.ReadWord()
	if err != nil {
		return 0, 0, 0, err
	}
	wy, err := rb.ReadWord()
	if err != nil {
		return 0, 0, 0, err
	}
	bz, err := rb.ReadByte()
	if err != nil {
		return 0, 0, 0, err
	}
	return int32(wx), int32(wy), int32(bz), nil
}

// CLookAtPoint olha a coisa de cima do campo (ou da posição especial: o
// z é a posição no container).
//
// origin: CLookAtPoint @0x080d6ce0 (receiving.c)
func (m Commands) CLookAtPoint(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CLookAtPoint: Connection ist NULL.\n")
		return nil
	}
	x, y, z, err := readPoint(rb)
	if err != nil {
		return err
	}
	if !m.CheckSpecialCoordinates(cmdLookAtPoint, x, y, z, false) {
		return nil
	}
	if x != specialX && !m.CheckVisibility(cmdLookAtPoint, c, x, y, z) {
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	rnum := int32(-1)
	if x == specialX {
		rnum = z
	}
	obj := m.Env.GetObject(p.ID, x, y, z, rnum, m.Env.ObjectType(0))
	if !m.Env.ObjectExists(obj) {
		return nil
	}
	err = m.Env.Look(p.ID, obj)
	if r, ok := caught(err); ok {
		m.Env.SendResult(c, r)
		return nil
	}
	return err
}

// CRefreshField manda de novo o campo que o cliente pediu.
//
// origin: CRefreshField @0x080d6f00 (receiving.c)
func (m Commands) CRefreshField(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CRefreshField: Connection ist NULL.\n")
		return nil
	}
	x, y, z, err := readPoint(rb)
	if err != nil {
		return err
	}
	if !m.Env.IsOnMap(x, y, z) || !m.CheckVisibility(cmdRefresh, c, x, y, z) {
		return nil
	}
	m.Env.SendFieldData(c, x, y, z)
	return nil
}
