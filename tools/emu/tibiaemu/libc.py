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


class LibcState:
    def __init__(self, m: "Machine") -> None:
        self.m = m
        self.now = 1147953600  # 2006-05-18 12:00:00 UTC (data do bin/game)
        self.tz_offset_s = 0   # deslocamento do fuso para localtime()
        self.rng = GlibcRandom(1)
        self.output: list[tuple[str, bytes]] = []  # (stream, bytes) de printf/fprintf/puts
        self.errno_addr = m.ext_object("errno", 4)
        self.tm_addr = m.ext_object("localtime.tm", 44)
        self.strerror_addr = m.ext_object("strerror.buf", 128)
        self.stdout_obj = m.ext_object("stdout", 160)
        self.stderr_obj = m.ext_object("stderr", 160)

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
              (d.weekday() + 1) % 7, tt.tm_yday - 1, 0, m.libc.tz_offset_s, 0)
    m.write(m.libc.tm_addr, struct.pack("<9iiI", *fields))
    return m.libc.tm_addr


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
    stream = "stderr" if m.arg(0) == m.libc.stderr_obj else f"FILE@{m.arg(0):#x}"
    s = format_c(m, m.read_cstr(m.arg(1)), m.uc_esp() + 12)
    m.libc.output.append((stream, s))
    return len(s)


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


def _divdi3(m: "Machine") -> tuple[int, int]:
    a = m.arg(0) | (m.arg(1) << 32)
    b = m.arg(2) | (m.arg(3) << 32)
    a = a - (1 << 64) if a >> 63 else a
    b = b - (1 << 64) if b >> 63 else b
    q = abs(a) // abs(b)
    q = q if (a >= 0) == (b >= 0) else -q
    q &= (1 << 64) - 1
    return q & M32, q >> 32


def _abort(m: "Machine") -> None:
    from .machine import EmuError
    raise EmuError("abort() chamado pelo código original")


def _exit(m: "Machine") -> None:
    from .machine import EmuError
    raise EmuError(f"exit({_s32(m.arg(0))}) chamado pelo código original")


def _strerror(m: "Machine") -> int:
    m.write(m.libc.strerror_addr, f"Error {_s32(m.arg(0))}".encode() + b"\0")
    return m.libc.strerror_addr


def _zero(_m: "Machine") -> int:
    return 0


def _error_capture(m: "Machine") -> None:
    """error(char* fmt, ...) do original (utils.c): grava no log de erros.

    Aqui a mensagem formatada é capturada no stream "error", para que os
    testes comparem o texto exato que o original registraria.
    """
    m.libc.output.append(("error", format_c(m, m.read_cstr(m.arg(0)), m.uc_esp() + 8)))


def default_overrides() -> dict[str, Callable]:
    """Funções internas do binário substituídas por padrão (símbolo -> stub)."""
    return {"_Z5errorPcz": _error_capture}


def default_stubs() -> dict[str, Callable]:
    return {
        "time": _time,
        "localtime": _localtime,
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
        "srand": _srand,
        "rand_r": _rand_r,
        "sprintf": _sprintf,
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
        "getenv": _zero,
        "getpid": lambda m: 1000,
        "__cxa_atexit": _zero,
        "pthread_mutex_init": _zero,
        "pthread_mutex_destroy": _zero,
        "pthread_mutex_lock": _zero,
        "pthread_mutex_unlock": _zero,
        "pthread_cond_init": _zero,
        "pthread_cond_destroy": _zero,
        "pthread_cond_signal": _zero,
        "sched_yield": _zero,
        "usleep": _zero,
        "sleep": _zero,
    }
