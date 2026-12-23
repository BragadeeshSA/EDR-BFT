"""Reproduces the numbers in the paper that does not come from the simulator.
Usage: python analysis.py   (needs numpy, scipy)"""
import hashlib, math
import numpy as np
from scipy.stats import binom, chi2, hypergeom

def p_unsafe(M, F, K):
    """Exact probability that K nodes drawn from M (F Byzantine) contain more than (K-1)//3 Byzantine."""
    return float(hypergeom.sf((K - 1) // 3, M, F, K))

def smallest(M, beta, eps):
    F = int(beta * M + 1e-9)
    return next((K for K in range(4, M + 1, 3) if p_unsafe(M, F, K) <= eps), None)

def captured_share(N, beta, M, zipf, rng):
    """Largest share of a top-M pool that F coordinated last voters can win (Proposition 3)."""
    F = int(N * beta); w = 1 / np.arange(1, N + 1) ** zipf; w /= w.sum()
    votes = rng.multinomial(N - F, w)[rng.permutation(N)]
    byz = np.zeros(N, bool); byz[rng.choice(N, F, replace=False)] = True
    h, z = np.sort(votes[~byz])[::-1], np.sort(votes[byz])[::-1]; best = 0
    for b in range(1, min(F, M) + 1):
        need = h[M - b] + 1 if M - b < N - F else 0
        if np.maximum(need - z[:b], 0).sum() <= F: best = b
    return best / M

def draw(seed, M, K):
    """Algorithm 1: Fisher-Yates driven by SHA-256 in counter mode with rejection sampling."""
    a = list(range(M)); ctr = 0; buf = b""
    for i in range(K):
        r = M - i; lim = (1 << 32) // r * r
        while True:
            if len(buf) < 4: buf = hashlib.sha256(seed + ctr.to_bytes(8, "big")).digest(); ctr += 1
            x = int.from_bytes(buf[:4], "big"); buf = buf[4:]
            if x < lim: break
        j = i + x % r; a[i], a[j] = a[j], a[i]
    return a[:K]

if __name__ == "__main__":
    print("== Paper: smallest safe committee at eps = 1e-6")
    for b in (.1, .15, .2, .25, .3):
        kb = next(K for K in range(4, 20000, 3) if binom.sf((K - 1) // 3, K, b) <= 1e-6)
        kh = 3 * math.ceil((math.log(1e6) / (2 * (1 / 3 - b) ** 2) - 1) / 3) + 1
        print(b, [smallest(M, b, 1e-6) for M in (100, 250, 500, 1000, 10000)], "binomial", kb, "Hoeffding", kh)
    print("5 of 1000, beta .2:", round(p_unsafe(1000, 200, 5), 4))
    print("exclusion of 0/50/100 Byzantine:", [next(K for K in range(4, 1000, 3) if p_unsafe(1000 - x, 200 - x, K) <= 1e-6) for x in (0, 50, 100)])
    print("== Paper: captured share of a top-M pool (mean of 200 elections)")
    rng = np.random.default_rng(7)
    for z in (0, .5, 1.0):
        print("Zipf", z, {M: round(float(np.mean([captured_share(1000, .2, M, z, rng) for _ in range(200)])), 3) for M in (50, 100, 200, 400, 800)})
    print("== Paper: grinding")
    p = p_unsafe(1000, 200, 181)
    for e in (0, 10, 20, 30):
        print("2^%d" % e, -math.expm1(2.0 ** e * math.log1p(-p)), next(K for K in range(4, 1000, 3) if p_unsafe(1000, 200, K) * 2.0 ** e <= 1e-6))
    print("== Paper: fairness")
    for M, K in ((20, 5), (100, 31), (1000, 181)):
        c = np.zeros(M, int); T = 10000
        for t in range(T): c[draw(b"epoch" + t.to_bytes(8, "big"), M, K)] += 1
        E = T * K / M; X = ((c - E) ** 2).sum() / (E * (1 - K / M)) * (M - 1) / M
        print((M, K), "total", c.sum(), "range", c.min(), c.max(), "sd %.1f chi2 %.1f p %.2f" % (c.std(), X, chi2.sf(X, M - 1)))
