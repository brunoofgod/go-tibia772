// Package item: tipos de item (objects.srv), instâncias, containers e flags.
//
// Catalog guarda os tipos de objeto, os tipos com papel especial e a
// conversão do formato antigo; ObjectType é uma referência a um tipo.
//
// Módulo game, camada domain (1: entidades e regras puras; sem I/O e sem goroutines).
//
// Origem no binário original: objects.c, info.c.
// O mapeamento função a função está em specs/inventory/tracking.csv.
package item
