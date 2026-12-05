package protocol

import (
	"encoding/xml"
	"errors"

	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/session/application/login"
)

// O formato do login server do 7.72 (a porta 7171), sem o socket e sem a
// criptografia, que ficam na rede (network/infrastructure/loginlink):
//
//	pedido:   byte 0x01, word sistema, word versão, 12 bytes (as assinaturas
//	          dos arquivos do cliente), 128 bytes RSA
//	RSA:      byte 0, 4 × quad a chave XTEA, quad conta, string senha
//	resposta: 0x14 string MOTD, 0x64 byte n, n × (string nome, string
//	          mundo, 4 bytes IP, word porta), word dias de premium;
//	          ou 0x0a string erro
//
// O status (0xff 0xff "info") devolve o XML das listas de servidores.

// Os tipos de pacote.
const (
	ProtocolLogin  = 0x01
	ProtocolStatus = 0xff
	opError        = 0x0a
	opMOTD         = 0x14
	opCharacters   = 0x64
	RSABlockSize   = 128
	headerSize     = 1 + 2 + 2 + 12
	maxPassword    = 30
)

// Os erros do pedido.
var (
	ErrShort    = errors.New("pacote de login curto")
	ErrProtocol = errors.New("tipo de pacote desconhecido")
	ErrRSABlock = errors.New("bloco RSA inválido")
)

// LoginHeader é a parte aberta do pedido.
type LoginHeader struct {
	OS, Version uint16
	// RSA é o bloco cifrado (aponta para dentro do pacote: decifrar no
	// lugar).
	RSA []byte
}

// ParseLogin lê o pedido de login (sem o tamanho).
func ParseLogin(packet []byte) (LoginHeader, error) {
	if len(packet) < 1 || packet[0] != ProtocolLogin {
		return LoginHeader{}, ErrProtocol
	}
	if len(packet) < headerSize+RSABlockSize {
		return LoginHeader{}, ErrShort
	}
	h := LoginHeader{
		OS:      uint16(packet[1]) | uint16(packet[2])<<8,
		Version: uint16(packet[3]) | uint16(packet[4])<<8,
		RSA:     packet[headerSize : headerSize+RSABlockSize],
	}
	return h, nil
}

// Credentials é o bloco RSA decifrado.
type Credentials struct {
	Key      [16]byte
	Account  uint32
	Password string
}

// ParseCredentials lê o bloco RSA já decifrado (o primeiro byte é 0).
func ParseCredentials(block []byte) (Credentials, error) {
	var c Credentials
	if len(block) != RSABlockSize || block[0] != 0 {
		return c, ErrRSABlock
	}
	copy(c.Key[:], block[1:17])
	r := stream.NewReadBuffer(block)
	_ = r.Skip(17)
	n, err := r.ReadQuad()
	if err != nil {
		return c, ErrRSABlock
	}
	c.Account = n
	if c.Password, err = stream.ReadString(r, maxPassword); err != nil {
		return c, ErrRSABlock
	}
	return c, nil
}

// EncodeAnswer é a resposta (sem o tamanho e sem a criptografia).
func EncodeAnswer(a login.Answer) []byte {
	w := stream.NewDynamicWriteBuffer(256)
	if a.Error != "" {
		_ = w.WriteByte(opError)
		_ = stream.WriteString(w, a.Error)
		return w.Bytes()
	}
	if a.MOTD != "" {
		_ = w.WriteByte(opMOTD)
		_ = stream.WriteString(w, a.MOTD)
	}
	_ = w.WriteByte(opCharacters)
	_ = w.WriteByte(byte(len(a.Characters)))
	for _, c := range a.Characters {
		_ = stream.WriteString(w, c.Name)
		_ = stream.WriteString(w, c.World)
		_ = w.WriteBytes(c.IP[:])
		_ = w.WriteWord(c.Port)
	}
	_ = w.WriteWord(a.PremiumDays)
	return w.Bytes()
}

// LoginServer junta o formato e o caso de uso.
type LoginServer struct {
	Service *login.Service
}

// Answer responde às credenciais (a versão vem do cabeçalho).
func (s *LoginServer) Answer(version uint16, c Credentials, ip string) []byte {
	return EncodeAnswer(s.Service.CharacterList(version, c.Account, c.Password, ip))
}

// Refuse é a resposta de erro avulsa (o pacote que não se leu).
func Refuse(msg string) []byte { return EncodeAnswer(login.Answer{Error: msg}) }

// IsStatusRequest diz se o pacote é o pedido de status (0xff 0xff "info").
func IsStatusRequest(packet []byte) bool {
	return len(packet) >= 6 && packet[0] == ProtocolStatus && packet[1] == ProtocolStatus && string(packet[2:6]) == "info"
}

// StatusInfo são os dados do status.
type StatusInfo struct {
	ServerName    string
	IP            string
	Port          int
	Location      string
	URL           string
	Uptime        int64
	PlayersOnline int
	PlayersMax    int
	PlayersPeak   int
	MOTD          string
	ClientVersion string
}

type tsqp struct {
	XMLName    xml.Name `xml:"tsqp"`
	Version    string   `xml:"version,attr"`
	ServerInfo struct {
		Uptime     int64  `xml:"uptime,attr"`
		IP         string `xml:"ip,attr"`
		ServerName string `xml:"servername,attr"`
		Port       int    `xml:"port,attr"`
		Location   string `xml:"location,attr"`
		URL        string `xml:"url,attr"`
		Server     string `xml:"server,attr"`
		Version    string `xml:"version,attr"`
		Client     string `xml:"client,attr"`
	} `xml:"serverinfo"`
	Players struct {
		Online int `xml:"online,attr"`
		Max    int `xml:"max,attr"`
		Peak   int `xml:"peak,attr"`
	} `xml:"players"`
	MOTD string `xml:"motd"`
}

// StatusXML é a resposta do status, no formato das listas de servidores
// (o tsqp do OTServ).
func StatusXML(i StatusInfo) []byte {
	var t tsqp
	t.Version = "1.0"
	t.ServerInfo.Uptime, t.ServerInfo.IP, t.ServerInfo.ServerName = i.Uptime, i.IP, i.ServerName
	t.ServerInfo.Port, t.ServerInfo.Location, t.ServerInfo.URL = i.Port, i.Location, i.URL
	t.ServerInfo.Server, t.ServerInfo.Version, t.ServerInfo.Client = "tibia-go", "1.0", i.ClientVersion
	t.Players.Online, t.Players.Max, t.Players.Peak = i.PlayersOnline, i.PlayersMax, i.PlayersPeak
	t.MOTD = i.MOTD
	out, _ := xml.Marshal(t)
	return append([]byte(xml.Header), out...)
}
