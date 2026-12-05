"""Gera o inventario das portas (interfaces Go) que o runtime precisa ligar.
Uso (na raiz do repo): python -I specs/tools/gen_ports.py specs/inventory/ports.csv

Varre internal/ (sem *_test.go) e lista cada metodo de cada `type X interface`.
A chave e (package, interface, method). Regerar so adiciona portas novas, atualiza
`signature` e remove as que sumiram do codigo; `adapter`, `status` e `notes` nunca
sao sobrescritos.

status: todo | wired | verified (specs/07-runtime.md, secao 6).
"""
import csv, os, re, sys

FIELDS = ['module', 'package', 'interface', 'method', 'signature', 'adapter', 'status', 'notes']
IFACE = re.compile(r'^type (\w+) interface \{\n(.*?)^\}', re.M | re.S)
ONELINE = re.compile(r'^type (\w+) interface\{ ?(.*?) ?\}$', re.M)
METHOD = re.compile(r'^(\w+)(\(.*)$')


def module_of(pkg):
    parts = pkg.split('/')
    return parts[1] if len(parts) > 1 else pkg


def scan(root):
    rows = []
    for dp, _, fs in os.walk(root):
        for f in sorted(fs):
            if not f.endswith('.go') or f.endswith('_test.go'):
                continue
            src = open(os.path.join(dp, f), encoding='utf8').read()
            pkg = dp.replace(os.sep, '/')
            bodies = [(m.group(1), m.group(2).split('\n')) for m in IFACE.finditer(src)]
            bodies += [(m.group(1), [m.group(2)]) for m in ONELINE.finditer(src)]
            for name, lines in bodies:
                for line in lines:
                    line = line.split('//')[0].strip()
                    mm = METHOD.match(line)
                    if mm:
                        sig = re.sub(r'\s+', ' ', mm.group(2))
                        rows.append({'module': module_of(pkg), 'package': pkg, 'interface': name,
                                     'method': mm.group(1), 'signature': sig})
                    elif line:  # interface embutida
                        rows.append({'module': module_of(pkg), 'package': pkg, 'interface': name,
                                     'method': '(embed) ' + line, 'signature': ''})
    return rows


def main(out):
    old = {}
    if os.path.exists(out):
        with open(out, newline='', encoding='utf8') as fh:
            for r in csv.DictReader(fh):
                old[(r['package'], r['interface'], r['method'])] = r
    rows = scan('internal')
    for r in rows:
        prev = old.get((r['package'], r['interface'], r['method']))
        r['adapter'] = prev['adapter'] if prev else ''
        r['status'] = prev['status'] if prev else ('n/a' if r['method'].startswith('(embed)') else 'todo')
        r['notes'] = prev['notes'] if prev else ''
    rows.sort(key=lambda r: (r['package'], r['interface'], r['method']))
    with open(out, 'w', newline='', encoding='utf8') as fh:
        w = csv.DictWriter(fh, FIELDS, lineterminator='\n')
        w.writeheader()
        w.writerows(rows)
    real = [r for r in rows if r['status'] != 'n/a']
    by = {}
    for r in real:
        by[r['status']] = by.get(r['status'], 0) + 1
    print(f"{len({(r['package'], r['interface']) for r in rows})} interfaces, {len(real)} metodos:",
          ', '.join(f'{k} {v}' for k, v in sorted(by.items())))


if __name__ == '__main__':
    main(sys.argv[1] if len(sys.argv) > 1 else 'specs/inventory/ports.csv')
