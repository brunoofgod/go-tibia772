// Package sigaction é a instalação dos tratadores de sinal (o handler()
// de mudinc.c): a máscara vazia e o reinício das chamadas interrompidas,
// menos no SIGALRM, que interrompe (a batida do relógio acorda o laço).
package sigaction

// Os flags do sigaction.
const (
	SaRestart   = 0x10000000
	SaInterrupt = 0x20000000
	sigALRM     = 14
	// Error é o SIG_ERR: a falha.
	Error = ^uintptr(0)
)

// System é o sigaction do sistema: instala o tratador com a máscara vazia
// e os flags, e devolve o antigo (falso na falha).
type System interface {
	Sigaction(sig int32, handler uintptr, flags uint32) (old uintptr, ok bool)
}

// Flags são os flags do sinal: SA_RESTART, ou SA_INTERRUPT no SIGALRM.
func Flags(sig int32) uint32 {
	if sig == sigALRM {
		return SaInterrupt
	}
	return SaRestart
}

// Handler instala o tratador e devolve o antigo (Error na falha).
//
// origin: handler @0x0804cc80 (mudinc.c)
func Handler(sys System, sig int32, handler uintptr) uintptr {
	old, ok := sys.Sigaction(sig, handler, Flags(sig))
	if !ok {
		return Error
	}
	return old
}
