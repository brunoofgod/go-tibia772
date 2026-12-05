"""Mutação em paralelo: aplica cada mutação numa cópia do repositório
(git worktree), roda o teste diferencial e restaura.

uso: python tools/mutate/run.py <mutações.json> <padrão -run> [--full] [--workers N] [--dir D] [--timeout 60m]
    [--pkg ./test/differential/]

<mutações.json> é uma lista de [arquivo, trecho, troca]: o arquivo é
relativo ao repositório, e o trecho é trocado na primeira ocorrência.

Cada cópia fica em D/wN (padrão: tibia-go-mut ao lado do repositório) e é
sincronizada com a pasta de trabalho atual, inclusive o que não foi
commitado. As cópias ficam para as próximas rodadas (a sincronização é
rápida). Os testes usam TIBIA_GAME_BIN do ambiente.

O cache de build do Go (GOCACHE) da rodada fica em D/gocache e é apagado
no fim: cada mutante é uma compilação que nunca mais se repete, e no cache
normal elas se acumulam (o Go só apaga o que fica 5 dias sem uso). Dentro
da rodada o cache continua valendo para os pacotes que não mudam.

Saída: uma linha por mutação (DETECTADA / NÃO DETECTADA / NÃO APLICADA /
NÃO COMPILA; esta última é um mutante inválido, ou a máquina sem disco),
na ordem da lista, e o resumo. As que não foram detectadas vão para
<mutações>.surv.json, para rodar de novo (por exemplo com --full).
"""
from __future__ import annotations

import argparse
import concurrent.futures
import json
import os
import queue
import shutil
import subprocess
import sys
import time

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))


def git(*args: str, cwd: str = REPO) -> str:
    return subprocess.run(["git", *args], cwd=cwd, capture_output=True, text=True, check=True).stdout


def sync(wt: str) -> None:
    """Deixa a cópia igual à pasta de trabalho: o mesmo commit, sem nada
    a mais, e com os arquivos mudados ou novos copiados."""
    head = git("rev-parse", "HEAD").strip()
    if not os.path.isdir(wt):
        git("worktree", "add", "--detach", wt, head)
    git("checkout", "--detach", "--force", head, cwd=wt)
    git("clean", "-fdq", cwd=wt)
    # mudados ou novos em relação ao HEAD (no índice ou não) e os não rastreados
    changed = git("diff", "--name-only", "--diff-filter=d", "HEAD").splitlines()
    changed += git("ls-files", "-o", "--exclude-standard").splitlines()
    for rel in changed:
        src, dst = os.path.join(REPO, rel), os.path.join(wt, rel)
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        shutil.copy2(src, dst)
    for rel in git("diff", "--name-only", "--diff-filter=D", "HEAD").splitlines():  # apagados
        p = os.path.join(wt, rel)
        if os.path.exists(p):
            os.remove(p)


def run_one(wt: str, mut: list, pattern: str, full: bool, timeout: str, cache: str, pkg: str = "./test/differential/") -> tuple[str, str]:
    path, old, new = mut
    full_path = os.path.join(wt, path)
    src = open(full_path, encoding="utf-8").read()
    if old not in src:
        return "NÃO APLICADA", ""
    open(full_path, "w", encoding="utf-8", newline="\n").write(src.replace(old, new, 1))
    # TIBIA_FAILFAST: o primeiro pedaço que falha para os outros (o mutante
    # já foi pego); TIBIA_MUT_STRICT: um emulador que não sobe é erro, não
    # um teste pulado (que contaria como "não detectada").
    env = dict(os.environ, TIBIA_FAILFAST="1", TIBIA_MUT_STRICT="1", GOCACHE=cache)
    try:
        cmd = ["go", "test", pkg, "-run", pattern, "-count=1", "-failfast", "-timeout", timeout]
        if not full:
            cmd.append("-short")
        for _ in range(3):  # o emulador que não subiu: de novo
            r = subprocess.run(cmd, cwd=wt, env=env, capture_output=True, text=True, encoding="utf-8",
                               errors="replace")
            out = r.stdout + r.stderr  # o erro de compilação vem no stderr
            if "EMULADOR INDISPON" not in out:
                break
    finally:
        open(full_path, "w", encoding="utf-8", newline="\n").write(src)
    if "EMULADOR INDISPON" in out:
        return "ERRO", "o emulador não subiu"
    if "[build failed]" in out or "[setup failed]" in out:
        why = next((l.strip() for l in out.splitlines() if l.strip() and not l.startswith(("#", "FAIL"))), "")
        return "NÃO COMPILA", why[:160]
    if "\nFAIL" in out or out.startswith("FAIL"):
        why = next((l.strip() for l in out.splitlines() if "original" in l or "emulador" in l or "timed out" in l), "")
        return "DETECTADA", why[:160]
    return "NÃO DETECTADA", ""


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("muts")
    ap.add_argument("pattern")
    ap.add_argument("--full", action="store_true", help="roda o teste completo (sem -short)")
    ap.add_argument("--pkg", default="./test/differential/", help="o pacote dos testes (padrão: os diferenciais)")
    ap.add_argument("--timeout", default="60m",
                    help="tempo máximo de cada teste (go test -timeout); um mutante que não termina conta como detectado")
    ap.add_argument("--workers", type=int, default=max(1, (os.cpu_count() or 2) // 2 - 1))
    ap.add_argument("--dir", default=os.path.join(os.path.dirname(REPO), "tibia-go-mut"))
    a = ap.parse_args()
    muts = json.load(open(a.muts, encoding="utf-8"))
    n = max(1, min(a.workers, len(muts)))
    wts = [os.path.join(a.dir, f"w{i}") for i in range(n)]
    t0 = time.time()
    cache = os.path.join(a.dir, "gocache")
    shutil.rmtree(cache, ignore_errors=True)  # o resto de uma rodada interrompida
    git("worktree", "prune")  # cópias apagadas à mão
    for wt in wts:
        sync(wt)
    free: queue.Queue[str] = queue.Queue()
    for wt in wts:
        free.put(wt)

    def task(i: int) -> tuple[int, str, str]:
        wt = free.get()
        t1 = time.time()
        try:
            status, why = run_one(wt, muts[i], a.pattern, a.full, a.timeout, cache, a.pkg)
        finally:
            free.put(wt)
        return i, status, f"{time.time() - t1:.0f} s" + (f"; {why}" if why else "")

    results: dict[int, tuple[str, str]] = {}
    try:
        with concurrent.futures.ThreadPoolExecutor(max_workers=n) as ex:
            for i, status, why in ex.map(task, range(len(muts))):
                results[i] = (status, why)
                old = muts[i][1].strip().splitlines()[0][:90]
                print(f"{status}: {old}" + (f"  [{why}]" if why else ""), flush=True)
    finally:
        shutil.rmtree(cache, ignore_errors=True)
    surv = [muts[i] for i in range(len(muts)) if results[i][0] != "DETECTADA"]
    det = len(muts) - len(surv)
    stem = a.muts[:-5] if a.muts.endswith(".json") else a.muts
    json.dump(surv, open(stem + ".surv.json", "w", encoding="utf-8"), ensure_ascii=False)
    bad = sum(1 for st, _ in results.values() if st == "NÃO COMPILA")
    if bad:
        print(f"== ATENÇÃO: {bad} não compilaram (não contam como detectadas)", flush=True)
    print(f"== {det} de {len(muts)} detectadas; {len(surv)} em {stem}.surv.json; "
          f"{n} cópias, {time.time() - t0:.0f} s", flush=True)


if __name__ == "__main__":
    sys.exit(main())
