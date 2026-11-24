package objecttypes

import (
	"errors"
	"fmt"
	"io"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// Load lê objects.srv e conversion.lst de dataPath para o catálogo.
//
// origin: InitObjects @0x08056120 (objects.c)
func Load(env script.Env, dataPath string, cat *item.Catalog) error {
	if err := LoadObjects(env, dataPath, cat); err != nil {
		return err
	}
	return LoadConversionList(env, dataPath, cat)
}

// LoadObjects lê <dataPath>/objects.srv: blocos "TypeID = n" seguidos de
// Name, Description, Flags = {…} e Attributes = {…}, em qualquer ordem.
//
// Erros (texto do original): Identifier expected, Invalid type id (chave
// antes do primeiro TypeID ou TypeID negativo), Unknown flag, Unknown
// attribute, Unknown meaning, Special object already defined, além dos do
// léxico. O que foi lido antes do erro fica no catálogo.
//
// QUIRK: chaves desconhecidas são ignoradas sem consumir o valor (que vira
// a próxima "chave"); vírgulas nas listas são opcionais e podem se repetir;
// um TypeID fora de 0–5000 estende o catálogo, inclusive para baixo.
//
// origin: LoadObjects @0x08054dd0 (objects.c)
func LoadObjects(env script.Env, dataPath string, cat *item.Catalog) error {
	return script.Catch(func() {
		r := script.NewReader(env)
		defer r.Destroy()
		r.Open(dataPath + "/objects.srv")
		id := int32(-1)
		for {
			r.NextToken()
			if r.Token() == script.EndOfFile {
				break
			}
			if r.Token() != script.Identifier {
				r.Fail("Identifier expected")
			}
			key := r.GetIdentifier()
			r.ReadSymbol('=')
			if key == "typeid" {
				id = r.ReadNumber()
				cat.Define(id)
			}
			if id < 0 {
				r.Fail("Invalid type id")
			}
			switch key {
			case "name":
				cat.SetName(id, r.ReadString())
			case "description":
				cat.SetDescription(id, r.ReadString())
			case "flags":
				readFlags(r, cat, id)
			case "attributes":
				readAttributes(r, cat, id)
			}
		}
		r.Close()
	})
}

// nextListItem avança na lista {a, b, …}: devolve false no "}" e pula as
// vírgulas.
func nextListItem(r *script.Reader) bool {
	for {
		r.NextToken()
		if r.Token() != script.Special {
			return true
		}
		switch r.GetSpecial() {
		case '}':
			return false
		case ',':
			continue
		}
		return true
	}
}

func readFlags(r *script.Reader, cat *item.Catalog, id int32) {
	r.ReadSymbol('{')
	for nextListItem(r) {
		f := item.FlagByName(r.GetIdentifier())
		if f == -1 {
			r.Fail("Unknown flag")
		}
		cat.SetFlag(id, f)
	}
	cat.UpdateAttributeOffsets(id)
}

func readAttributes(r *script.Reader, cat *item.Catalog, id int32) {
	r.ReadSymbol('{')
	for nextListItem(r) {
		a := item.TypeAttributeByName(r.GetIdentifier())
		if a == -1 {
			r.Fail("Unknown attribute")
		}
		r.ReadSymbol('=')
		v := r.ReadNumber()
		cat.SetAttribute(id, a, v)
		if a != item.AttrMeaning {
			continue
		}
		if !item.ValidMeaning(v) {
			r.Fail("Unknown meaning")
		}
		if cat.HasSpecial(item.SpecialMeaning(v)) {
			r.Fail("Special object already defined")
		}
		cat.SetSpecial(item.SpecialMeaning(v), id)
	}
}

// Erros de LoadConversionList (texto das exceções do original).
var (
	ErrCannotOpenConversion = errors.New("Cannot open conversion.lst")
	ErrConversion           = errors.New("Error while loading conversion.lst")
	// ErrConversionSyntax: texto que não é número. O original fica em laço
	// infinito (o istream entra em erro sem chegar ao fim do arquivo).
	ErrConversionSyntax = errors.New("conversion.lst: not a number")
)

// intStream lê inteiros como istream::operator>>(int&) da libstdc++ 3.2:
// pula espaços, aceita sinal; sem dígitos ou com estouro liga fail sem
// alterar o destino; chegar ao fim liga eof. Com o stream em erro, só liga
// fail.
type intStream struct {
	data      []byte
	pos       int
	eof, fail bool
}

func isSpace(c byte) bool { return c == ' ' || (c >= '\t' && c <= '\r') }

func (s *intStream) read(v *int32) {
	if s.eof || s.fail {
		s.fail = true
		return
	}
	for s.pos < len(s.data) && isSpace(s.data[s.pos]) {
		s.pos++
	}
	if s.pos >= len(s.data) {
		s.eof, s.fail = true, true
		return
	}
	start := s.pos
	if c := s.data[s.pos]; c == '+' || c == '-' {
		s.pos++
	}
	digits := s.pos
	var n int64
	for s.pos < len(s.data) && s.data[s.pos] >= '0' && s.data[s.pos] <= '9' {
		if n <= 1<<32 {
			n = n*10 + int64(s.data[s.pos]-'0')
		}
		s.pos++
	}
	if s.pos >= len(s.data) {
		s.eof = true
	}
	if s.pos == digits {
		s.fail = true
		return
	}
	if s.data[start] == '-' {
		n = -n
	}
	if n < -1<<31 || n > 1<<31-1 {
		s.fail = true
		return
	}
	*v = int32(n)
}

// LoadConversionList lê <dataPath>/conversion.lst, linhas "grupo número
// tipo" que levam os tipos do formato antigo aos TypeIDs. Antes de ler,
// apaga a tabela; no fim, fixa os tipos 0–10 e 99 (ver
// item.Catalog.FinishConversion).
//
// QUIRK: uma linha incompleta no fim do arquivo usa, no que falta, os
// valores da linha anterior.
//
// Não reproduzido: o log de arquivo ausente do original tem um %s sem
// argumento (indefinido); aqui ele traz o caminho. E o laço infinito com
// texto não numérico vira ErrConversionSyntax.
//
// origin: LoadConversionList @0x08055650 (objects.c)
func LoadConversionList(env script.Env, dataPath string, cat *item.Catalog) error {
	log := env.Log
	if log == nil {
		log = func(string) {}
	}
	cat.ResetConversion()
	path := dataPath + "/conversion.lst"
	f, err := env.Open(path)
	if err != nil {
		log(fmt.Sprintf("LoadConversionList: Kann Datei %s nicht \xf6ffnen.\n", path))
		return ErrCannotOpenConversion
	}
	defer f.Close()
	data, _ := io.ReadAll(f)
	s := &intStream{data: data}
	var group, number, t int32
	for {
		s.read(&group)
		if s.eof {
			break
		}
		s.read(&number)
		s.read(&t)
		if !item.ValidConvertedType(t) {
			log(fmt.Sprintf("LoadConversionList: Ung\xfcltiger Typ %d.\n", t))
			return ErrConversion
		}
		cat.SetConversion(group, number, t)
		if s.fail && !s.eof {
			return ErrConversionSyntax
		}
	}
	cat.FinishConversion()
	return nil
}
