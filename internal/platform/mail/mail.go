package mail

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Configuração fixa do original (variáveis estáticas de SendMail).
const (
	Mailer   = "/usr/sbin/sendmail"
	Envelope = "auto-responder@tibia.com"
	ReplyTo  = "Tibia <cip@tibia.com>"
	Sender   = "Tibia <auto-responder@tibia.com>"
	XMailer  = "Tibia"
)

// ErrorLogger recebe as mensagens de erro (o error() do original).
type ErrorLogger interface{ Error(text string) }

// Message monta o e-mail exatamente como o original o escreve no stdin do
// sendmail: cabeçalhos, linha em branco e o corpo seguido de "\n".
//
// origin: SendMail @0x0804e4a0 (utils.c:566), montagem da mensagem
func Message(to, subject, body string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\n", Sender)
	fmt.Fprintf(&b, "To: %s\n", to)
	fmt.Fprintf(&b, "Subject: %s\n", subject)
	fmt.Fprintf(&b, "Reply-To: %s\n", ReplyTo)
	fmt.Fprintf(&b, "X-Mailer: %s\n", XMailer)
	b.WriteString("Content-Type: text/plain; charset=\"iso-8859-1\"\n")
	b.WriteString("\n")
	fmt.Fprintf(&b, "%s\n", body)
	return b.String()
}

// Args devolve o argv do sendmail: mailer -f envelope destinatário.
func Args(to string) []string { return []string{Mailer, "-f", Envelope, to} }

// MissingMailerError é a mensagem registrada quando o sendmail não existe.
func MissingMailerError() string {
	return fmt.Sprintf("SendMail: Kann %s nicht finden oder ausf\xfchren\n", Mailer)
}

// Send entrega o e-mail ao sendmail sem esperar o fim do processo, como o
// original. Os textos são bytes Latin-1 (charset iso-8859-1).
//
// O processo filho é recolhido em segundo plano, o que substitui o
// RemoveZombie (waitpid) que o original chamava periodicamente.
//
// origin: SendMail @0x0804e4a0 (utils.c:566)
// origin: RemoveZombie @0x0804e910 (utils.c:637)
func Send(to, subject, body string, log ErrorLogger) {
	if _, err := os.Stat(Mailer); err != nil {
		log.Error(MissingMailerError())
		return
	}
	args := Args(to)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = strings.NewReader(Message(to, subject, body))
	if err := cmd.Start(); err != nil {
		log.Error("SendMail: Kann Proze\xdf nicht abspalten.\n")
		return
	}
	go cmd.Wait() //nolint:errcheck // o original também não olhava o resultado
}
