package sectorfile

import (
	"errors"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objectscript"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// ErrCannotPatchOrigMap é a exceção do original quando o arquivo do mapa
// original não pode ser trocado.
var ErrCannotPatchOrigMap = errors.New("cannot patch ORIGMAP")

const sec = world.SectorSize

// fieldGrid marca campos de um setor.
type fieldGrid = [sec][sec]bool

// isHouseField diz se o campo é de uma casa, ou tem algo pendurado na
// parede virado para um campo de casa.
func isHouseField(st *world.Store, x, y, z int32) bool {
	if st.IsHouse(x, y, z) {
		return true
	}
	if st.CoordinateFlag(x, y, z, item.FlagHookSouth) &&
		(st.IsHouse(x-1, y+1, z) || st.IsHouse(x, y+1, z) || st.IsHouse(x+1, y+1, z)) {
		return true
	}
	return st.CoordinateFlag(x, y, z, item.FlagHookEast) &&
		(st.IsHouse(x+1, y-1, z) || st.IsHouse(x+1, y, z) || st.IsHouse(x+1, y+1, z))
}

// PatchSector aplica um patch (r, no formato do arquivo de setor) ao setor
// sx/sy/sz com o jogo rodando: cada campo do patch é esvaziado (menos as
// criaturas) e recebe as flags e os objetos do patch; com full, os campos
// que não estão no patch também são esvaziados. O mapa original em
// OrigPath é regravado com os campos trocados.
//
// Um campo de casa (ou com algo pendurado virado para uma casa) não é
// trocado se saveHouses; senão, as coisas dele vão para o depot do dono
// antes (cleanHouseField, CleanHouseField de houses.c, cujo erro passa
// direto).
//
// QUIRK: as flags do patch ligam as flags do setor mesmo num campo de
// casa preservado. No ORIGMAP, um campo que só tem flags fica sem quebra de
// linha, como no arquivo original.
//
// Não reproduzido: um campo com x ou y acima de 31 (no patch ou no
// ORIGMAP), ou um setor fora da matriz, escrevem fora da memória no
// original; aqui o campo é um erro de script ("next map point expected").
//
// origin: PatchSector @0x0805dcf0 (map.c)
func (m *Map) PatchSector(st *world.Store, sx, sy, sz int32, full bool, r *script.Reader, saveHouses bool,
	cleanHouseField func(x, y, z int32) error) error {
	created := false
	if st.Sector(sx, sy, sz) == nil {
		m.printf(2, "Lege Sektor %d/%d/%d neu an.\n", sx, sy, sz)
		st.InitSector(sx, sy, sz)
		created = true
	}
	s := st.Sector(sx, sy, sz)
	var patched, cleared fieldGrid
	// replace esvazia o campo, se não é uma casa preservada; devolve se o
	// campo é de casa.
	var houseErr error
	replace := func(fx, fy int32) (house bool) {
		x, y := sx*sec+fx, sy*sec+fy
		house = isHouseField(st, x, y, sz)
		if house && !saveHouses {
			if err := cleanHouseField(x, y, sz); err != nil {
				houseErr = err
				return
			}
		}
		if house && saveHouses {
			return
		}
		st.ClearField(sx, sy, sz, fx, fy)
		cleared[fx][fy] = true
		return
	}
	err := script.Catch(func() {
		fx, fy, house := int32(-1), int32(-1), false
		flag := func(f byte) {
			s.MapFlags |= f
			if !(house && saveHouses) {
				st.SetFieldFlag(sx, sy, sz, fx, fy, f)
			}
		}
		for {
			r.NextToken()
			switch r.Token() {
			case script.EndOfFile:
				return
			case script.Special:
				if r.GetSpecial() == ',' {
					continue
				}
				r.Fail("next map point expected")
			case script.Bytes:
				b := r.GetBytesequence()
				fx, fy = int32(b[0]), int32(b[1])
				if fx >= sec || fy >= sec {
					r.Fail("next map point expected") // não reproduzido (ver acima)
				}
				patched[fx][fy] = true
				r.ReadSymbol(':')
				if house = replace(fx, fy); houseErr != nil {
					return
				}
			case script.Identifier:
				if fx == -1 {
					r.Fail("coordinate expected")
				}
				switch r.GetIdentifier() {
				case "refresh":
					flag(world.FieldRefresh)
				case "nologout":
					flag(world.FieldNoLogout)
				case "protectionzone":
					flag(world.FieldProtectionZone)
				case "content":
					r.ReadSymbol('=')
					buf := stream.NewDynamicWriteBuffer(objectscript.HelpBufferSize)
					if house && saveHouses {
						objectscript.Read(r, buf, true, m.Types)
						break
					}
					objectscript.Read(r, buf, false, m.Types)
					con := st.MapContainer(sx*sec+fx, sy*sec+fy, sz)
					_ = st.LoadObjects(stream.NewReadBuffer(buf.Bytes()), con) // o buffer acabou de ser gerado
				default:
					r.Fail("unknown map flag")
				}
			default:
				r.Fail("next map point expected")
			}
		}
	})
	if err != nil {
		return err
	}
	if houseErr != nil {
		return houseErr
	}
	if full {
		for fx := int32(0); fx < sec; fx++ {
			for fy := int32(0); fy < sec; fy++ {
				if patched[fx][fy] {
					continue
				}
				if replace(fx, fy); houseErr != nil {
					return houseErr
				}
			}
		}
	}
	return m.patchOrigMap(st, s, sx, sy, sz, created, &cleared)
}

// patchOrigMap regrava ORIGMAP/xxxx-yyyy-zz.sec: os campos que não foram
// trocados vêm do arquivo antigo (se havia setor), e os trocados, do mapa.
func (m *Map) patchOrigMap(st *world.Store, s *world.Sector, sx, sy, sz int32, created bool, cleared *fieldGrid) error {
	name := fmt.Sprintf("%s/%04d-%04d-%02d.sec", m.OrigPath, sx, sy, sz)
	tmp := fmt.Sprintf("%s/%04d-%04d-%02d.sec~", m.OrigPath, sx, sy, sz)
	in := script.NewReader(m.Env)
	out := script.NewWriter(m.Env)
	err := script.Catch(func() {
		if !created {
			in.Open(name)
		}
		out.Open(tmp)
		out.WriteText("# Tibia - graphical Multi-User-Dungeon")
		out.WriteLn()
		out.WriteText("# Data for sector ")
		out.WriteNumber(sx)
		out.WriteText("/")
		out.WriteNumber(sy)
		out.WriteText("/")
		out.WriteNumber(sz)
		out.WriteLn()
		out.WriteLn()
		if !created {
			m.copyFields(in, out, cleared)
			in.Close()
		}
		m.writeFields(st, out, s, sx, sy, sz, cleared)
		out.Close()
	})
	if err == nil {
		if !created {
			m.Remove(name)
		}
		if rerr := m.Rename(tmp, name); rerr != nil {
			errno, msg := m.Env.Describe(rerr)
			m.errorf("PatchSector: Fehler %d beim Umbenennen von %s.\n", -1, tmp)
			m.errorf("# Fehler %d: %s.\n", errno, msg)
			err = ErrCannotPatchOrigMap
		}
	}
	out.Destroy()
	in.Destroy()
	return err
}

// copyFields copia de in para out os campos que não foram trocados.
func (m *Map) copyFields(in *script.Reader, out *script.Writer, cleared *fieldGrid) {
	fx, fy := int32(-1), int32(-1)
	keep := func() bool { return !cleared[fx][fy] }
	for {
		in.NextToken()
		switch in.Token() {
		case script.EndOfFile:
			return
		case script.Special:
			if in.GetSpecial() == ',' {
				continue
			}
			in.Fail("next map point expected")
		case script.Bytes:
			b := in.GetBytesequence()
			fx, fy = int32(b[0]), int32(b[1])
			if fx >= sec || fy >= sec {
				in.Fail("next map point expected") // não reproduzido (ver PatchSector)
			}
			in.ReadSymbol(':')
			if keep() {
				out.WriteNumber(fx)
				out.WriteText("-")
				out.WriteNumber(fy)
				out.WriteText(": ")
			}
		case script.Identifier:
			if fx == -1 {
				in.Fail("coordinate expected")
			}
			switch in.GetIdentifier() {
			case "refresh":
				if keep() {
					out.WriteText("Refresh, ")
				}
			case "nologout":
				if keep() {
					out.WriteText("NoLogout, ")
				}
			case "protectionzone":
				if keep() {
					out.WriteText("ProtectionZone, ")
				}
			case "content":
				in.ReadSymbol('=')
				buf := stream.NewDynamicWriteBuffer(objectscript.HelpBufferSize)
				objectscript.Read(in, buf, false, m.Types)
				if keep() {
					out.WriteText("Content=")
					_ = objectscript.Write(stream.NewReadBuffer(buf.Bytes()), out) // o buffer acabou de ser gerado
					out.WriteLn()
				}
			default:
				in.Fail("unknown map flag")
			}
		default:
			in.Fail("next map point expected")
		}
	}
}
