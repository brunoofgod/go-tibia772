package text

import (
	"strconv"
	"strings"
)

// pluralBufferSize é o tamanho do buffer estático do original
// (ObjectNameString, 50 bytes). O resultado com número é truncado nele.
const pluralBufferSize = 50

// IsCountable informa se o nome de um objeto começa com artigo indefinido
// ("a " ou "an "), ou seja, se dá para contar ("2 swords"). Nomes com
// "some " ou sem artigo ("gold", "some flour") não são contáveis.
//
// origin: IsCountable @0x08051e30 (strings.c:216)
func IsCountable(name string) bool {
	if strings.HasPrefix(name, "some ") {
		return false
	}
	return strings.HasPrefix(name, "a ") || strings.HasPrefix(name, "an ")
}

// Plural devolve o nome do objeto para uma quantidade, no inglês do jogo:
//
//   - count == 1: o nome como veio ("a sword");
//   - nome não contável: o nome como veio ("some gold");
//   - count < 0: só tira o artigo ("sword");
//   - count == 0: o plural sem número ("swords");
//   - outros: número e plural, truncado em 49 bytes ("3 swords").
//
// O plural vale para a parte antes de " of " ("3 vials of water"), com
// exceções fixas (knife, throwing knife, orc spearman; deer, dead deer,
// sheep, black sheep e fish não mudam) e as regras: s/x/sh/ch/o → +es;
// consoante + y → ies; lf → lves; o resto → +s.
//
// QUIRK: o original copia o nome para um buffer de 50 bytes e tira o
// artigo com um memmove de tamanho fixo (48 ou 47 bytes). Com nomes de 50
// bytes ou mais o fim não é deslocado e dois caracteres aparecem
// duplicados; isso é reproduzido em stripArticle.
//
// origin: Plural @0x08051ea0 (strings.c:234)
func Plural(name string, count int32) string {
	if count == 1 || !IsCountable(name) {
		return name
	}
	buf := stripArticle(name)
	if count < 0 {
		return buf
	}

	suffix := ""
	if i := strings.Index(buf, " of "); i >= 0 {
		buf, suffix = buf[:i], buf[i:]
	}
	buf = pluralNoun(buf) + suffix

	if count == 0 {
		return buf
	}
	s := strconv.Itoa(int(count)) + " " + buf
	if len(s) > pluralBufferSize-1 { // snprintf(buf, 50, "%d %s", …)
		s = s[:pluralBufferSize-1]
	}
	return s
}

// stripArticle tira "a " ou "an " como o memmove(buf, buf+n, 50-n) do
// original, inclusive quando o nome não cabe no deslocamento fixo.
func stripArticle(name string) string {
	n := 2
	if name[1] == 'n' { // "an "
		n = 3
	}
	moved := pluralBufferSize - 2 - (n - 2) // 48 para "a ", 47 para "an "
	if len(name) <= n+moved-1 {
		return name[n:] // o terminador também foi deslocado
	}
	// QUIRK: o terminador ficou para trás; os bytes [moved, len) continuam
	// onde estavam, depois dos `moved` bytes deslocados.
	return name[n:n+moved] + name[moved:]
}

// pluralNoun aplica as regras de plural ao substantivo (sem " of …").
func pluralNoun(s string) string {
	switch s {
	case "knife":
		return "knives"
	case "throwing knife":
		return "throwing knives"
	case "orc spearman":
		return "orc spearmen"
	case "deer", "dead deer", "sheep", "black sheep", "fish":
		return s
	}
	if len(s) <= 1 {
		return s
	}
	last := ToLower(sc(s[len(s)-1]))
	prev := ToLower(sc(s[len(s)-2]))
	// O original compara só o byte baixo do resultado de toLower.
	last8, prev8 := byte(last), byte(prev)

	switch {
	case last8 == 's' || last8 == 'x':
		return s + "es"
	case last8 == 'h' && (prev8 == 's' || prev8 == 'c'):
		return s + "es"
	case last8 == 'y' && !isVowel(prev8):
		return s[:len(s)-1] + "ies"
	case last8 == 'f' && prev8 == 'l':
		return s[:len(s)-1] + "ves"
	case last8 == 'o':
		return s + "es"
	}
	return s + "s"
}

func isVowel(c byte) bool {
	switch c {
	case 'a', 'e', 'i', 'o', 'u':
		return true
	}
	return false
}
