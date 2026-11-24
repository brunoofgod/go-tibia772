package mail

import (
	"reflect"
	"testing"
)

func TestMessageMatchesOriginal(t *testing.T) {
	// Capturado do original via tools/emu (FakeOS: o que foi escrito no pipe).
	want := "From: Tibia <auto-responder@tibia.com>\nTo: gm@x.com\nSubject: Hi\n" +
		"Reply-To: Tibia <cip@tibia.com>\nX-Mailer: Tibia\n" +
		"Content-Type: text/plain; charset=\"iso-8859-1\"\n\nbody\xe4\n"
	if got := Message("gm@x.com", "Hi", "body\xe4"); got != want {
		t.Fatalf("got %q", got)
	}
	if !reflect.DeepEqual(Args("gm@x.com"), []string{"/usr/sbin/sendmail", "-f", "auto-responder@tibia.com", "gm@x.com"}) {
		t.Fatal("argv do sendmail")
	}
}
