// Package event: eventos de domínio emitidos pelas regras (CreatureMoved, DamageApplied...). O protocolo os converte em pacotes na ordem original.
//
// Módulo game, camada domain (1: entidades e regras puras; sem I/O e sem goroutines).
//
// Origem no binário original: (novo: no original, regra e envio de pacote ficavam juntos).
// O mapeamento função a função está em specs/inventory/tracking.csv.
package event
