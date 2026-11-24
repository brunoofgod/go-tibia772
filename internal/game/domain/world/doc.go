// Package world: mundo: tiles, setores, consultas espaciais (quem vê o quê, caminhos).
//
// Store guarda todos os objetos (blocos, lista livre, tabela hash) e os
// setores do mapa, trocando com o disco os setores usados há mais tempo.
//
// Módulo game, camada domain (1: entidades e regras puras; sem I/O e sem goroutines).
//
// Origem no binário original: map.c, info.c.
// O mapeamento função a função está em specs/inventory/tracking.csv.
package world
