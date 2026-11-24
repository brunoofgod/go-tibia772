package script

import "github.com/brunoofgod/go-tibia772/internal/kernel/text"

// Leituras tipadas: lêem o próximo token (Read*) ou conferem o atual
// (Get*) e lançam o erro do script se o tipo não for o esperado.

// GetIdentifier devolve o identificador atual em minúsculas (ToLower de
// mudinc.c). Como no original, o buffer do token é convertido no lugar.
//
// origin: TReadScriptFile::getIdentifier @0x0804fd00 (script.c:392)
func (r *Reader) GetIdentifier() string {
	if r.token != Identifier {
		r.Fail("identifier expected")
	}
	n := 0
	for n < textSize && r.text[n] != 0 {
		r.text[n] = byte(toLowerByte(r.text[n]))
		n++
	}
	return string(r.text[:n])
}

// GetNumber devolve o número atual.
//
// origin: TReadScriptFile::getNumber @0x0804fd50 (script.c:402)
func (r *Reader) GetNumber() int32 {
	if r.token != Number {
		r.Fail("number expected")
	}
	return r.number
}

// GetString devolve a string atual (até o primeiro NUL, como string C).
//
// origin: TReadScriptFile::getString @0x0804fda0 (script.c:411)
func (r *Reader) GetString() string {
	if r.token != String {
		r.Fail("string expected")
	}
	return r.RawText()
}

// GetBytesequence devolve a sequência de bytes atual (ex.: 1-2-3).
//
// origin: TReadScriptFile::getBytesequence @0x0804fdf0 (script.c:420)
func (r *Reader) GetBytesequence() []byte {
	if r.token != Bytes {
		r.Fail("byte-sequence expected")
	}
	return append([]byte(nil), r.text[:r.bytesLen]...)
}

// GetCoordinate devolve a coordenada atual ([x,y,z]).
//
// origin: TReadScriptFile::getCoordinate @0x0804fe40 (script.c:429)
func (r *Reader) GetCoordinate() (x, y, z int32) {
	if r.token != Coordinate {
		r.Fail("coordinates expected")
	}
	return r.coord[0], r.coord[1], r.coord[2]
}

// GetSpecial devolve o caractere especial atual.
//
// origin: TReadScriptFile::getSpecial @0x0804feb0 (script.c:440)
func (r *Reader) GetSpecial() byte {
	if r.token != Special {
		r.Fail("special-char expected")
	}
	return r.special
}

// ReadIdentifier lê um identificador (em minúsculas).
//
// origin: TReadScriptFile::readIdentifier @0x0804f950 (script.c:311)
func (r *Reader) ReadIdentifier() string {
	r.NextToken()
	if r.token != Identifier {
		r.Fail("identifier expected")
	}
	return r.GetIdentifier()
}

// ReadNumber lê um número, aceitando um "-" antes (token especial).
//
// origin: TReadScriptFile::readNumber @0x0804f9d0 (script.c:322)
func (r *Reader) ReadNumber() int32 {
	r.NextToken()
	sign := int32(1)
	if r.token == Special && r.special == '-' {
		sign = -1
		r.NextToken()
	}
	if r.token != Number {
		r.Fail("number expected")
	}
	return sign * r.GetNumber()
}

// ReadString lê uma string.
//
// origin: TReadScriptFile::readString @0x0804fa80 (script.c:338)
func (r *Reader) ReadString() string {
	r.NextToken()
	if r.token != String {
		r.Fail("string expected")
	}
	return r.GetString()
}

// ReadBytesequence lê uma sequência de bytes.
//
// origin: TReadScriptFile::readBytesequence @0x0804faf0 (script.c:349)
func (r *Reader) ReadBytesequence() []byte {
	r.NextToken()
	if r.token != Bytes {
		r.Fail("byte-sequence expected")
	}
	return r.GetBytesequence()
}

// ReadCoordinate lê uma coordenada.
//
// origin: TReadScriptFile::readCoordinate @0x0804fb60 (script.c:360)
func (r *Reader) ReadCoordinate() (x, y, z int32) {
	r.NextToken()
	if r.token != Coordinate {
		r.Fail("coordinates expected")
	}
	return r.GetCoordinate()
}

// ReadSpecial lê um caractere especial.
//
// origin: TReadScriptFile::readSpecial @0x0804fbf0 (script.c:371)
func (r *Reader) ReadSpecial() byte {
	r.NextToken()
	if r.token != Special {
		r.Fail("special-char expected")
	}
	return r.GetSpecial()
}

// ReadSymbol lê um caractere especial e exige que seja c.
//
// origin: TReadScriptFile::readSymbol @0x0804fc60 (script.c:382)
func (r *Reader) ReadSymbol(c byte) {
	r.NextToken()
	if r.token != Special {
		r.Fail("special-char expected")
	}
	if r.GetSpecial() != c {
		r.Fail("special-char expected")
	}
}

// toLowerByte é o strLower do original: ToLower com o char com sinal.
func toLowerByte(b byte) int32 { return text.ToLower(int32(int8(b))) }
