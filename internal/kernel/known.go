package kernel

// KnownCreature é uma entrada da tabela das criaturas que uma conexão
// conhece. A mesma entrada está na tabela da conexão (TConnection) e na
// lista, a partir da criatura (TCreature::FirstKnowingConnection), de
// todas as conexões que a conhecem: por isso o tipo é um só para o jogo e
// para a rede. State: 0 livre, 1 conhecida, 2 a atualizar (fora da vista).
// Conn é a conexão dona da entrada (opaca: a TConnection da rede).
//
// origin: KNOWNCREATURE (connections.c), 16 bytes
type KnownCreature struct {
	State      int32
	CreatureID uint32
	Next       *KnownCreature
	Conn       any
}
