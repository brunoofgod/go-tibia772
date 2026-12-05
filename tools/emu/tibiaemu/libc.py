"""Stubs dos imports do bin/game (libc, libgcc, libstdc++, pthread).

Cada stub recebe a Machine e lê os argumentos com m.arg(i); o valor
devolvido vai para EAX (ou EDX:EAX, se for tupla). Import sem stub falha
com mensagem clara: implemente-o aqui quando uma função precisar dele.

Determinismo: tempo, fuso e RNG ficam em LibcState e são injetados pelo
teste. Nada aqui lê o relógio ou o sistema de arquivos reais.
"""
from __future__ import annotations

import datetime as _dt
import struct
from typing import TYPE_CHECKING, Callable

from .glibc import GlibcRandom, rand_r

if TYPE_CHECKING:
    from .machine import Machine

ERANGE = 34
M32 = 0xFFFFFFFF


def _s32(x: int) -> int:
    x &= M32
    return x - (1 << 32) if x & 0x80000000 else x


class ProcessExit(Exception):
    """O código original chamou exit(); a emulação termina com esse código."""

    def __init__(self, code: int):
        super().__init__(f"exit({code})")
        self.code = code


class FakeOS:
    """Sistema operacional falso e determinístico, só em memória.

    Nada aqui toca no disco nem cria processos. Os testes configuram o
    estado (arquivos, diretórios, falhas) e leem o que o original fez.
    """

    def __init__(self) -> None:
        self.files: dict[bytes, bytearray] = {}   # caminho -> conteúdo
        self.dirs: dict[bytes, list[bytes]] = {}  # caminho -> nomes, na ordem do readdir
        self.stat_errno: int | None = None        # força stat() a falhar com este errno
        self.fopen_fail = False
        self.fopen_fail_write = False             # só fopen "w…" falha (EACCES)
        self.fclose_errno: int | None = None
        self.pipe_fail = False
        self.fork_result = 4242                    # >0 pai, 0 filho, <0 falha
        self.close_errno: int | None = None
        self.writes: dict[int, bytearray] = {}    # fd -> bytes escritos com write()
        self.execs: list[list[bytes]] = []        # argv de cada execlp
        self.dup2s: list[tuple[int, int]] = []
        self.open_files: dict[int, bytes] = {}    # FILE* -> caminho
        self.read_pos: dict[int, int] = {}        # FILE* -> posição (getc, fread, fwrite, fseek, ftell)
        self.write_limit: dict[bytes, int] = {}   # caminho -> tamanho máximo; além dele fwrite/putc falham (ENOSPC)
        self.fread_errno: int | None = None       # força fread() a falhar (0 itens) com este errno
        self.streams: dict[int, list] = {}        # filebuf* -> [caminho, posição] (libstdcxx.py)
        self.env: dict[bytes, bytes] = {}         # variáveis de ambiente (getenv)
        self.open_dirs: dict[int, list[bytes]] = {}  # DIR* -> nomes restantes
        self.rename_errno: int | None = None      # força rename() a falhar com este errno


class LibcState:
    def __init__(self, m: "Machine") -> None:
        self.m = m
        self.now = 1147953600  # 2006-05-18 12:00:00 UTC (data do bin/game)
        self.tz_offset_s = 0   # deslocamento do fuso para localtime()
        self.rng = GlibcRandom(1)
        self.output: list[tuple[str, bytes]] = []  # (stream, bytes) de printf/fprintf/puts
        self.errno_addr = m.ext_object("errno", 4)
        self.tm_addr = m.ext_object("localtime.tm", 44)
        self.tz_name = "UTC"  # o tm_zone de localtime() (o %Z de strftime)
        self.tz_name_addr = m.ext_object("localtime.zone", 16)
        self.strerror_addr = m.ext_object("strerror.buf", 128)
        self.stdout_obj = m.ext_object("stdout", 160)
        self.stderr_obj = m.ext_object("stderr", 160)
        self.os = FakeOS()
        self.sstreams: dict[int, list] = {}  # os std::istringstream (libstdcxx.py)
        self._next_handle = 0
        self._free_handles: dict[str, list[int]] = {}
        # exceções C++ em voo ou capturadas: objeto -> (typeinfo, símbolo, valor)
        self.exceptions: dict[int, tuple[int, str, object]] = {}
        self.caught: list[int] = []  # pilha de __cxa_begin_catch
        self.qm_results: dict[str, int] = {}  # resultado de cada stub (QueryManager e gamestubs)
        self.qm_data: dict[str, list] = {}  # dados que os stubs devolvem (ex.: getHouseOwners)

    def set_errno(self, v: int) -> None:
        self.m.write_u32(self.errno_addr, v)


# ---------------------------------------------------------------- printf
def format_c(m: "Machine", fmt: bytes, argp: int) -> bytes:
    """Subconjunto fiel do printf da glibc. argp aponta para o primeiro vararg."""
    out = bytearray()
    i, n = 0, len(fmt)

    def take(size: int = 4) -> int:
        nonlocal argp
        v = int.from_bytes(m.read(argp, size), "little")
        argp += size
        return v

    while i < n:
        c = fmt[i]
        if c != 0x25:  # '%'
            out.append(c)
            i += 1
            continue
        j = i + 1
        flags = b""
        while j < n and fmt[j:j + 1] in (b"-", b"+", b" ", b"0", b"#"):
            flags += fmt[j:j + 1]
            j += 1
        width = b""
        if fmt[j:j + 1] == b"*":
            w = _s32(take())
            if w < 0:
                flags += b"-"
                w = -w
            width = str(w).encode()
            j += 1
        while j < n and 0x30 <= fmt[j] <= 0x39:
            width += fmt[j:j + 1]
            j += 1
        prec = b""
        if fmt[j:j + 1] == b".":
            j += 1
            if fmt[j:j + 1] == b"*":
                p = _s32(take())
                prec = b"." + (str(p).encode() if p >= 0 else b"")
                j += 1
            else:
                k = j
                while j < n and 0x30 <= fmt[j] <= 0x39:
                    j += 1
                prec = b"." + (fmt[k:j] or b"0")
        length = b""
        while j < n and fmt[j:j + 1] in (b"h", b"l", b"L", b"q", b"j", b"z", b"t"):
            length += fmt[j:j + 1]
            j += 1
        conv = fmt[j:j + 1]
        j += 1
        spec = (b"%" + flags + width + prec).decode()
        big = length in (b"ll", b"q", b"j")

        if conv == b"%":
            out += b"%"
        elif conv in (b"d", b"i"):
            v = take(8) if big else take()
            v = v - (1 << 64) if big and v >> 63 else (_s32(v) if not big else v)
            if length == b"h":
                v = struct.unpack("<h", struct.pack("<H", v & 0xFFFF))[0]
            elif length == b"hh":
                v = struct.unpack("<b", struct.pack("<B", v & 0xFF))[0]
            out += (spec + "d").encode() % (v,)
        elif conv in (b"u", b"x", b"X", b"o"):
            v = take(8) if big else take()
            if length == b"h":
                v &= 0xFFFF
            elif length == b"hh":
                v &= 0xFF
            out += (spec + conv.decode()).encode() % (v,)
        elif conv == b"c":
            out += _pad(bytes([take() & 0xFF]), flags, width)
        elif conv == b"s":
            p = take()
            s = b"(null)" if p == 0 else m.read_cstr(p)
            if prec:
                s = s[:int(prec[1:] or b"0")]
            out += _pad(s, flags, width)
        elif conv == b"p":
            p = take()
            out += _pad(b"(nil)" if p == 0 else b"0x%x" % p, flags, width)
        elif conv in (b"f", b"F", b"e", b"E", b"g", b"G"):
            v = struct.unpack("<d", m.read(argp, 8))[0]
            argp += 8
            out += (spec + conv.decode()).encode() % (v,)
        elif conv == b"n":
            m.write_u32(take(), len(out))
        else:
            raise ValueError(f"conversão de printf não suportada: %{conv.decode(errors='replace')}")
        i = j
    return bytes(out)


def _pad(s: bytes, flags: bytes, width: bytes) -> bytes:
    w = int(width) if width else 0
    if len(s) >= w:
        return s
    return s + b" " * (w - len(s)) if b"-" in flags else b" " * (w - len(s)) + s


# ---------------------------------------------------------------- stubs
def _time(m: "Machine") -> int:
    p = m.arg(0)
    if p:
        m.write_u32(p, m.libc.now)
    return m.libc.now


def _localtime(m: "Machine") -> int:
    t = _s32(m.read_u32(m.arg(0)))
    tz = _dt.timezone(_dt.timedelta(seconds=m.libc.tz_offset_s))
    d = _dt.datetime.fromtimestamp(t, tz)
    tt = d.timetuple()
    fields = (d.second, d.minute, d.hour, d.day, d.month - 1, d.year - 1900,
              (d.weekday() + 1) % 7, tt.tm_yday - 1, 0, m.libc.tz_offset_s, m.libc.tz_name_addr)
    m.write(m.libc.tz_name_addr, m.libc.tz_name.encode("latin-1")[:15] + b"\0")
    m.write(m.libc.tm_addr, struct.pack("<9iiI", *fields))
    return m.libc.tm_addr


_MONTHS = ("Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec")
_WEEKDAYS = ("Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun")


def _ctime(m: "Machine") -> int:
    """ctime(time_t*): "Www Mmm dd hh:mm:ss yyyy" e a quebra de linha, na
    hora local (o fuso do emulador), num buffer novo."""
    t = _s32(m.read_u32(m.arg(0)))
    d = _dt.datetime.fromtimestamp(t, _dt.timezone(_dt.timedelta(seconds=m.libc.tz_offset_s)))
    text = f"{_WEEKDAYS[d.weekday()]} {_MONTHS[d.month - 1]} {d.day:2d} {d.hour:02d}:{d.minute:02d}:{d.second:02d} {d.year}\n"
    a = m.malloc(32)
    m.write(a, text.encode("latin-1") + b"\0")
    return a


_DAYS = ("Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat")


def _strftime(m: "Machine") -> int:
    """strftime(char* s, size_t max, const char* fmt, const struct tm*), no
    locale C: %d %e %m %y %Y %H %M %S %X %b %a %Z %%. Devolve 0 (e o
    conteúdo de s indefinido) se o texto e o 0 final não cabem em max."""
    dst, size, fmt, tp = m.arg(0), m.arg(1), m.read_cstr(m.arg(2)), m.arg(3)
    sec, mi, hour, mday, mon, year, wday = struct.unpack("<7i", m.read(tp, 28))
    zone = m.read_u32(tp + 40)
    conv = {b"d": b"%02d" % mday, b"e": b"%2d" % mday, b"m": b"%02d" % (mon + 1), b"y": b"%02d" % ((year + 1900) % 100),
            b"Y": b"%d" % (year + 1900), b"H": b"%02d" % hour, b"M": b"%02d" % mi, b"S": b"%02d" % sec,
            b"X": b"%02d:%02d:%02d" % (hour, mi, sec), b"b": _MONTHS[mon].encode(), b"a": _DAYS[wday].encode(),
            b"Z": m.read_cstr(zone) if zone else b"", b"%": b"%"}
    out = bytearray()
    i = 0
    while i < len(fmt):
        c = fmt[i:i + 1]
        if c == b"%" and i + 1 < len(fmt):
            k = fmt[i + 1:i + 2]
            if k not in conv:
                raise NotImplementedError(f"strftime %{k!r}")
            out += conv[k]
            i += 2
            continue
        out += c
        i += 1
    if len(out) + 1 > size:
        return 0
    m.write(dst, bytes(out) + b"\0")
    return len(out)


def _memcpy(m: "Machine") -> int:
    dst, src, n = m.arg(0), m.arg(1), m.arg(2)
    if n:
        m.write(dst, m.read(src, n))
    return dst


def _memset(m: "Machine") -> int:
    dst, c, n = m.arg(0), m.arg(1), m.arg(2)
    if n:
        m.write(dst, bytes([c & 0xFF]) * n)
    return dst


def _strlen(m: "Machine") -> int:
    return len(m.read_cstr(m.arg(0)))


def _strcpy(m: "Machine") -> int:
    dst = m.arg(0)
    m.write(dst, m.read_cstr(m.arg(1)) + b"\0")
    return dst


def _strncpy(m: "Machine") -> int:
    dst, src, n = m.arg(0), m.arg(1), m.arg(2)
    s = m.read_cstr(src)[:n]
    m.write(dst, s + b"\0" * (n - len(s)))
    return dst


def _strcat(m: "Machine") -> int:
    dst = m.arg(0)
    m.write(dst + len(m.read_cstr(dst)), m.read_cstr(m.arg(1)) + b"\0")
    return dst


def _strcmp(m: "Machine") -> int:
    a, b = m.read_cstr(m.arg(0)), m.read_cstr(m.arg(1))
    return 0 if a == b else (-1 if a < b else 1)


def _strchr(m: "Machine") -> int:
    p, c = m.arg(0), m.arg(1) & 0xFF
    s = m.read_cstr(p)
    if c == 0:
        return p + len(s)
    i = s.find(bytes([c]))
    return p + i if i >= 0 else 0


def _strstr(m: "Machine") -> int:
    p = m.arg(0)
    i = m.read_cstr(p).find(m.read_cstr(m.arg(1)))
    return p + i if i >= 0 else 0


def _malloc(m: "Machine") -> int:
    return m.malloc(m.arg(0))


def _free(m: "Machine") -> None:
    m.free(m.arg(0))


def _getpeername(m: "Machine") -> int:
    """getpeername(fd, sockaddr*, len*): o IPv4 de qm_data["PeerAddress"][fd]
    ([a, b, c, d]; 127.0.0.1 sem), a porta 7171."""
    a, b, c, d = (m.libc.qm_data.get("PeerAddress") or {}).get(str(m.arg(0)), [127, 0, 0, 1])
    m.write(m.arg(1), struct.pack("<HH4B8x", 2, 0x031c, a, b, c, d))
    return 0


def _inet_ntoa(m: "Machine") -> int:
    """inet_ntoa(struct in_addr): o texto num buffer novo (o argumento vem por
    valor)."""
    v = m.arg(0)
    text = "%d.%d.%d.%d" % (v & 0xFF, (v >> 8) & 0xFF, (v >> 16) & 0xFF, (v >> 24) & 0xFF)
    a = m.malloc(16)
    m.write(a, text.encode("latin-1") + bytes(1))
    return a


def _rand(m: "Machine") -> int:
    return m.libc.rng.next()


def _srand(m: "Machine") -> None:
    m.libc.rng.seed(m.arg(0))


def _rand_r(m: "Machine") -> int:
    p = m.arg(0)
    result, seed = rand_r(m.read_u32(p))
    m.write_u32(p, seed)
    return result


def _sprintf(m: "Machine") -> int:
    s = format_c(m, m.read_cstr(m.arg(1)), m.uc_esp() + 12)
    m.write(m.arg(0), s + b"\0")
    return len(s)


def _snprintf_core(m: "Machine", dst: int, size: int, fmt: int, argp: int) -> int:
    s = format_c(m, m.read_cstr(fmt), argp)
    if size:
        cut = s[:size - 1]
        m.write(dst, cut + b"\0")
    return len(s)


def _snprintf(m: "Machine") -> int:
    return _snprintf_core(m, m.arg(0), m.arg(1), m.arg(2), m.uc_esp() + 16)


def _vsnprintf(m: "Machine") -> int:
    return _snprintf_core(m, m.arg(0), m.arg(1), m.arg(2), m.arg(3))


def _printf(m: "Machine") -> int:
    s = format_c(m, m.read_cstr(m.arg(0)), m.uc_esp() + 8)
    m.libc.output.append(("stdout", s))
    return len(s)


def _fprintf(m: "Machine") -> int:
    s = format_c(m, m.read_cstr(m.arg(1)), m.uc_esp() + 12)
    fp = m.arg(0)
    path = m.libc.os.open_files.get(fp)
    if path is not None:  # arquivo aberto com fopen no FakeOS
        m.libc.os.files.setdefault(path, bytearray()).extend(s)
        return len(s)
    stream = "stderr" if fp == m.libc.stderr_obj else f"FILE@{fp:#x}"
    m.libc.output.append((stream, s))
    return len(s)


# ---------------------------------------------------------------- C++
def _cxa_allocate_exception(m: "Machine") -> int:
    return m.malloc(m.arg(0))


def _cxa_throw(m: "Machine") -> object:
    from .machine import NO_RETURN
    from .unwind import frame_regs
    obj, tinfo = m.arg(0), m.arg(1)
    names = [n for n, a in m.image.symbols.items() if a == tinfo]
    type_name = names[0].split("@")[0] if names else f"{tinfo:#x}"
    value = None
    if type_name in ("_ZTIPKc", "_ZTIPc"):  # const char* / char*
        value = m.read_cstr(m.read_u32(obj)).decode("latin-1")
    elif type_name in ("_ZTIi", "_ZTI6RESULT"):  # int e o enum RESULT: o valor em texto
        value = str(m.read_i32(obj))
    m.libc.exceptions[obj] = (tinfo, type_name, value)
    m.unwinder().throw(frame_regs(m), obj, tinfo, type_name, value)
    return NO_RETURN


def _unwind_resume(m: "Machine") -> object:
    from .machine import NO_RETURN
    from .unwind import frame_regs
    obj = m.arg(0)
    tinfo, type_name, value = m.libc.exceptions[obj]
    m.unwinder().throw(frame_regs(m), obj, tinfo, type_name, value)
    return NO_RETURN


def _cxa_begin_catch(m: "Machine") -> int:
    from .unwind import POINTER_TYPES
    obj = m.arg(0)
    m.libc.caught.append(obj)
    _, type_name, _ = m.libc.exceptions[obj]
    # Para um catch de ponteiro, o "objeto" é o próprio ponteiro lançado.
    return m.read_u32(obj) if type_name in POINTER_TYPES else obj


def _cxa_end_catch(m: "Machine") -> None:
    if m.libc.caught:
        m.libc.exceptions.pop(m.libc.caught.pop(), None)


def _cxa_rethrow(m: "Machine") -> object:
    from .machine import NO_RETURN
    from .unwind import frame_regs
    obj = m.libc.caught.pop()
    tinfo, type_name, value = m.libc.exceptions[obj]
    m.unwinder().throw(frame_regs(m), obj, tinfo, type_name, value)
    return NO_RETURN


# ---------------------------------------------------------------- FakeOS
ENOENT = 2


def _new_handle(m: "Machine", kind: str, size: int = 64) -> int:
    free = m.libc._free_handles.setdefault(kind, [])
    if free:  # reaproveita um handle fechado: a área de objetos externos é finita
        return free.pop()
    m.libc._next_handle += 1
    return m.ext_object(f"{kind}#{m.libc._next_handle}", size)


def _release_handle(m: "Machine", kind: str, h: int) -> None:
    free = m.libc._free_handles.setdefault(kind, [])
    if h not in free:
        free.append(h)


def _xstat(m: "Machine") -> int:
    fs, path = m.libc.os, m.read_cstr(m.arg(1))
    if fs.stat_errno is not None:
        m.libc.set_errno(fs.stat_errno)
        return -1
    if path in fs.files or path in fs.dirs:
        m.write(m.arg(2), b"\0" * 88)  # struct stat zerada
        return 0
    m.libc.set_errno(ENOENT)
    return -1


def _fopen(m: "Machine") -> int:
    fs = m.libc.os
    path, mode = m.read_cstr(m.arg(0)), m.read_cstr(m.arg(1))
    if fs.fopen_fail or (mode.startswith(b"r") and path not in fs.files):
        m.libc.set_errno(ENOENT)
        return 0
    if fs.fopen_fail_write and mode.startswith(b"w"):
        m.libc.set_errno(13)  # EACCES
        return 0
    if mode.startswith(b"w"):
        fs.files[path] = bytearray()
    fs.files.setdefault(path, bytearray())
    d, _, name = path.rpartition(b"/")
    if d in fs.dirs and name not in fs.dirs[d]:
        fs.dirs[d].append(name)  # arquivo novo entra no fim da ordem do readdir
    h = _new_handle(m, "FILE", 160)
    fs.open_files[h] = path
    fs.read_pos[h] = 0
    return h


def _getc(m: "Machine") -> int:
    fs, h = m.libc.os, m.arg(0)
    data, pos = fs.files.get(fs.open_files.get(h, b""), b""), fs.read_pos.get(h, 0)
    if pos >= len(data):
        return 0xFFFFFFFF  # EOF
    fs.read_pos[h] = pos + 1
    return data[pos]


def _ungetc(m: "Machine") -> int:
    c, h = _s32(m.arg(0)), m.arg(1)
    if c == -1:
        return 0xFFFFFFFF
    # Basta para o uso do original: devolve o último caractere lido.
    m.libc.os.read_pos[h] = max(0, m.libc.os.read_pos.get(h, 0) - 1)
    return c & 0xFF


def _getenv(m: "Machine") -> int:
    v = m.libc.os.env.get(m.read_cstr(m.arg(0)))
    if v is None:
        return 0
    return m.cstring(v)


def _fclose(m: "Machine") -> int:
    fs = m.libc.os
    if fs.open_files.pop(m.arg(0), None) is not None:
        _release_handle(m, "FILE", m.arg(0))
    fs.read_pos.pop(m.arg(0), None)
    if fs.fclose_errno is not None:
        m.libc.set_errno(fs.fclose_errno)
        return -1
    return 0


ENOSPC = 28


def _file_write(m: "Machine", h: int, data: bytes) -> int:
    """Escreve na posição atual do FILE*; devolve quantos bytes couberam."""
    fs = m.libc.os
    path = fs.open_files.get(h)
    if path is None:
        raise RuntimeError(f"escrita em FILE* não aberto: {h:#x}")
    buf, pos = fs.files.setdefault(path, bytearray()), fs.read_pos.get(h, 0)
    limit = fs.write_limit.get(path)
    n = len(data) if limit is None else max(0, min(len(data), limit - pos))
    if pos > len(buf):
        buf.extend(bytes(pos - len(buf)))
    buf[pos:pos + n] = data[:n]
    fs.read_pos[h] = pos + n
    if n < len(data):
        m.libc.set_errno(ENOSPC)
    return n


def _putc(m: "Machine") -> int:
    c = m.arg(0) & 0xFF
    return c if _file_write(m, m.arg(1), bytes([c])) == 1 else 0xFFFFFFFF


def _fwrite(m: "Machine") -> int:
    size, n = m.arg(1), m.arg(2)
    total = size * n
    if total == 0:
        return 0
    return _file_write(m, m.arg(3), m.read(m.arg(0), total)) // size


def _fread(m: "Machine") -> int:
    fs = m.libc.os
    dst, size, n, h = m.arg(0), m.arg(1), m.arg(2), m.arg(3)
    if fs.fread_errno is not None:
        m.libc.set_errno(fs.fread_errno)
        return 0
    if size * n == 0:
        return 0
    data, pos = fs.files.get(fs.open_files.get(h, b""), b""), fs.read_pos.get(h, 0)
    items = max(0, min(n, (len(data) - pos) // size))
    chunk = bytes(data[pos:pos + items * size])
    # Um item incompleto também é consumido, como na glibc.
    partial = bytes(data[pos + items * size:pos + min(len(data) - pos, (items + 1) * size)]) if items < n else b""
    m.write(dst, chunk + partial)
    fs.read_pos[h] = pos + len(chunk) + len(partial)
    return items


def _fseek(m: "Machine") -> int:
    fs = m.libc.os
    h, off, whence = m.arg(0), _s32(m.arg(1)), m.arg(2)
    size = len(fs.files.get(fs.open_files.get(h, b""), b""))
    base = {0: 0, 1: fs.read_pos.get(h, 0), 2: size}[whence]
    if base + off < 0:
        m.libc.set_errno(22)  # EINVAL
        return 0xFFFFFFFF
    fs.read_pos[h] = base + off
    return 0


def _ftell(m: "Machine") -> int:
    return m.libc.os.read_pos.get(m.arg(0), 0)


def _unlink(m: "Machine") -> int:
    fs, path = m.libc.os, m.read_cstr(m.arg(0))
    if path not in fs.files:
        m.libc.set_errno(ENOENT)
        return 0xFFFFFFFF
    del fs.files[path]
    d, _, name = path.rpartition(b"/")
    if d in fs.dirs and name in fs.dirs[d]:
        fs.dirs[d].remove(name)
    return 0


def _rename(m: "Machine") -> int:
    """rename(old, new): move o arquivo (substitui new). Com rename_errno,
    falha com esse errno; sem old, ENOENT."""
    fs = m.libc.os
    old, new = m.read_cstr(m.arg(0)), m.read_cstr(m.arg(1))
    if fs.rename_errno is not None:
        m.libc.set_errno(fs.rename_errno)
        return 0xFFFFFFFF
    if old not in fs.files:
        m.libc.set_errno(ENOENT)
        return 0xFFFFFFFF
    fs.files[new] = fs.files.pop(old)
    return 0


def _opendir(m: "Machine") -> int:
    fs, path = m.libc.os, m.read_cstr(m.arg(0))
    if path not in fs.dirs:
        m.libc.set_errno(ENOENT)
        return 0
    h = _new_handle(m, "DIR", 300)  # também guarda a struct dirent devolvida
    fs.open_dirs[h] = list(fs.dirs[path])
    return h


def _readdir(m: "Machine") -> int:
    h = m.arg(0)
    names = m.libc.os.open_dirs.get(h)
    if not names:
        return 0
    name = names.pop(0)[:255]
    # struct dirent (glibc i386): d_ino, d_off, d_reclen(2), d_type(1), d_name em +11
    m.write(h, struct.pack("<IIHB", 0, 0, 268, 0) + name + b"\0")
    return h


def _closedir(m: "Machine") -> int:
    if m.libc.os.open_dirs.pop(m.arg(0), None) is not None:
        _release_handle(m, "DIR", m.arg(0))
    return 0


def _pipe(m: "Machine") -> int:
    if m.libc.os.pipe_fail:
        return -1
    m.write(m.arg(0), struct.pack("<ii", 10, 11))
    return 0


def _fork(m: "Machine") -> int:
    return m.libc.os.fork_result


def _write(m: "Machine") -> int:
    """write(fd, buf, n). Com qm_data["SocketWrite"] (o socket do cliente,
    communication.c), cada chamada consome [ret, errno]: ret >= 0 aceita até
    ret bytes, -1 falha; o errno é sempre escrito; sem entradas, aceita tudo.
    As escritas aceitas vão ao stream "call" (fn "write")."""
    import json
    fd, buf, n = _s32(m.arg(0)), m.arg(1), _s32(m.arg(2))
    if "SocketWrite" not in m.libc.qm_data:
        m.libc.os.writes.setdefault(fd, bytearray()).extend(m.read(buf, n))
        return n
    seq = m.libc.qm_data["SocketWrite"]
    ret, errno = seq.pop(0) if seq else (n, 0)
    m.libc.set_errno(errno)
    if ret < 0:
        return 0xFFFFFFFF
    k = min(ret, n)
    m.libc.output.append(("call", json.dumps({"fn": "write", "fd": fd, "hex": m.read(buf, k).hex()}).encode()))
    return k


def _read(m: "Machine") -> int:
    """read(fd, buf, n) do socket do cliente: qm_data["SocketStream"] (hex) são
    os bytes que chegam; cada chamada consome [limite, errno] de
    qm_data["SocketRead"]: limite > 0 lê até ele (0 sem bytes: o fim),
    0 é o fim, -1 falha; sem entradas, lê o que houver. O errno é sempre
    escrito."""
    fd, buf, n = _s32(m.arg(0)), m.arg(1), _s32(m.arg(2))
    seq = m.libc.qm_data.get("SocketRead") or []
    limit, errno = seq.pop(0) if seq else (n, 0)
    m.libc.set_errno(errno)
    if limit < 0:
        return 0xFFFFFFFF
    stream = bytes.fromhex(m.libc.qm_data.get("SocketStream", ""))
    k = min(limit, n, len(stream))
    m.write(buf, stream[:k])
    m.libc.qm_data["SocketStream"] = stream[k:].hex()
    return k


def _poll(m: "Machine") -> int:
    """poll(fds, n, timeout): qm_data["Poll"] = [ret, revents] (os revents
    vão a todos os pollfd)."""
    fds, n = m.arg(0), m.arg(1)
    seq = m.libc.qm_data.get("PollSeq")  # um [ret, revents] por chamada; depois, o Poll
    ret, revents = seq.pop(0) if seq else m.libc.qm_data.get("Poll", [0, 0])
    for i in range(n):
        m.write(fds + 8 * i + 6, (revents & 0xFFFF).to_bytes(2, "little"))
    return ret & 0xFFFFFFFF


def _alarm(m: "Machine") -> int:
    import json
    m.libc.output.append(("call", json.dumps({"fn": "alarm", "s": m.arg(0)}).encode()))
    return 0


def _close(m: "Machine") -> int:
    """close(fd). Com qm_data["CloseRet"] (as threads de communication.c),
    registra e devolve o próximo [ret, errno] (sem entradas: 0)."""
    if "CloseRet" in m.libc.qm_data:
        _call(m, "close", fd=_s32(m.arg(0)))
        seq = m.libc.qm_data["CloseRet"]
        ret, errno = seq.pop(0) if seq else (0, 0)
        m.libc.set_errno(errno)
        return ret & 0xFFFFFFFF
    if m.libc.os.close_errno is not None:
        m.libc.set_errno(m.libc.os.close_errno)
        return -1
    return 0


def _call(m: "Machine", fn: str, **args) -> None:
    import json
    m.libc.output.append(("call", json.dumps({"fn": fn, **args}).encode()))


def _seq_ret(m: "Machine", name: str) -> int:
    """O próximo [ret, errno] de qm_data[name] (sem entradas: 0); grava o errno."""
    seq = m.libc.qm_data.get(name) or []
    ret, errno = seq.pop(0) if seq else (0, 0)
    m.libc.set_errno(errno)
    return ret & 0xFFFFFFFF


def _fcntl(m: "Machine") -> int:
    _call(m, "fcntl", fd=_s32(m.arg(0)), cmd=_s32(m.arg(1)), arg=_s32(m.arg(2)))
    return _seq_ret(m, "FcntlRet")


def _sigprocmask(m: "Machine") -> int:
    _call(m, "sigprocmask", how=_s32(m.arg(0)))
    return 0


def _sigwait(m: "Machine") -> int:
    """sigwait(set, &sig): o próximo sinal de qm_data["Sigwait"]."""
    seq = m.libc.qm_data.get("Sigwait") or []
    if not seq:
        from .machine import EmuError
        raise EmuError("sigwait sem sinais")
    m.write_u32(m.arg(1), seq.pop(0))
    return 0


def _socket(m: "Machine") -> int:
    _call(m, "socket", domain=_s32(m.arg(0)), type=_s32(m.arg(1)), proto=_s32(m.arg(2)))
    return m.libc.qm_data.get("SocketFd", 100) & 0xFFFFFFFF


def _setsockopt(m: "Machine") -> int:
    n = m.arg(4)
    _call(m, "setsockopt", fd=_s32(m.arg(0)), level=_s32(m.arg(1)), opt=_s32(m.arg(2)),
          val=m.read(m.arg(3), n).hex(), len=n)
    return _seq_ret(m, "SetsockoptRet")


def _inet_addr(m: "Machine") -> int:
    parts = m.read_cstr(m.arg(0)).decode("latin-1").split(".")
    try:
        b = bytes(int(x) for x in parts)
        return int.from_bytes(b, "little") if len(b) == 4 else 0xFFFFFFFF
    except ValueError:
        return 0xFFFFFFFF


def _bind(m: "Machine") -> int:
    _call(m, "bind", fd=_s32(m.arg(0)), addr=m.read(m.arg(1), m.arg(2)).hex())
    return _seq_ret(m, "BindRet")


def _listen(m: "Machine") -> int:
    _call(m, "listen", fd=_s32(m.arg(0)), backlog=_s32(m.arg(1)))
    return _seq_ret(m, "ListenRet")


def _accept(m: "Machine") -> int:
    _call(m, "accept", fd=_s32(m.arg(0)))
    return _seq_ret(m, "Accept")


def _connect(m: "Machine") -> int:
    """connect(fd, addr, len): registra o endereço; o próximo [ret, errno] de
    qm_data["ConnectRet"] (sem entradas: 0)."""
    _call(m, "connect", fd=_s32(m.arg(0)), addr=m.read(m.arg(1), m.arg(2)).hex())
    return _seq_ret(m, "ConnectRet")


def _gethostbyname_r(m: "Machine") -> int:
    """gethostbyname_r(name, ret, buf, buflen, &result, &herr): o endereço de
    qm_data["Hosts"][name] ([a, b, c, d]); sem ele, result NULL."""
    name = m.read_cstr(m.arg(0)).decode("latin-1")
    ret, buf, result = m.arg(1), m.arg(2), m.arg(4)
    addr = (m.libc.qm_data.get("Hosts") or {}).get(name)
    _call(m, "gethostbyname", name=name)
    if addr is None:
        m.write_u32(result, 0)
        return 0
    m.write(buf, bytes(addr))
    m.write_u32(buf + 8, buf)
    m.write_u32(buf + 12, 0)
    m.write_u32(ret + 0x10, buf + 8)
    m.write_u32(result, ret)
    return 0


def _sleep(m: "Machine") -> int:
    """sleep(s): registra; cada chamada consome a próxima lista de
    [endereço, valor] de qm_data["Sleep"] e a grava (u32)."""
    _call(m, "sleep", s=m.arg(0))
    acts = m.libc.qm_data.get("Sleep")
    if acts:
        for addr, val in acts.pop(0):
            m.write_u32(addr, val & 0xFFFFFFFF)
    return 0


def _dup2(m: "Machine") -> int:
    m.libc.os.dup2s.append((_s32(m.arg(0)), _s32(m.arg(1))))
    return m.arg(1)


def _execlp(m: "Machine") -> int:
    argv, i = [], 1
    while True:
        p = m.arg(i)
        if p == 0:
            break
        argv.append(m.read_cstr(p))
        i += 1
    m.libc.os.execs.append([m.read_cstr(m.arg(0))] + argv)
    m.libc.set_errno(ENOENT)
    return -1  # como se o exec falhasse: o original segue para exit()


def _puts(m: "Machine") -> int:
    m.libc.output.append(("stdout", m.read_cstr(m.arg(0)) + b"\n"))
    return 1


def _isprint(m: "Machine") -> int:
    c = _s32(m.arg(0))
    return 0x4000 if 0x20 <= c <= 0x7E else 0  # máscara _ISprint, locale "C"


def _strtol_internal(m: "Machine") -> int:
    p, endp, base = m.arg(0), m.arg(1), _s32(m.arg(2))
    s = m.read_cstr(p)
    i = 0
    while i < len(s) and s[i] in b" \t\n\v\f\r":
        i += 1
    neg = False
    if i < len(s) and s[i] in b"+-":
        neg = s[i] == 0x2D
        i += 1
    if base in (0, 16) and s[i:i + 2].lower() == b"0x" and s[i + 2:i + 3].isalnum() and int(chr(s[i + 2]), 36) < 16:
        i += 2
        base = 16
    elif base == 0:
        base = 8 if s[i:i + 1] == b"0" else 10
    start, v = i, 0
    while i < len(s):
        ch = s[i]
        d = ch - 48 if 48 <= ch <= 57 else (ch | 0x20) - 87 if 97 <= (ch | 0x20) <= 122 else 99
        if d >= base:
            break
        v = v * base + d
        i += 1
    if i == start:
        i = 0  # nenhum dígito: endptr = nptr
    v = -v if neg else v
    if v > 0x7FFFFFFF:
        v = 0x7FFFFFFF
        m.libc.set_errno(ERANGE)
    elif v < -0x80000000:
        v = -0x80000000
        m.libc.set_errno(ERANGE)
    if endp:
        m.write_u32(endp, p + i)
    return v & M32


def _sscanf(m: "Machine") -> int:
    """sscanf com %d (como glibc: brancos iniciais, sinal, estouro satura em
    LONG_MAX/LONG_MIN), brancos e caracteres literais. Devolve o número de
    conversões, ou EOF se a entrada acaba antes da primeira."""
    s, fmt, argp = m.read_cstr(m.arg(0)), m.read_cstr(m.arg(1)), 2
    i = j = n = 0
    ws = b" \t\n\v\f\r"
    while j < len(fmt):
        f = fmt[j]
        if f in ws:
            while i < len(s) and s[i] in ws:
                i += 1
            j += 1
            continue
        if f != 0x25:
            if i >= len(s):
                return n if n else 0xFFFFFFFF
            if s[i] != f:
                return n
            i, j = i + 1, j + 1
            continue
        conv = fmt[j + 1:j + 2]
        if conv != b"d":
            raise NotImplementedError(f"sscanf %{conv!r}")
        j += 2
        while i < len(s) and s[i] in ws:
            i += 1
        if i >= len(s):
            return n if n else 0xFFFFFFFF
        k = i
        if s[k:k + 1] in (b"+", b"-"):
            k += 1
        d = k
        while k < len(s) and 48 <= s[k] <= 57:
            k += 1
        if k == d:
            return n
        v = int(s[i:k])
        v = max(-0x80000000, min(0x7FFFFFFF, v))
        m.write_u32(m.arg(argp), v & M32)
        argp, n, i = argp + 1, n + 1, k
    return n


def _divdi3(m: "Machine") -> tuple[int, int]:
    a = m.arg(0) | (m.arg(1) << 32)
    b = m.arg(2) | (m.arg(3) << 32)
    a = a - (1 << 64) if a >> 63 else a
    b = b - (1 << 64) if b >> 63 else b
    q = abs(a) // abs(b)
    q = q if (a >= 0) == (b >= 0) else -q
    q &= (1 << 64) - 1
    return q & M32, q >> 32


def _thr_call(m: "Machine", fn: str, **args) -> None:
    import json
    m.libc.output.append(("call", json.dumps({"fn": fn, **args}).encode()))


def _thr_seq(m: "Machine", key: str, default):
    seq = m.libc.qm_data.get(key)
    return seq.pop(0) if seq else default


def _pthread_create(m: "Machine") -> int:
    """pthread_create(thread*, attr*, start, arg): registra a rotina e o
    bloco do ThreadStarter (fn, arg, detach); devolve o próximo de
    qm_data["PthreadCreateRet"] (0) e, com 0, grava o id (PthreadId, 0x9009)."""
    arg = m.arg(3)
    _thr_call(m, "pthread_create", attr=1 if m.arg(1) else 0, start=m.arg(2),
              body=m.read_u32(arg), arg=m.read_u32(arg + 4), detach=m.read(arg + 8, 1)[0])
    ret = _thr_seq(m, "PthreadCreateRet", 0) & M32
    if ret == 0:
        m.write_u32(m.arg(0), _thr_seq(m, "PthreadId", 0x9009) & M32)
    return ret


def _pthread_join(m: "Machine") -> int:
    """pthread_join(id, void**): registra; o valor de saída é o próximo de
    qm_data["PthreadJoinValue"]: null (nenhum) ou um int (num bloco novo)."""
    _thr_call(m, "pthread_join", id=m.arg(0))
    v = _thr_seq(m, "PthreadJoinValue", None)
    p = 0
    if v is not None:
        p = m.malloc(4)
        m.write_u32(p, v & M32)
    if m.arg(1):
        m.write_u32(m.arg(1), p)
    return 0


def _pthread_exit(m: "Machine") -> None:
    """pthread_exit(void*): registra o valor (o int apontado) e termina."""
    v = m.arg(0)
    _thr_call(m, "pthread_exit", value=_s32(m.read_u32(v)) if v else None)
    raise ProcessExit(0)


def _pthread_cond_wait(m: "Machine") -> int:
    """pthread_cond_wait(cond, mutex): outra thread sobe o semáforo (o
    contador fica 0x1c antes da condição, em threads.c) e registra."""
    _thr_call(m, "pthread_cond_wait")
    sem = m.arg(0) - 0x1c
    m.write_u32(sem, (m.read_u32(sem) + 1) & M32)
    return 0


def _thr_flagged(fn: str, *names: str) -> Callable:
    """Um modelo que devolve 0 e, com qm_data["ThreadsRecord"], registra."""
    def impl(m: "Machine") -> int:
        if m.libc.qm_data.get("ThreadsRecord"):
            _thr_call(m, fn, **{n: m.arg(i) for i, n in enumerate(names) if n})
        return 0
    return impl


def _shmget(m: "Machine") -> int:
    """shmget(key, size, flags): registra; o resultado é o próximo par
    [id, errno] de qm_data["Shmget"] (sem: [7, 0]); -1 grava o errno."""
    _thr_call(m, "shmget", key=_s32(m.arg(0)), size=m.arg(1), flags=m.arg(2))
    ret, errno = _thr_seq(m, "Shmget", [7, 0])
    if ret == -1:
        m.libc.set_errno(errno)
    return ret & M32


def _shmat(m: "Machine") -> int:
    """shmat(id, addr, flags): registra; com qm_data["ShmatFail"] (o
    próximo), -1; senão o segmento (um só por emulador, 0x6524 bytes)."""
    _thr_call(m, "shmat", id=_s32(m.arg(0)))
    if _thr_seq(m, "ShmatFail", 0):
        return M32
    seg = getattr(m.libc, "shm_segment", 0)
    if not seg:
        seg = m.libc.shm_segment = m.malloc(0x6524)
        m.write(seg, b"\0" * 0x6524)
    return seg


def _shmdt(m: "Machine") -> int:
    """shmdt(addr): registra; o resultado é o próximo de qm_data["ShmdtRet"] (0)."""
    _thr_call(m, "shmdt", seg=1 if m.arg(0) == getattr(m.libc, "shm_segment", 0) else 0)
    return _thr_seq(m, "ShmdtRet", 0) & M32


def _shmctl(m: "Machine") -> int:
    """shmctl(id, cmd, buf): registra; o resultado é o próximo de qm_data["ShmctlRet"] (0)."""
    _thr_call(m, "shmctl", id=_s32(m.arg(0)), cmd=m.arg(1))
    return _thr_seq(m, "ShmctlRet", 0) & M32


def _sigemptyset(m: "Machine") -> int:
    """sigemptyset(set): zera os 128 bytes."""
    m.write(m.arg(0), bytes(128))
    return 0


def _sigaction(m: "Machine") -> int:
    """sigaction(sig, act, oldact): registra o sinal, o tratador e os flags
    (sa_flags em +0x84); o resultado é o próximo de qm_data["SigactionRet"]
    (0) e, com 0, o tratador antigo é o próximo de SigactionOld (0)."""
    act = m.arg(1)
    _thr_call(m, "sigaction", sig=_s32(m.arg(0)), handler=m.read_u32(act) if act else None,
              flags=m.read_u32(act + 0x84) if act else None)
    ret = _thr_seq(m, "SigactionRet", 0)
    if ret == 0 and m.arg(2):
        m.write_u32(m.arg(2), _thr_seq(m, "SigactionOld", 0) & M32)
    return ret & M32


def _setitimer(m: "Machine") -> int:
    """setitimer(which, new, old): registra o intervalo e o valor."""
    v = m.arg(1)
    f = [_s32(m.read_u32(v + 4 * i)) for i in range(4)] if v else [None] * 4
    _thr_call(m, "setitimer", which=_s32(m.arg(0)), isec=f[0], iusec=f[1], sec=f[2], usec=f[3])
    return 0


def _sys_rec(fn: str, *names: str, ret: int = 0, strs: tuple = ()) -> Callable:
    """Um modelo que registra os argumentos (os de strs como texto) e devolve ret."""
    def impl(m: "Machine") -> int:
        args = {}
        for i, n in enumerate(names):
            v = m.arg(i)
            args[n] = m.read_cstr(v).decode("latin-1") if n in strs else _s32(v)
        _thr_call(m, fn, **args)
        return ret & M32
    return impl


def _sysconf(m: "Machine") -> int:
    """sysconf(name): registra; devolve o próximo de qm_data["Sysconf"] (4)."""
    _thr_call(m, "sysconf", name=_s32(m.arg(0)))
    return _thr_seq(m, "Sysconf", 4) & M32


def _sigpause(m: "Machine") -> int:
    """__sigpause(mask, is_sig): registra; cada chamada consome a próxima
    lista de [endereço, valor] de qm_data["Sigpause"] (os sinais que
    chegam) e a grava."""
    _thr_call(m, "sigpause")
    acts = m.libc.qm_data.get("Sigpause")
    if acts:
        for addr, val in acts.pop(0):
            m.write_u32(addr, val & M32)
    else:  # sem roteiro, o laço não teria fim
        raise ProcessExit(99)
    return M32


def _pthread_cancel(m: "Machine") -> int:
    """pthread_cancel(thread): só registra no stream "call"."""
    import json
    m.libc.output.append(("call", json.dumps({"fn": "pthread_cancel", "id": m.arg(0)}).encode()))
    return 0


def _kill(m: "Machine") -> int:
    """kill(pid, sig): só registra no stream "call" (o jogo acorda a thread
    de envio com SIGUSR2)."""
    import json
    m.libc.output.append(("call", json.dumps({"fn": "kill", "pid": m.arg(0), "sig": m.arg(1)}).encode()))
    seq = m.libc.qm_data.get("KillRet")  # o resultado de cada kill (0 sem)
    return (seq.pop(0) if seq else 0) & 0xFFFFFFFF


def _abort(m: "Machine") -> None:
    from .machine import EmuError
    raise EmuError("abort() chamado pelo código original")


def _exit(m: "Machine") -> None:
    raise ProcessExit(_s32(m.arg(0)))


# Textos do strerror da glibc para os errno que aparecem nos testes.
GLIBC_STRERROR = {
    0: "Success", 1: "Operation not permitted", 2: "No such file or directory", 5: "Input/output error",
    9: "Bad file descriptor", 12: "Cannot allocate memory", 13: "Permission denied",
    17: "File exists", 20: "Not a directory", 21: "Is a directory", 22: "Invalid argument",
    24: "Too many open files", 28: "No space left on device", 36: "File name too long",
}


def _strerror(m: "Machine") -> int:
    e = _s32(m.arg(0))
    text = GLIBC_STRERROR.get(e, f"Unknown error {e}")
    m.write(m.libc.strerror_addr, text.encode() + b"\0")
    return m.libc.strerror_addr


def _zero(_m: "Machine") -> int:
    return 0


def _error_capture(m: "Machine") -> None:
    """error(char* fmt, ...) do original (utils.c): grava no log de erros.

    Aqui a mensagem formatada é capturada no stream "error", para que os
    testes comparem o texto exato que o original registraria.
    """
    m.libc.output.append(("error", format_c(m, m.read_cstr(m.arg(0)), m.uc_esp() + 8)))


def _log_capture(m: "Machine") -> None:
    """Log(char* name, char* fmt, ...) do original (writer.c): grava no
    arquivo de log name. Aqui vai para o stream "log:<name>"."""
    name = m.read_cstr(m.arg(0)).decode("latin-1")
    m.libc.output.append(("log:" + name, format_c(m, m.read_cstr(m.arg(1)), m.uc_esp() + 12)))


def default_overrides() -> dict[str, Callable]:
    """Funções internas do binário substituídas por padrão (símbolo -> stub)."""
    from .querymanager import overrides as qm_overrides
    return {"_Z5errorPcz": _error_capture, "_Z3LogPcS_z": _log_capture, "_Z7InitLogPc": _zero,
            **qm_overrides()}


def default_stubs() -> dict[str, Callable]:
    from . import libstdcxx
    return libstdcxx.stubs() | {
        "time": _time,
        "localtime": _localtime,
        "ctime": _ctime,
        "strftime": _strftime,
        "memcpy": _memcpy,
        "memmove": _memcpy,  # _memcpy lê antes de escrever: seguro para sobreposição
        "memset": _memset,
        "strlen": _strlen,
        "strcpy": _strcpy,
        "strncpy": _strncpy,
        "strcat": _strcat,
        "strcmp": _strcmp,
        "strchr": _strchr,
        "strstr": _strstr,
        "malloc": _malloc,
        "free": _free,
        "_Znwj": _malloc,   # operator new(unsigned)
        "_Znaj": _malloc,   # operator new[](unsigned)
        "_ZdlPv": _free,    # operator delete(void*)
        "_ZdaPv": _free,    # operator delete[](void*)
        "rand": _rand,
        "getpeername": _getpeername,
        "inet_ntoa": _inet_ntoa,
        "srand": _srand,
        "rand_r": _rand_r,
        "sprintf": _sprintf,
    "sscanf": _sscanf,
        "snprintf": _snprintf,
        "vsnprintf": _vsnprintf,
        "printf": _printf,
        "fprintf": _fprintf,
        "puts": _puts,
        "isprint": _isprint,
        "__strtol_internal": _strtol_internal,
        "__divdi3": _divdi3,
        "__errno_location": lambda m: m.libc.errno_addr,
        "abort": _abort,
        "exit": _exit,
        "strerror": _strerror,
        "getenv": _getenv,
        "getc": _getc,
        "ungetc": _ungetc,
        "getpid": lambda m: 1000,
        "kill": _kill,
        "pthread_cancel": _pthread_cancel,
        "__cxa_atexit": _zero,
        "__cxa_allocate_exception": _cxa_allocate_exception,
        "__cxa_throw": _cxa_throw,
        "_Unwind_Resume": _unwind_resume,
        "__cxa_begin_catch": _cxa_begin_catch,
        "__cxa_end_catch": _cxa_end_catch,
        "__cxa_rethrow": _cxa_rethrow,
        "__xstat": _xstat,
        "fopen": _fopen,
        "fclose": _fclose,
        "putc": _putc,
        "unlink": _unlink,
        "rename": _rename,
        "fwrite": _fwrite,
        "fread": _fread,
        "fseek": _fseek,
        "ftell": _ftell,
        "opendir": _opendir,
        "readdir": _readdir,
        "closedir": _closedir,
        "pipe": _pipe,
        "fork": _fork,
        "write": _write,
        "read": _read,
        "poll": _poll,
        "alarm": _alarm,
        "close": _close,
        "dup2": _dup2,
        "execlp": _execlp,
        "waitpid": _zero,
        "pthread_mutex_init": _zero,
        "pthread_mutex_destroy": _zero,
        "pthread_mutex_lock": _zero,
        "pthread_mutex_unlock": _zero,
        "pthread_cond_init": _zero,
        "pthread_cond_destroy": _zero,
        "pthread_cond_signal": _zero,
        "sched_yield": _thr_flagged("sched_yield"),
        "usleep": _thr_flagged("usleep", "us"),
        "pthread_create": _pthread_create,
        "setsid": _sys_rec("setsid"),
        "umask": _sys_rec("umask", "mask"),
        "chdir": _sys_rec("chdir", "path", strs=("path",)),
        "sysconf": _sysconf,
        "execv": _sys_rec("execv", "path", ret=-1, strs=("path",)),
        "sigblock": _sys_rec("sigblock", "mask"),
        "__sigpause": _sigpause,
        "sigemptyset": _sigemptyset,
        "sigaction": _sigaction,
        "setitimer": _setitimer,
        "shmget": _shmget,
        "shmat": _shmat,
        "shmdt": _shmdt,
        "shmctl": _shmctl,
        "pthread_join": _pthread_join,
        "pthread_exit": _pthread_exit,
        "pthread_cond_wait": _pthread_cond_wait,
        "pthread_detach": _thr_flagged("pthread_detach", "id"),
        "pthread_attr_init": _thr_flagged("pthread_attr_init"),
        "pthread_attr_destroy": _thr_flagged("pthread_attr_destroy"),
        "pthread_attr_setstacksize": _thr_flagged("pthread_attr_setstacksize", "", "size"),
        "pthread_attr_setstack": _thr_flagged("pthread_attr_setstack", "", "stack", "size"),
        "sleep": _sleep,
        "fcntl": _fcntl,
        "sigfillset": _zero,
        "sigprocmask": _sigprocmask,
        "sigwait": _sigwait,
        "socket": _socket,
        "setsockopt": _setsockopt,
        "inet_addr": _inet_addr,
        "bind": _bind,
        "listen": _listen,
        "accept": _accept,
        "connect": _connect,
        "gethostbyname_r": _gethostbyname_r,
    }
