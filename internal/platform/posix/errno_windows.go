package posix

import "syscall"

// Os erros do Winsock que o Go devolve no Windows.
var platformErrnos = []errnoPair{
	{syscall.Errno(10048), EADDRINUSE},   // WSAEADDRINUSE
	{syscall.Errno(10053), ECONNRESET},   // WSAECONNABORTED
	{syscall.Errno(10054), ECONNRESET},   // WSAECONNRESET
	{syscall.Errno(10060), ETIMEDOUT},    // WSAETIMEDOUT
	{syscall.Errno(10061), ECONNREFUSED}, // WSAECONNREFUSED
}
