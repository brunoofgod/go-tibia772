"""uso: python gen_spells.py <asm de InitSpells> <saída .go> [bin/game]

Gera a tabela de InitSpells (magic.c) a partir do asm: cada chamada de
CreateSpell (o número e as sílabas) e os campos escritos depois dela."""
import re, struct, sys

BIN = sys.argv[3] if len(sys.argv) > 3 else 'bin/game'  # o binário original (fora do repositório)
ASM = sys.argv[1]
f = open(BIN, 'rb').read()
shoff = struct.unpack_from('<I', f, 32)[0]; shn = struct.unpack_from('<H', f, 48)[0]
secs = [struct.unpack_from('<IIIIIIIIII', f, shoff + i * 40) for i in range(shn)]


def cstr(a):
    for s in secs:
        if s[3] <= a < s[3] + s[5] and s[1] == 1:
            b = s[4] + a - s[3]
            return f[b:f.index(b'\0', b)]
    raise ValueError(hex(a))


lines = open(ASM, encoding='utf-8', errors='replace').read().split('\n')
entries, args, cur = [], {}, None
fields = {0x10: 'Level', 0x12: 'RuneLevel', 0x14: 'Flags', 0x18: 'Mana', 0x1c: 'SoulPoints', 0x20: 'Amount',
          0xa: 'RuneGr', 0xb: 'RuneNr', 0xc: 'Comment'}
for l in lines:
    m = re.search(r'movl\s+\$0x([0-9a-f]+),(0x[0-9a-f]+)?\(%esp\)', l)
    if m:
        off = int(m.group(2), 16) if m.group(2) else 0
        args[off] = int(m.group(1), 16)
        continue
    if 'call' in l and 'CreateSpell' in l:
        nr = args.pop(0)
        words = []
        for off in sorted(args):
            s = cstr(args[off])
            if s == b'':
                break
            words.append(s.decode('latin-1'))
        cur = {'nr': nr, 'words': words, 'set': {}}
        entries.append(cur)
        args = {}
        continue
    m = re.search(r'mov([wlb])\s+\$0x([0-9a-f]+),(0x[0-9a-f]+)\(%eax\)', l)
    if m and cur is not None:
        off = int(m.group(3), 16)
        v = int(m.group(2), 16)
        if m.group(1) == 'l' and v >= 1 << 31:
            v -= 1 << 32
        name = fields[off]
        cur['set'][name] = cstr(v).decode('latin-1') if name == 'Comment' else v
nrs = [e['nr'] for e in entries]
assert len(nrs) == len(set(nrs)), 'repetidas'
out = ['// Código gerado por gen_spells.py a partir de InitSpells @0x0808ba20 (magic.c).', '',
       'package spell', '', '// spellTable são as chamadas de CreateSpell de InitSpells, na ordem, com os',
       '// campos escritos depois de cada uma (os que faltam ficam em 0).', 'var spellTable = []spellInit{']
for e in entries:
    ws = ', '.join('"%s"' % w for w in e['words'])
    parts = [f'nr: {e["nr"]}', f'syllables: []string{{{ws}}}']
    for k in ['Comment', 'Level', 'RuneLevel', 'Flags', 'Mana', 'SoulPoints', 'Amount', 'RuneGr', 'RuneNr']:
        if k in e['set']:
            v = e['set'][k]
            parts.append(f'{k[0].lower() + k[1:]}: {v!r}' if k != 'Comment' else f'comment: "{v}"')
    out.append('\t{' + ', '.join(parts) + '},')
out.append('}')
open(sys.argv[2], 'w', encoding='utf-8', newline='\n').write('\n'.join(out) + '\n')
print(len(entries), 'magias')
