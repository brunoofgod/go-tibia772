// Package objectscript: listas de objetos no formato de script
// ("{tipo atributo=valor …, tipo …}") e a conversão para o formato binário
// de world.Store.LoadObjects, usadas nos arquivos de setor e de personagem.
//
// Módulo game, camada interfaces (3: tradução de formatos; nunca importa infrastructure).
//
// Origem no binário original: map.c (LoadObjects(TReadScriptFile&, …),
// SaveObjects(TReadStream&, …)). O mapeamento está em specs/inventory/tracking.csv.
package objectscript

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// Lista de objetos no script ("{tipo atributo=valor …, tipo …}") e no
// formato binário de world.Store.LoadObjects.

const (
	endOfList       = 0xffff
	endOfAttributes = 0xff
	maxTextLength   = 0x1000
	// HelpBufferSize é o tamanho inicial do buffer da conversão.
	HelpBufferSize = 0x10000
)

// Read lê de r a lista de objetos que começa em "{" e a converte
// para o formato binário em w (nada é gravado com skip). Lança "unknown
// object type" para um tipo que não existe em cat e "unknown attribute"
// para um nome de atributo desconhecido.
//
// Depois dos atributos de um objeto, um símbolo qualquer (normalmente ","
// ou "}") encerra os atributos; ele é examinado de novo como início do
// próximo objeto.
//
// origin: LoadObjects(TReadScriptFile&, TWriteStream&, bool) @0x0805c3f0 (map.c)
func Read(r *script.Reader, w *stream.DynamicWriteBuffer, skip bool, cat *item.Catalog) {
	put := func(write func() error) {
		if !skip {
			_ = write() // o buffer dinâmico cresce: não falha
		}
	}
	depth, expectType := 1, true
	r.ReadSymbol('{')
	r.NextToken()
	for depth > 0 {
		if expectType {
			if r.Token() == script.Special {
				if r.GetSpecial() == '}' {
					put(func() error { return w.WriteWord(endOfList) })
					depth--
					expectType = false
					if depth <= 0 {
						return
					}
					r.NextToken()
					continue
				}
				if r.GetSpecial() == ',' {
					r.NextToken()
				}
			}
			t := uint16(r.GetNumber())
			if !cat.Exists(int32(t)) {
				script.Throw("unknown object type")
			}
			put(func() error { return w.WriteWord(t) })
			expectType = false
			r.NextToken()
			continue
		}
		if r.Token() == script.Special {
			put(func() error { return w.WriteByte(endOfAttributes) })
			expectType = true
			continue
		}
		a := item.InstanceAttributeByName(r.GetIdentifier())
		if a == -1 {
			script.Throw("unknown attribute")
		}
		r.ReadSymbol('=')
		put(func() error { return w.WriteByte(byte(a)) })
		switch a {
		case item.InstanceContent:
			depth++
			r.ReadSymbol('{')
			expectType = true
		case item.InstanceTextString, item.InstanceEditor:
			s := r.ReadString()
			put(func() error { return stream.WriteString(w, s) })
		default:
			n := r.ReadNumber()
			put(func() error { return w.WriteQuad(uint32(n)) })
		}
		r.NextToken()
	}
}

// Write converte a lista binária de r para o script em w, no
// formato de Read.
//
// Não reproduzido: um número de atributo acima de 17 lê fora da tabela de
// nomes no original; aqui o nome sai vazio.
//
// origin: SaveObjects(TReadStream&, TWriteScriptFile&) @0x0805d370 (map.c)
func Write(r stream.Reader, w *script.Writer) error {
	depth, expectType, first := 1, true, true
	w.WriteText("{")
	for depth > 0 {
		if expectType {
			t, err := r.ReadWord()
			if err != nil {
				return err
			}
			if t == endOfList {
				depth--
				w.WriteText("}")
			} else {
				if !first {
					w.WriteText(", ")
				}
				w.WriteNumber(int32(t))
			}
			expectType = false
			continue
		}
		b, err := r.ReadByte()
		if err != nil {
			return err
		}
		if b == endOfAttributes {
			expectType, first = true, false
			continue
		}
		a := item.InstanceAttribute(b)
		w.WriteText(" ")
		w.WriteText(a.Name())
		w.WriteText("=")
		switch a {
		case item.InstanceContent:
			depth++
			expectType, first = true, true
			w.WriteText("{")
		case item.InstanceTextString, item.InstanceEditor:
			s, err := stream.ReadString(r, maxTextLength)
			if err != nil {
				return err
			}
			w.WriteString(s)
		default:
			q, err := r.ReadQuad()
			if err != nil {
				return err
			}
			w.WriteNumber(int32(q))
		}
	}
	return nil
}
