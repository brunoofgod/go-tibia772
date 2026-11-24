package kernel

// Coordenadas empacotadas em 32 bits, usadas pelo original para guardar
// posições em listas e campos de um inteiro só:
//
//	bits 31–18: x (14 bits)   bits 17–4: y (14 bits)   bits 3–0: z (4 bits)
//
// Absolutas: x e y são guardados com deslocamento de 0x6000, então o mapa
// cabe em x, y ∈ [24576, 40959] e z ∈ [0, 15]. Relativas: deslocamentos
// de 0x2000 em x/y e de 8 em z, para diferenças com sinal.
//
// Fora dessas faixas os campos se misturam, com aritmética int32 com
// overflow, exatamente como no original.
const (
	absoluteOffset = 0x6000
	relativeOffset = 0x2000
	relativeZ      = 8
)

// PackAbsoluteCoordinate empacota uma posição do mapa.
//
// origin: PackAbsoluteCoordinate @0x0804e940 (utils.c:646)
func PackAbsoluteCoordinate(x, y, z int32) uint32 {
	return uint32((x-absoluteOffset)<<18 + (y-absoluteOffset)<<4 + z)
}

// UnpackAbsoluteCoordinate desfaz PackAbsoluteCoordinate.
//
// origin: UnpackAbsoluteCoordinate @0x0804e9a0 (utils.c:662)
func UnpackAbsoluteCoordinate(p uint32) (x, y, z int32) {
	return int32(p>>18) + absoluteOffset, int32(p>>4&0x3FFF) + absoluteOffset, int32(p & 0xF)
}

// PackRelativeCoordinate empacota um deslocamento (dx, dy, dz).
//
// origin: PackRelativeCoordinate @0x0804e970 (utils.c:654)
func PackRelativeCoordinate(dx, dy, dz int32) uint32 {
	return uint32((dx+relativeOffset)<<18 + (dy+relativeOffset)<<4 + dz + relativeZ)
}

// UnpackRelativeCoordinate desfaz PackRelativeCoordinate.
//
// origin: UnpackRelativeCoordinate @0x0804e9e0 (utils.c:672)
func UnpackRelativeCoordinate(p uint32) (dx, dy, dz int32) {
	return int32(p>>18) - relativeOffset, int32(p>>4&0x3FFF) - relativeOffset, int32(p&0xF) - relativeZ
}
