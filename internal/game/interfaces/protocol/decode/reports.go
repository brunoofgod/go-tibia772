package decode

import (
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Os relatórios: o comentário de erro, a entrada no arquivo de erros do
// cliente e a denúncia (receiving.c, fatia 5a).

// ReportEnv é o mundo dos relatórios.
type ReportEnv interface {
	Log(file, text string)                // Log (writer.c): uma linha já formatada
	CTime() string                        // ctime(time(NULL)), com a quebra de linha
	ConnName(c Conn) string               // TConnection::GetName
	Terminal(c Conn) (typ, version int32) // TConnection::TerminalType, TerminalVersion
	SendMessage(c Conn, mode int32, text string)
	CheckRight(id uint32, right int32) bool
	CheckBanishmentRight(id uint32, reason, action int32) bool
	IdentifyPlayer(name string, exact, ignoreGamemaster bool) (code int32, p *creature.Creature)
	PlayerIP(p *creature.Creature) string // TPlayer::IPAddress (o texto)
	CharacterID(name string) uint32
	CharacterName(name string) string
	CommunicationContext(id, statement uint32) (code, count int32, ctx uint32)
	PunishmentOrder(gm *creature.Creature, name string, ip *string, reason, action int32, comment string,
		count int32, ctx uint32, statement uint32, ipBan bool)
}

const (
	maxBugReport    = 0x400
	maxErrorTitle   = 0x41
	maxErrorDate    = 0x1b
	maxErrorReport  = 0x801
	maxErrorComment = 0x201
	maxViolation    = 0xc8
	wrapWidth       = 0x4a // a coluna da quebra (75 caracteres por linha)
	bugReportMode   = 0x15
	logSeparator    = "---------------------------------------------------------------------------\n"
	logHeader       = "%s - %d/%d - [%d,%d,%d] - %s"

	actionNamelock     = 1
	actionNameBan      = 3
	actionNameBanFinal = 5
	actionReport       = 6 // o relatório da fala
	rightIPBanish      = 6
	rightReadGM        = 14
	rightNoBanishment  = 11
	firstStatement     = 9 // os motivos das falas: 9 a 27 e o 29
	lastStatement      = 27
	destructive        = 29 // DESTRUCTIVE_BEHAVIOUR
	contextUnknown     = 1
	contextReported    = 2
)

// isPrint é o isprint do locale "C" (o char com sinal: os bytes acima de
// 127 não são).
func isPrint(c byte) bool { return c >= 0x20 && c <= 0x7e }

// header registra o cabeçalho do relatório: quem, o terminal, onde e quando.
func (m Commands) header(file string, c Conn) {
	x, y, z := m.Env.Position(c)
	typ, version := m.Report.Terminal(c)
	m.Report.Log(file, fmt.Sprintf(logHeader, m.Report.ConnName(c), typ, version, x, y, z, m.Report.CTime()))
}

// logWrapped registra o texto quebrado em linhas de até 75 caracteres: na
// quebra de linha do texto, no último espaço antes da coluna (pulando o
// espaço) ou, sem espaço, com um hífen.
func (m Commands) logWrapped(file, s string) {
	pos := 0
	for pos < len(s) {
		last := -1
		for i := 0; ; i++ {
			if pos+i >= len(s) {
				m.Report.Log(file, s[pos:]+"\n")
				pos += i
				break
			}
			if i > wrapWidth {
				if last == -1 {
					m.Report.Log(file, s[pos:pos+wrapWidth]+"-\n")
					pos += wrapWidth
				} else {
					m.Report.Log(file, s[pos:pos+last]+"\n")
					if s[pos+last] == ' ' {
						pos++
					} else if last == 0 {
						// Não reproduzido: o original não avança (uma
						// tabulação no começo da linha longa) e fica em
						// laço infinito; aqui, o resto não é registrado.
						return
					}
					pos += last
				}
				break
			}
			ch := s[pos+i]
			if ch == '\n' {
				m.Report.Log(file, s[pos:pos+i]+"\n")
				pos += i + 1
				break
			}
			if text.IsSpace(int32(int8(ch))) {
				last = i
			}
		}
	}
}

// CBugReport registra o comentário de erro do jogador (sem o fim que não
// se imprime) e agradece.
//
// origin: CBugReport @0x080d7d60 (receiving.c)
func (m Commands) CBugReport(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CBugReport: Connection ist NULL.\n")
		return nil
	}
	s, err := stream.ReadString(rb, maxBugReport)
	if err != nil {
		return err
	}
	for len(s) > 0 && !isPrint(s[len(s)-1]) {
		s = s[:len(s)-1]
	}
	if s == "" {
		return nil
	}
	m.header("bugreport", c)
	m.logWrapped("bugreport", s)
	m.Report.Log("bugreport", logSeparator)
	m.Report.SendMessage(c, bugReportMode, "Comment sent.")
	return nil
}

// CErrorFileEntry registra o relatório de erro do cliente: o título, a
// data, o relatório (as linhas não vazias) e o comentário (quebrado).
// QUIRK: o relatório que começa com uma quebra de linha não ganha a linha
// em branco antes do comentário.
//
// origin: CErrorFileEntry @0x080d8140 (receiving.c)
func (m Commands) CErrorFileEntry(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CErrorFileEntry: Connection ist NULL.\n")
		return nil
	}
	var fields [4]string
	for i, max := range [...]int32{maxErrorTitle, maxErrorDate, maxErrorReport, maxErrorComment} {
		s, err := stream.ReadString(rb, max)
		if err != nil {
			return err
		}
		fields[i] = s
	}
	title, date, report, comment := fields[0], fields[1], fields[2], fields[3]
	if report == "" && comment == "" {
		return nil
	}
	const file = "client-error"
	m.header(file, c)
	m.Report.Log(file, title+"\n")
	m.Report.Log(file, date+"\n")
	m.Report.Log(file, "\n")
	for _, line := range strings.Split(report, "\n") {
		if line != "" {
			m.Report.Log(file, line+"\n")
		}
	}
	if report != "" && report[0] != '\n' && comment != "" {
		m.Report.Log(file, "\n")
	}
	m.logWrapped(file, comment)
	m.Report.Log(file, logSeparator)
	return nil
}

// statementReason diz se o motivo é de fala (o que pede o contexto).
func statementReason(reason int32) bool {
	return (reason >= firstStatement && reason <= lastStatement) || reason == destructive
}

// CRuleViolation é a denúncia de um gamemaster: o nome, o motivo, a ação,
// o comentário, a fala (o número) e se bane o IP.
//
// origin: CRuleViolation @0x080dad90 (receiving.c)
func (m Commands) CRuleViolation(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CRuleViolation: Connection ist NULL.\n")
		return nil
	}
	gm := m.Env.Player(c)
	if gm == nil {
		return nil
	}
	name, err := stream.ReadString(rb, maxName)
	if err != nil {
		return err
	}
	name = text.Trim(name)
	var b [2]byte
	for i := range b {
		if b[i], err = rb.ReadByte(); err != nil {
			return err
		}
	}
	reason, action := int32(b[0]), int32(b[1])
	comment, err := stream.ReadString(rb, maxViolation)
	if err != nil {
		return err
	}
	statement, err := rb.ReadQuad()
	if err != nil {
		return err
	}
	ib, err := rb.ReadByte()
	if err != nil {
		return err
	}
	ipBan := ib != 0
	r := m.Report
	if !r.CheckBanishmentRight(gm.ID, reason, action) || (ipBan && !r.CheckRight(gm.ID, rightIPBanish)) {
		r.SendMessage(c, messageMode, "You have no authorization for this action.")
		return nil
	}
	if comment == "" {
		r.SendMessage(c, messageMode, "Please provide a comment for this report.")
		return nil
	}
	if action == actionReport && statement == 0 {
		r.SendMessage(c, messageMode, "Please provide a statement for this rule violation.")
		return nil
	}
	var ip *string
	if code, q := r.IdentifyPlayer(name, false, !r.CheckRight(gm.ID, rightReadGM)); code == 0 {
		if r.CheckRight(q.ID, rightNoBanishment) {
			switch action {
			case actionNamelock, actionNameBan, actionNameBanFinal:
				r.SendMessage(c, messageMode, "This name has already been approved.")
			case actionReport:
				r.SendMessage(c, messageMode, "Statement has already been reported.")
			default:
				r.SendMessage(c, messageMode, "You may not report a god or gamemaster.")
			}
			return nil
		}
		name = q.Name
		s := r.PlayerIP(q)
		ip = &s
	} else {
		if r.CharacterID(name) == 0 {
			m.Env.SendResult(c, resultNoSuchName)
			return nil
		}
		name = r.CharacterName(name)
		if ipBan {
			r.SendMessage(c, messageMode, "Player is not online. No IP address was banished.")
			ipBan = false
		}
	}
	count, ctx := int32(0), uint32(0)
	if statementReason(reason) && statement != 0 {
		id := gm.ID
		if action == actionReport {
			id = 0
		}
		var code int32
		code, count, ctx = r.CommunicationContext(id, statement)
		switch code {
		case contextUnknown:
			r.SendMessage(c, messageMode, "Statement is unknown. Perhaps it is too old?")
			return nil
		case contextReported:
			r.SendMessage(c, messageMode, "Statement has already been reported.")
			return nil
		}
	}
	r.PunishmentOrder(gm, name, ip, reason, action, comment, count, ctx, statement, ipBan)
	return nil
}
