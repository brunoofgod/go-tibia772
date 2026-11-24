// Package text: utilitários de texto do servidor original, puros e
// compartilhados por todos os módulos (game, session, network).
//
// Fica no shared kernel (sem camada): o tools/archlint garante que só
// importe a stdlib pura.
//
// Strings são sequências de bytes Latin-1, como no original e no protocolo
// do cliente 7.72, e não UTF-8: "ä" é o byte 0xE4. As funções de caractere
// recebem int32 como o int do original. Onde o original passava um char
// com sinal (movsbl), os chamadores daqui fazem int32(int8(b)), e isso
// importa: IsAlpha só reconhece as letras alemãs nos valores negativos.
//
// Origem: strings.c inteiro (menos as tabelas de strings) e as funções de
// caractere de mudinc.c. O mapeamento está em specs/inventory/tracking.csv.
package text
