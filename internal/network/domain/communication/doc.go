// Package communication: a carga da rede (o histórico, a detecção do lag e
// a admissão das contas grátis depois dele), o contador das conexões ativas
// e a fila de espera do login.
//
// Módulo network, camada domain (1: entidades e regras puras; sem I/O e sem
// goroutines).
//
// Origem no binário original: communication.c.
// O mapeamento função a função está em specs/inventory/tracking.csv.
package communication
