package posix

import (
	"os"
	"os/signal"
)

// Notify entrega à thread os sinais que o processo recebe de fora (SIGHUP,
// SIGINT, SIGTERM, SIGUSR1…), como o kernel os entregaria à thread
// principal. Devolve a função que para a entrega.
func (k *Kernel) Notify(t *Thread) (stop func()) {
	c := make(chan os.Signal, 16)
	done := make(chan struct{})
	notify(c)
	go func() {
		for {
			select {
			case s := <-c:
				if n, ok := osSignals[s]; ok {
					t.Raise(n)
				}
			case <-done:
				return
			}
		}
	}()
	return func() {
		signal.Stop(c)
		close(done)
	}
}
