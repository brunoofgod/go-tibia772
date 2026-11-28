package creature

// Outfit é a aparência: um tipo de criatura com as quatro cores (cabeça,
// corpo, pernas, pés) ou, com ID 0, um tipo de objeto (disfarce).
//
// origin: TOutfit (crmain.c), 8 bytes
type Outfit struct {
	ID         int32
	Colors     [4]byte // ID != 0
	ObjectType uint16  // ID == 0
}
