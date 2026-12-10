package accountdb

import (
	"database/sql"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
)

// Import grava, numa transação só, contas com o hash da senha já calculado e
// personagens com o id escolhido por quem chama (o id é o nome do arquivo
// .usr). Uma linha com número, id ou nome repetido substitui a anterior.
func (s *Store) Import(accounts []account.Account, characters []account.Character) error {
	return s.tx(func(tx *sql.Tx) error {
		insA, err := tx.Prepare(`INSERT OR REPLACE INTO accounts (number, password_hash, premium_until, deleted, blocked_until)
			VALUES (?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer insA.Close()
		for _, a := range accounts {
			if _, err := insA.Exec(a.Number, a.PasswordHash, a.PremiumUntil, b2i(a.Deleted), a.BlockedUntil); err != nil {
				return fmt.Errorf("conta %d: %w", a.Number, err)
			}
		}
		insC, err := tx.Prepare(`INSERT OR REPLACE INTO characters (id, account, name, world, sex, level, profession,
			residence, last_login, last_ip, deleted, hidden) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer insC.Close()
		for _, c := range characters {
			if _, err := insC.Exec(c.ID, c.Account, c.Name, c.World, c.Sex, c.Level, c.Profession, c.Residence,
				c.LastLogin, c.LastIP, b2i(c.Deleted), b2i(c.Hidden)); err != nil {
				return fmt.Errorf("personagem %d %q: %w", c.ID, c.Name, err)
			}
		}
		return nil
	})
}
