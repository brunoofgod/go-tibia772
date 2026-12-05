// Package accountdb: o banco do QueryManager embutido (as contas, os
// personagens, as punições, as casas e as estatísticas) sobre SQLite em Go
// puro, com as migrações numeradas e as senhas com bcrypt.
//
// Módulo session, camada infrastructure (4: drivers e pontes entre módulos).
//
// Origem no binário original: (novo; specs/modules/queryserver.md e ADR-009).
package accountdb
