package punishment

// As punições que o jogo manda ao QueryManager (setNotation, setNamelock,
// banishAccount, banishIPAddress) e as regras puras delas. A escala dos
// banimentos não está no binário: é uma escolha documentada em
// specs/modules/queryserver.md.

// Kind é o tipo da punição.
type Kind byte

// Os tipos.
const (
	Notation Kind = iota + 1
	Namelock
	AccountBanishment
	IPBanishment
)

// Os prazos da escala dos banimentos.
const (
	FirstBanishmentDays = 7
	FinalWarningDays    = 30
	// Forever são os dias de "para sempre" (o 0xff que o cliente lê como -1).
	Forever = -1
	// NotationsForBanishment é a anotação que vira banimento.
	NotationsForBanishment = 5
	secondsPerDay          = 86400
)

// Punishment é uma punição registrada.
type Punishment struct {
	ID        uint32
	Kind      Kind
	Account   uint32
	Character uint32
	IP        string
	// Gamemaster é o personagem que puniu.
	Gamemaster uint32
	Reason     string
	Comment    string
	Time       int64
	// Until é quando ela acaba; 0 é para sempre (ou não expira, nas
	// anotações e nos namelocks).
	Until        int64
	FinalWarning bool
}

// Active diz se a punição vale agora.
func (p *Punishment) Active(now int64) bool { return p.Until == 0 || p.Until > now }

// NextBanishment é o próximo banimento da conta: os dias (Forever para
// sempre) e se é o aviso final. previous são os banimentos anteriores e
// hadFinal diz se algum deles foi o aviso final.
func NextBanishment(previous int, hadFinal, finalRequested bool) (days int, final bool) {
	switch {
	case hadFinal:
		return Forever, false
	case finalRequested || previous >= 1:
		return FinalWarningDays, true
	}
	return FirstBanishmentDays, false
}

// Until é o fim de um banimento de days dias começando em now (0 para
// sempre).
func Until(days int, now int64) int64 {
	if days == Forever {
		return 0
	}
	return now + int64(days)*secondsPerDay
}

// DaysByte é o byte dos dias da resposta do banishAccount (0xff para
// sempre).
func DaysByte(days int) byte {
	if days == Forever || days > 0xfe {
		return 0xff
	}
	return byte(days)
}
