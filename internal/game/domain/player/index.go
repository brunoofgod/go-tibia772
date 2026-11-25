package player

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// IndexEntry é um personagem no índice de nomes.
//
// origin: TPlayerIndexEntry (crplayer.c): char Name[30], CharacterID
type IndexEntry struct {
	Name        string
	CharacterID uint32
}

// leafCapacity é quantos nomes cabem numa folha antes de ela virar um nó
// interno.
const leafCapacity = 10

// indexNode é um nó da árvore: interno, com um filho por letra (0 para o
// que não é letra ou para o fim do nome, 1–26 para A–Z), ou folha, com até
// leafCapacity nomes.
//
// origin: TPlayerIndexNode, TPlayerIndexInternalNode, TPlayerIndexLeafNode (crplayer.c)
type indexNode struct {
	internal bool
	child    [27]*indexNode
	entries  []IndexEntry
}

// ErrorLog é a parte de Log que o índice usa.
type ErrorLog interface{ Error(text string) }

// Index acha o ID de um personagem pelo nome, sem diferenciar maiúsculas.
// É uma árvore de prefixos: a letra na profundidade k escolhe o filho, até
// uma folha com no máximo 10 nomes.
//
// Não reproduzido: com 11 nomes que dão a mesma sequência de letras
// (diferindo só em maiúsculas ou fora das letras), a folha se divide sem
// fim e a pilha estoura, aqui como no original.
//
// origin: PlayerIndex (crplayer.c)
type Index struct {
	root indexNode
	Log  ErrorLog
}

// entryNumber é o filho do nó na profundidade pos para name.
//
// origin: GetPlayerIndexEntryNumber @0x080a8a90 (crplayer.c)
func entryNumber(name string, pos int) int {
	if pos >= len(name) {
		return 0
	}
	switch c := name[pos]; {
	case c >= 'A' && c <= 'Z':
		return int(c - 'A' + 1)
	case c >= 'a' && c <= 'z':
		return int(c - 'a' + 1)
	}
	return 0
}

// Reset esvazia o índice.
func (x *Index) Reset() { x.root = indexNode{internal: true} }

// Insert põe o personagem no índice. Um nome que já está (comparado com
// maiúsculas) é ignorado; um que difere só em maiúsculas entra de novo.
//
// origin: InsertPlayerIndex @0x080a8b00 (crplayer.c)
func (x *Index) Insert(name string, id uint32) { insert(&x.root, 0, name, id) }

func insert(node *indexNode, depth int, name string, id uint32) {
	for {
		k := entryNumber(name, depth)
		leaf := node.child[k]
		if leaf == nil {
			node.child[k] = &indexNode{entries: []IndexEntry{{name, id}}}
			return
		}
		if leaf.internal {
			node, depth = leaf, depth+1
			continue
		}
		for _, e := range leaf.entries {
			if e.Name == name { // strcmp
				return
			}
		}
		if len(leaf.entries) < leafCapacity {
			leaf.entries = append(leaf.entries, IndexEntry{name, id})
			return
		}
		// A folha cheia vira um nó interno com os nomes dela um nível
		// abaixo, e o nome novo entra nele.
		n := &indexNode{internal: true}
		node.child[k] = n
		for _, e := range leaf.entries {
			insert(n, depth+1, e.Name, e.CharacterID)
		}
		node, depth = n, depth+1
	}
}

// search devolve a entrada de name, ou nil.
//
// origin: SearchPlayerIndex @0x080a8ce0 (crplayer.c)
func (x *Index) search(name string) *IndexEntry {
	node := &x.root
	for depth := 0; node.internal; depth++ {
		if node = node.child[entryNumber(name, depth)]; node == nil {
			return nil
		}
	}
	for i := range node.entries {
		if text.CompareFold(node.entries[i].Name, name, -1) == 0 {
			return &node.entries[i]
		}
	}
	return nil
}

// Exists diz se há um personagem com esse nome.
//
// origin: PlayerExists @0x080a8ef0 (crplayer.c)
func (x *Index) Exists(name string) bool { return x.search(name) != nil }

// CharacterID devolve o ID do personagem com esse nome, ou 0.
//
// origin: GetCharacterID @0x080a8f30 (crplayer.c)
func (x *Index) CharacterID(name string) uint32 {
	if e := x.search(name); e != nil {
		return e.CharacterID
	}
	return 0
}

// CharacterName devolve o nome como está no índice (com as maiúsculas
// certas), ou "Unknown".
//
// origin: GetCharacterName @0x080a8f70 (crplayer.c)
func (x *Index) CharacterName(name string) string {
	if e := x.search(name); e != nil {
		return e.Name
	}
	x.Log.Error("GetCharacterName: Spieler existiert nicht.\n")
	return "Unknown"
}

// professionNames são os nomes das vocações 0–4 e das promoções 11–14.
var professionNames = map[int32]string{
	0: "None", 1: "Knight", 2: "Paladin", 3: "Sorcerer", 4: "Druid",
	11: "Elite Knight", 12: "Royal Paladin", 13: "Master Sorcerer", 14: "Elder Druid",
}

// ProfessionName devolve o nome da vocação, com o artigo ("a " ou, para
// Elite Knight e Elder Druid, "an ") se article, e todo em minúsculas se
// não capital. Uma vocação desconhecida é "None".
//
// origin: GetProfessionName @0x080a7cf0 (crplayer.c)
func ProfessionName(prof int32, article, capital bool, log ErrorLog) string {
	s := ""
	if article {
		s = "a "
		if prof == 11 || prof == 14 {
			s = "an "
		}
	}
	name, ok := professionNames[prof]
	if !ok {
		log.Error(fmt.Sprintf("GetProfessionName: Unbekannter Beruf %d.\n", prof))
		name = "None"
	}
	s += name
	if !capital {
		s = text.LowerString(s)
	}
	return s
}
