"""Formatador printf dos stubs, com uma memória falsa. Roda sem o binário."""
import struct
import unittest

from tibiaemu.libc import format_c


class FakeMem:
    """Memória mínima com a interface que format_c usa."""

    def __init__(self):
        self.mem = bytearray(4096)
        self.top = 1024

    def put(self, data: bytes) -> int:
        addr = self.top
        self.mem[addr:addr + len(data)] = data
        self.top += (len(data) + 15) & ~15
        return addr

    def read(self, addr, size):
        return bytes(self.mem[addr:addr + size])

    def write_u32(self, addr, v):
        self.mem[addr:addr + 4] = struct.pack("<I", v & 0xFFFFFFFF)

    def read_cstr(self, addr):
        end = self.mem.index(0, addr)
        return bytes(self.mem[addr:end])


def fmt(spec: str, *args) -> str:
    m = FakeMem()
    packed = b""
    for a in args:
        if isinstance(a, float):
            packed += struct.pack("<d", a)
        elif isinstance(a, bytes):
            packed += struct.pack("<I", m.put(a + b"\0"))
        elif isinstance(a, tuple) and a[0] == "ll":
            packed += struct.pack("<q", a[1])
        else:
            packed += struct.pack("<I", a & 0xFFFFFFFF)
    argp = m.put(packed or b"\0")
    return format_c(m, spec.encode(), argp).decode("latin-1")


class TestFormat(unittest.TestCase):
    def test_ints(self):
        self.assertEqual(fmt("%d %i %u", -5, 7, 0xFFFFFFFF), "-5 7 4294967295")
        self.assertEqual(fmt("%05d|%-4d|%+d", 42, 3, 9), "00042|3   |+9")
        self.assertEqual(fmt("%x %X %#x %o", 255, 255, 255, 8), "ff FF 0xff 10")
        self.assertEqual(fmt("%ld %lu", -1, 0xFFFFFFFF), "-1 4294967295")
        self.assertEqual(fmt("%lld", ("ll", -1234567890123)), "-1234567890123")
        self.assertEqual(fmt("%hd", 0x1FFFF), "-1")

    def test_strings_and_chars(self):
        self.assertEqual(fmt("[%s] [%5s] [%-5s] [%.2s]", b"ab", b"cd", b"ef", b"ghij"), "[ab] [   cd] [ef   ] [gh]")
        self.assertEqual(fmt("%c%c", 0x41, 0x42), "AB")
        self.assertEqual(fmt("%s", 0), "(null)")
        self.assertEqual(fmt("100%%"), "100%")

    def test_star_width(self):
        self.assertEqual(fmt("[%*d]", 4, 7), "[   7]")

    def test_float(self):
        self.assertEqual(fmt("%.2f", 3.14159), "3.14")

    def test_pointer(self):
        self.assertEqual(fmt("%p %p", 0, 0x1234), "(nil) 0x1234")


if __name__ == "__main__":
    unittest.main()
