package objectinfo

// Os direitos que CheckBanishmentRight confere (RIGHT do original).
const (
	rightNotation        = 1  // NOTATION
	rightNamelock        = 2  // NAMELOCK
	rightStatementReport = 3  // STATEMENT_REPORT
	rightBanishment      = 4  // BANISHMENT
	rightFinalWarning    = 5  // FINAL_WARNING
	firstReasonRight     = 18 // NAME_INSULTING: o motivo 0
)

// NumRightBytes é o tamanho de TPlayer.Rights (96 bits).
const NumRightBytes = 12

// banishmentReasons são os motivos de punição 0–31 (os direitos 18–49).
var banishmentReasons = [...]string{"NAME_INSULTING", "NAME_SENTENCE", "NAME_NONSENSICAL_LETTERS",
	"NAME_BADLY_FORMATTED", "NAME_NO_PERSON", "NAME_CELEBRITY", "NAME_COUNTRY", "NAME_FAKE_IDENTITY",
	"NAME_FAKE_POSITION", "STATEMENT_INSULTING", "STATEMENT_SPAMMING", "STATEMENT_ADVERT_OFFTOPIC",
	"STATEMENT_ADVERT_MONEY", "STATEMENT_NON_ENGLISH", "STATEMENT_CHANNEL_OFFTOPIC",
	"STATEMENT_VIOLATION_INCITING", "CHEATING_BUG_ABUSE", "CHEATING_GAME_WEAKNESS", "CHEATING_MACRO_USE",
	"CHEATING_MODIFIED_CLIENT", "CHEATING_HACKING", "CHEATING_MULTI_CLIENT", "CHEATING_ACCOUNT_TRADING",
	"CHEATING_ACCOUNT_SHARING", "GAMEMASTER_THREATENING", "GAMEMASTER_PRETENDING", "GAMEMASTER_INFLUENCE",
	"GAMEMASTER_FALSE_REPORTS", "KILLING_EXCESSIVE_UNJUSTIFIED", "DESTRUCTIVE_BEHAVIOUR", "SPOILING_AUCTION",
	"INVALID_PAYMENT"}

// CheckRight diz se o jogador tem o direito right (um bit de
// TPlayer.Rights).
// origin: CheckRight @0x08071b30 (info.c)
func (n Info) CheckRight(id uint32, right int32) bool {
	r := n.PlayerRights(id)
	if r == nil {
		n.errorf("CheckRight: Spieler existiert nicht; Right=%d.\n", right)
		return false
	}
	if right < 0 || right/8 >= NumRightBytes {
		n.errorf("CheckRight: Ung\xfcltige Rechtnummer %d.\n", right)
		return false
	}
	return r[right/8]>>(right%8)&1 != 0
}

// CheckBanishmentRight diz se o gamemaster id pode tomar a ação (0 nota,
// 1 bloqueio do nome, 2 banimento, 3 nome e banimento, 4 banimento e
// último aviso, 5 os três, 6 relatório das falas) pelo motivo reason: ele
// precisa do direito do motivo e dos da ação; as ações de nome só valem
// para os motivos de nome, e as de banimento sem nome só para os outros.
// QUIRK: o relatório das falas vale para os motivos 9–27 (falas, trapaça e
// gamemaster) e também para o 29 (DESTRUCTIVE_BEHAVIOUR), mas não para o
// 28 nem para os de nome.
// origin: CheckBanishmentRight @0x08071bb0 (info.c)
func (n Info) CheckBanishmentRight(id uint32, reason, action int32) bool {
	if n.PlayerRights(id) == nil {
		n.errorf("CheckBanishmentRight: Spieler existiert nicht.\n")
		return false
	}
	if reason < 0 || reason > 31 {
		n.errorf("CheckBanishmentRight: Ung\xfcltiger Banngrund %d von Spieler %d.\n", reason, int32(id))
		return false
	}
	if action < 0 || action > 6 {
		n.errorf("CheckBanishmentRight: Ung\xfcltige Aktion %d von Spieler %d.\n", action, int32(id))
		return false
	}
	r := reason + firstReasonRight
	if !n.CheckRight(id, r) {
		return false
	}
	name := r >= 18 && r <= 26
	switch action {
	case 0:
		return n.CheckRight(id, rightNotation)
	case 1:
		return name && n.CheckRight(id, rightNamelock)
	case 2:
		return !name && n.CheckRight(id, rightBanishment)
	case 3:
		return name && n.CheckRight(id, rightNamelock) && n.CheckRight(id, rightBanishment)
	case 4:
		return !name && n.CheckRight(id, rightBanishment) && n.CheckRight(id, rightFinalWarning)
	case 5:
		return name && n.CheckRight(id, rightNamelock) && n.CheckRight(id, rightBanishment) &&
			n.CheckRight(id, rightFinalWarning)
	}
	return ((r >= 27 && r <= 45) || reason == 29) && n.CheckRight(id, rightStatementReport)
}

// BanishmentReason é o nome do motivo 0–31; outro é erro e dá "".
// origin: GetBanishmentReason @0x08071f70 (info.c)
func (n Info) BanishmentReason(reason int32) string {
	if uint32(reason) > 31 {
		n.errorf("GetBanishmentReason: Ung\xfcltiger Verbannungsgrund %d.\n", reason)
		return ""
	}
	return banishmentReasons[reason]
}
