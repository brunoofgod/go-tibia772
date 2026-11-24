// Package waitinglist: fila de espera de login quando o mundo está cheio.
//
// Módulo session, camada domain (1: entidades e regras puras; sem I/O e sem goroutines).
//
// Origem no binário original: communication.c (TWaitinglistEntry).
// O mapeamento função a função está em specs/inventory/tracking.csv.
package waitinglist
