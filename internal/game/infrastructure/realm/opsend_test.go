package realm

import "testing"

// Sem a conexão (o jogador saindo, o personagem sem cliente) os pacotes não
// vão a ninguém: o BeginSendData do original aceita a conexão NULL. O
// SendCloseContainer com ela derrubava o servidor.
func TestSendWithoutConnection(t *testing.T) {
	t.Parallel()
	e := opSender{}
	e.SendDeleteInventory(nil, 1)
	e.SendGraphicalEffect(nil, 1, 2, 3, 4)
	e.SendTextualEffect(nil, 1, 2, 3, 4, "x")
	e.SendMissileEffect(nil, 1, 2, 3, 4, 5, 6, 7)
	e.SendCloseTrade(nil)
	e.SendMessage(nil, 1, "x")
	e.SendCloseContainer(nil, 0)
}
