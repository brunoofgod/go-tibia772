package realm

import "testing"

// Sem conexão, o envio do chat é ignorado em vez de derrubar o servidor
// (fix 003): o líder da party que sai avisa os membros sem conexão.
func TestChatSenderNilConnection(t *testing.T) {
	t.Parallel()
	e := chatSender{}
	e.SendMessage(nil, 0x16, "Your party has been disbanded.")
	e.SendTalk(nil, 1, "x", 1, "oi", 0)
	e.SendTalkChannel(nil, 1, "x", 1, 2, "oi")
	e.SendTalkAt(nil, 1, "x", 1, 1, 2, 3, "oi")
	e.SendCloseChannel(nil, 2)
}
