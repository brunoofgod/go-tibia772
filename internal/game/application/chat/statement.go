package chat

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
)

// O registro das falas (operate.c): cada fala recebe um número e fica
// guardada por meia hora, com quem a ouviu, para que uma denúncia possa
// mandar o contexto (as falas em volta) aos gamemasters.

// Statement é uma fala registrada (o TStatement original). O texto é um
// número da tabela de textos dinâmicos.
type Statement struct {
	ID        uint32
	Time      uint32
	Character uint32
	Mode      int32
	Channel   int32
	Text      uint32
	Reported  bool
}

// Listener é quem ouviu uma fala (o TListener original).
type Listener struct {
	Statement uint32
	Character uint32
}

// ReportedStatement é uma fala do contexto de uma denúncia (o
// TReportedStatement original), com o texto copiado. O ID zerado marca a
// fala cortada por falta de espaço.
type ReportedStatement struct {
	ID        uint32
	Time      uint32
	Character uint32
	Mode      int32
	Channel   int32
	Text      string
}

// DynamicStrings é a tabela de textos dinâmicos (strings.c).
type DynamicStrings interface {
	Add(s string) (uint32, error)
	Get(number uint32) (string, error)
	Delete(number uint32) error
}

const (
	rightLogListener = 13   // o direito de quem tem as falas ouvidas registradas
	statementKeep    = 1800 // segundos que uma fala fica registrada
	contextBefore    = 180  // o contexto: as falas até 3 minutos antes
	contextAfter     = 60   // e até 1 minuto depois da denunciada
	contextOverhead  = 46   // bytes de cada fala além do texto
)

// Communication é o registro das falas: as filas das falas e de quem as
// ouviu, e o último número dado.
type Communication struct {
	LastID     uint32
	Statements []Statement
	Listeners  []Listener
	// MaxPlayers é o limite de jogadores (o espaço do contexto cresce com ele).
	MaxPlayers int32
	Now        func() uint32
	Strings    DynamicStrings
	CheckRight func(id uint32, right int32) bool
	Log        ChannelLog
}

func (m *Communication) errorf(format string, args ...any) {
	m.Log.Error(fmt.Sprintf(format, args...))
}

// LogStatement registra uma fala e devolve o número dela (0 sem texto ou
// sem personagem).
// origin: LogCommunication @0x0809a890 (operate.c)
func (m *Communication) LogStatement(character uint32, mode, channel int32, text *string) uint32 {
	if text == nil {
		m.errorf("LogCommunication: Text ist NULL.\n")
		return 0
	}
	if character == 0 {
		m.errorf("LogCommunication: CharacterID ist Null.\n")
		return 0
	}
	m.LastID++
	s := Statement{ID: m.LastID, Time: m.Now(), Character: character, Mode: mode, Channel: channel}
	id, err := m.Strings.Add(*text)
	if err != nil {
		m.Log.Error(err.Error())
	}
	s.Text = id
	m.Statements = append(m.Statements, s)
	return m.LastID
}

// LogListener registra que o jogador ouviu a fala (só quem tem o direito
// 13) e devolve o número dela (0 se não registrou).
// origin: LogListener @0x0809a920 (operate.c)
func (m *Communication) LogListener(statement uint32, p *player.Player) uint32 {
	if statement == 0 || p == nil || !m.CheckRight(p.ID, rightLogListener) {
		return 0
	}
	m.Listeners = append(m.Listeners, Listener{Statement: statement, Character: p.ID})
	return statement
}

// Process apaga as falas de mais de meia hora e quem as ouviu.
// origin: ProcessCommunicationControl @0x0809a990 (operate.c)
func (m *Communication) Process() {
	limit := m.Now() - statementKeep
	for len(m.Statements) > 0 && m.Statements[0].Time < limit {
		if err := m.Strings.Delete(m.Statements[0].Text); err != nil {
			m.Log.Error(err.Error())
		}
		m.Statements = m.Statements[1:]
	}
	first := uint32(0)
	if len(m.Statements) > 0 {
		first = m.Statements[0].ID
	}
	for len(m.Listeners) > 0 && m.Listeners[0].Statement < first {
		m.Listeners = m.Listeners[1:]
	}
}

// Context monta o contexto da fala denunciada: as falas de 3 minutos antes
// a 1 minuto depois dela. Com o personagem 0 (a denúncia num canal), as do
// mesmo canal; senão, as que o personagem ouviu. O contexto tem um limite
// de bytes: passado ele, as falas depois da denunciada são cortadas, e no
// fim as do começo perdem o ID até caber. Devolve 0 (a fala fica
// denunciada), 1 (não achou, não podia ser denunciada ou não está no
// contexto) ou 2 (já denunciada). count é tocado como no original: zerado
// quando a montagem começa.
// origin: GetCommunicationContext @0x0809ab60 (operate.c)
func (m *Communication) Context(character, statement uint32, count *int32) (int, []ReportedStatement) {
	k := len(m.Statements) - 1
	for k >= 0 && m.Statements[k].ID != statement {
		k--
	}
	if k < 0 {
		return 1, nil
	}
	s := &m.Statements[k]
	if character == 0 {
		if !reportableMode(s.Mode) || !(s.Channel >= 4 && s.Channel <= 7 || s.Channel == 2) {
			m.errorf("GetCommunicationContext: \xc4u\xdferung d\xfcrfte nicht gemeldet werden.\n")
			return 1, nil
		}
	}
	if s.Reported {
		return 2, nil
	}
	*count = 0
	found := false
	free := max(66*m.MaxPlayers+2, 0x4000) - 287
	var out []ReportedStatement
	li := 0
	for i := range m.Statements {
		e := &m.Statements[i]
		if int32(e.Time) < int32(s.Time)-contextBefore || int32(e.Time) > int32(s.Time)+contextAfter {
			continue
		}
		if free <= 0 && e.Time > s.Time {
			m.errorf("GetCommunicationContext: Kontext wird zu gro\xdf. Schneide Ende ab.\n")
			break
		}
		if character == 0 {
			if !reportableMode(e.Mode) || e.Channel != s.Channel {
				continue
			}
		} else {
			for li < len(m.Listeners) && m.Listeners[li].Statement < e.ID {
				li++
			}
			for li < len(m.Listeners) && m.Listeners[li].Statement == e.ID && m.Listeners[li].Character != character {
				li++
			}
			if li >= len(m.Listeners) || m.Listeners[li].Statement > e.ID {
				continue
			}
		}
		text, err := m.Strings.Get(e.Text)
		if err != nil {
			m.Log.Error(err.Error())
		}
		out = append(out, ReportedStatement{ID: e.ID, Time: e.Time, Character: e.Character, Mode: e.Mode,
			Channel: e.Channel, Text: text})
		free -= int32(len(text)) + contextOverhead
		*count++
		if e.ID == statement {
			found = true
		}
	}
	if free < 0 {
		m.errorf("GetCommunicationContext: Kontext wird um %d Bytes zu gro\xdf. L\xf6sche Anfang.\n", -free)
		for j := 0; j < int(*count) && free < 0; j++ {
			if out[j].ID != statement {
				out[j].ID = 0
				free += int32(len(out[j].Text)) + contextOverhead
			}
		}
		if free < 0 {
			m.errorf("GetCommunicationContext: FreeSpace ist immer noch negativ (%d).\n", free)
		}
	}
	if !found {
		m.errorf("GetCommunicationContext: Statement ist nicht im Kontext enthalten.\n")
		return 1, nil
	}
	s.Reported = true
	return 0, out
}

// reportableMode: as falas que podem ser denunciadas num canal (5, 10 e 12).
func reportableMode(mode int32) bool { return mode == 5 || mode == 10 || mode == 12 }
