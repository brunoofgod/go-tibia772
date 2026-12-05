// Package loginlink: o login server do 7.72 na rede (a porta 7171): o
// listener TCP, o RSA do pedido e o XTEA da resposta, com o formato e o
// caso de uso no módulo session (session/interfaces/protocol). É a ponte
// network → session prevista no ADR-004 e no ADR-009.
//
// Módulo network, camada infrastructure (4: drivers e pontes entre módulos).
//
// Origem no binário original: (novo; o login server não está no tarball,
// ADR-009).
package loginlink

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/crypto"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/protocol"
)

const (
	maxPacket      = 1024
	defaultTimeout = 10 * time.Second
)

// Server é o login server.
type Server struct {
	Login *protocol.LoginServer
	// Key é a chave privada do jogo (o cliente cifra com a pública dela).
	Key *crypto.RSAPrivateKey
	// Status dá os dados do pedido de status; nil não responde a ele.
	Status func() protocol.StatusInfo
	// Timeout é o prazo de cada conexão (o padrão é 10 s).
	Timeout time.Duration
	// Log recebe os erros das conexões; nil não registra.
	Log func(text string)

	mu sync.Mutex
	ln net.Listener
	wg sync.WaitGroup
}

// Listen abre a porta e atende até Close.
func (s *Server) Listen(addr string) (net.Addr, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.serve(ln)
	}()
	return ln.Addr(), nil
}

func (s *Server) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			s.logf("loginlink: accept: " + err.Error())
			time.Sleep(10 * time.Millisecond)
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handle(c)
		}()
	}
}

// Close fecha a porta e espera as conexões em andamento.
func (s *Server) Close() error {
	s.mu.Lock()
	ln := s.ln
	s.mu.Unlock()
	var err error
	if ln != nil {
		err = ln.Close()
	}
	s.wg.Wait()
	return err
}

func (s *Server) logf(text string) {
	if s.Log != nil {
		s.Log(text)
	}
}

// readPacket lê o tamanho e o pacote.
func readPacket(r io.Reader) ([]byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := int(binary.LittleEndian.Uint16(hdr[:]))
	if n == 0 || n > maxPacket {
		return nil, errors.New("tamanho inválido")
	}
	p := make([]byte, n)
	_, err := io.ReadFull(r, p)
	return p, err
}

// Encrypt enquadra a resposta como o jogo (WriteToSocket): o tamanho dos
// dados, os dados e o enchimento até múltiplo de 8, cifrados com o XTEA, e
// o tamanho cifrado na frente.
func Encrypt(key *crypto.XTEAKey, payload []byte) []byte {
	inner := len(payload) + 2
	padded := (inner + 7) &^ 7
	out := make([]byte, 2+padded)
	binary.LittleEndian.PutUint16(out, uint16(padded))
	binary.LittleEndian.PutUint16(out[2:], uint16(len(payload)))
	copy(out[4:], payload)
	for i := 2; i < len(out); i += 8 {
		key.EncryptBlock(out[i : i+8])
	}
	return out
}

func (s *Server) handle(c net.Conn) {
	defer c.Close()
	timeout := s.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	_ = c.SetDeadline(time.Now().Add(timeout))
	p, err := readPacket(c)
	if err != nil {
		return
	}
	if protocol.IsStatusRequest(p) {
		if s.Status == nil {
			return
		}
		x := protocol.StatusXML(s.Status())
		out := binary.LittleEndian.AppendUint16(nil, uint16(len(x)))
		_, _ = c.Write(append(out, x...))
		return
	}
	h, err := protocol.ParseLogin(p)
	if err != nil {
		return
	}
	block := append([]byte(nil), h.RSA...)
	if err := s.Key.Decrypt(block); err != nil {
		s.logf("loginlink: RSA: " + err.Error())
		return
	}
	cred, err := protocol.ParseCredentials(block)
	if err != nil {
		return // sem a chave XTEA, não há como responder
	}
	var key crypto.XTEAKey
	key.SetKey(cred.Key[:])
	ip := c.RemoteAddr().String()
	if host, _, err := net.SplitHostPort(ip); err == nil {
		ip = host
	}
	_, _ = c.Write(Encrypt(&key, s.Login.Answer(h.Version, cred, ip)))
}
