// Package connection: estados de uma conexão de cliente (handshake -> logado -> fechando).
//
// Módulo network, camada domain (1: entidades e regras puras; sem I/O e sem goroutines).
//
// Origem no binário original: connections.c.
// O mapeamento função a função está em specs/inventory/tracking.csv.
package connection
