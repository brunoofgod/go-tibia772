//go:build !unix

package posix

import (
	"errors"
	"os"
	"os/signal"
	"syscall"
)

// Exec não existe fora do Unix: o reinício fica com o supervisor
// (ADR-008).
func Exec(string, []string) error { return errors.New("posix: execv não existe neste sistema") }

// Umask não existe fora do Unix: devolve 0.
func Umask(int32) int32 { return 0 }

var osSignals = map[os.Signal]int32{
	os.Interrupt:    SIGINT,
	syscall.SIGTERM: SIGTERM,
}

func notify(c chan<- os.Signal) { signal.Notify(c, os.Interrupt, syscall.SIGTERM) }
