// Package mail: envio de e-mail pelo sendmail local, como o original fazia
// para avisos automáticos.
//
// Área sem camada: não é checada pelo go-cleanarch; regras extras no tools/archlint.
//
// Origem no binário original: utils.c (SendMail, RemoveZombie).
// O mapeamento função a função está em specs/inventory/tracking.csv.
package mail
