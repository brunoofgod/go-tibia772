package account

import (
	"errors"
	"strings"
)

// O QueryManager embutido (specs/modules/queryserver.md): a conta, os
// personagens e as regras puras do login (o bloqueio por tentativas, o
// premium, os nomes). Não há binário original deste lado: as regras que não
// vêm do jogo verificado estão marcadas como escolha na spec.

// Sex é o sexo do personagem como o QueryManager o manda (o byte do
// loginGame).
type Sex byte

// Os sexos.
const (
	Male   Sex = 1
	Female Sex = 2
)

// Os limites do bloqueio por tentativas erradas (os textos do login:
// "Account disabled for five minutes", "IP address blocked for 30
// minutes").
const (
	MaxFailedLogins   = 5       // erradas seguidas na conta
	AccountBlockTime  = 5 * 60  // segundos
	MaxIPFailures     = 10      // erradas de um IP na janela
	IPFailureWindow   = 30 * 60 // segundos
	IPBlockTime       = 30 * 60 // segundos
	MaxNameLength     = 29      // o cliente lê o nome com max = 30
	MinNameLength     = 2
	MaxBuddies        = 100
	PlayerPageSize    = 10000 // LoadPlayers
	secondsPerDay     = 86400
	premiumForeverDay = 0xffff
)

// Account é uma conta.
type Account struct {
	Number       uint32
	PasswordHash string
	// PremiumUntil é a hora (Unix) em que o premium acaba; 0 sem premium.
	PremiumUntil int64
	Deleted      bool
	// FailedLogins são as senhas erradas seguidas; BlockedUntil, até quando
	// a conta está bloqueada por elas.
	FailedLogins int32
	BlockedUntil int64
	Rights       []string
}

// Premium diz se a conta tem premium agora.
func (a *Account) Premium(now int64) bool { return a.PremiumUntil > now }

// PremiumDays são os dias de premium que faltam (arredondados para cima),
// como o login server os mostra; 0 sem premium.
func (a *Account) PremiumDays(now int64) int {
	if !a.Premium(now) {
		return 0
	}
	d := (a.PremiumUntil - now + secondsPerDay - 1) / secondsPerDay
	if d > premiumForeverDay-1 {
		d = premiumForeverDay - 1
	}
	return int(d)
}

// AddPremium soma dias de premium a partir de agora ou do fim do atual.
func (a *Account) AddPremium(days int, now int64) {
	start := max(a.PremiumUntil, now)
	a.PremiumUntil = start + int64(days)*secondsPerDay
}

// Blocked diz se a conta está bloqueada por senhas erradas.
func (a *Account) Blocked(now int64) bool { return a.BlockedUntil > now }

// LoginFailed conta uma senha errada; na quinta seguida, bloqueia a conta
// por cinco minutos e recomeça a contagem.
func (a *Account) LoginFailed(now int64) {
	a.FailedLogins++
	if a.FailedLogins >= MaxFailedLogins {
		a.BlockedUntil = now + AccountBlockTime
		a.FailedLogins = 0
	}
}

// LoginSucceeded zera as senhas erradas.
func (a *Account) LoginSucceeded() { a.FailedLogins = 0 }

// HasRight diz se a lista tem o direito (os nomes do query.c, como
// "GAMEMASTER_BROADCAST").
func HasRight(rights []string, right string) bool {
	for _, r := range rights {
		if r == right {
			return true
		}
	}
	return false
}

// IPBlocked diz se as tentativas erradas de um IP na janela bloqueiam o
// login.
func IPBlocked(failures int) bool { return failures >= MaxIPFailures }

// Character é um personagem.
type Character struct {
	ID         uint32
	Account    uint32
	Name       string
	World      string
	Sex        Sex
	Guild      string
	Rank       string
	Title      string
	Level      int32
	Profession string
	Residence  string
	LastLogin  int64
	LastIP     string
	OnlineTime int64 // segundos
	Online     bool
	Deleted    bool
	Hidden     bool
	Kept       bool
	Namelock   bool
	Rights     []string
}

// Os erros dos nomes.
var (
	ErrNameLength = errors.New("o nome precisa ter de 2 a 29 letras")
	ErrNameChars  = errors.New("o nome só pode ter letras e espaços simples")
	ErrNameCase   = errors.New("cada palavra do nome começa com maiúscula")
)

// ValidName confere o nome de um personagem novo: de 2 a 29 caracteres,
// letras ASCII e espaços simples, cada palavra começando com maiúscula.
// [escolha] As regras de nome do site da CipSoft não estão no binário.
func ValidName(name string) error {
	if len(name) < MinNameLength || len(name) > MaxNameLength {
		return ErrNameLength
	}
	if strings.HasPrefix(name, " ") || strings.HasSuffix(name, " ") || strings.Contains(name, "  ") {
		return ErrNameChars
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if c != ' ' && !isLetter {
			return ErrNameChars
		}
		if (i == 0 || name[i-1] == ' ') && !(c >= 'A' && c <= 'Z') {
			return ErrNameCase
		}
	}
	return nil
}
