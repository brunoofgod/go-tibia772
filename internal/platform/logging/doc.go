// Package logging: escrita de logs (game.log, error.log, lag.log...) no mesmo formato de linha do original, para o L3 comparar logs.
//
// Área sem camada: não é checada pelo go-cleanarch; regras extras no tools/archlint.
//
// Origem no binário original: writer.c (parte de log), utils.c.
// O mapeamento função a função está em specs/inventory/tracking.csv.
package logging
