//go:build unix

package posix

import (
	"os"
	"os/signal"
	"syscall"
)

// Exec é o execv: troca o processo pelo programa (só volta na falha).
func Exec(path string, args []string) error { return syscall.Exec(path, args, os.Environ()) }

// Umask é o umask: troca a máscara de criação e devolve a antiga.
func Umask(mask int32) int32 { return int32(syscall.Umask(int(mask))) }

// osSignals são os sinais que o processo recebe de fora.
var osSignals = map[os.Signal]int32{
	syscall.SIGHUP:  SIGHUP,
	syscall.SIGINT:  SIGINT,
	syscall.SIGQUIT: SIGQUIT,
	syscall.SIGTERM: SIGTERM,
	syscall.SIGUSR1: SIGUSR1,
	syscall.SIGUSR2: SIGUSR2,
	syscall.SIGPIPE: SIGPIPE,
}

func notify(c chan<- os.Signal) {
	sigs := make([]os.Signal, 0, len(osSignals))
	for s := range osSignals {
		sigs = append(sigs, s)
	}
	signal.Notify(c, sigs...)
}
