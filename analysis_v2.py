"""Numbers added in the paper. Usage: python analysis_v2.py (needs numpy, scipy; analysis.py in the same folder)"""
import math, os, sys
import numpy as np
from scipy.stats import hypergeom
here = os.path.dirname(os.path.abspath(__file__))
sys.path[:0] = [here]
from analysis import p_unsafe, smallest

print("== Table 3: effect of the number of possible seeds (N=1000, F=200, K=181)")
P = lambda M, F, K: p_unsafe(M, F, K)
def seeds(g, K): return -math.expm1(g * math.log1p(-P(1000, 200, K)))
def need(fn): return next(K for K in range(4, 1000, 3) if fn(K) <= 1e-6)
print("none", P(1000, 200, 181))
for e in (10, 20): print("influenced seed, variants 2^%d" % e, "unsafe", seeds(2 ** e, 181), "K needed", need(lambda K: seeds(2 ** e, K)))

print("== Table 4, exact column:", {K: P(1000, 200, K) for K in (61, 100)}, "(other columns: order.c)")
print("== Lemma 2: exposure of own nodes never raises the risk; largest increase over x = 1..199:",
      max(P(1000 - x, 200 - x, 181) - P(1000 - x + 1, 200 - x + 1, 181) for x in range(1, 200)))
print("exclusion of 0/50/100 offenders, K:", [next(K for K in range(4, 1000, 3) if P(1000 - x, 200 - x, K) <= 1e-6) for x in (0, 50, 100)])

print("== Captured share when each node may name v candidates (N=1000, 20% coordinated, 200 elections)")
def share(M, v, z, rng, rep=200, N=1000, F=200):
    H = N - F; w = 1 / np.arange(1, N + 1) ** z; w /= w.sum(); out = []
    for _ in range(rep):
        g = np.log(w)[None, :] - np.log(rng.exponential(size=(H, N)))
        votes = np.bincount(np.argpartition(-g, v - 1, axis=1)[:, :v].ravel(), minlength=N)[rng.permutation(N)]
        byz = np.zeros(N, bool); byz[rng.choice(N, F, replace=False)] = True
        h, q, best = np.sort(votes[~byz])[::-1], np.sort(votes[byz])[::-1], 0
        for b in range(1, min(F, M) + 1):
            d = np.maximum((h[M - b] + 1 if M - b < H else 0) - q[:b], 0)
            if d.max() <= F and d.sum() <= F * v: best = b  # one vote per voter and candidate, v per voter
        out.append(best / M)
    return round(float(np.mean(out)), 3)
rng = np.random.default_rng(11)
for z in (0, 1.0): print("Zipf", z, {(M, v): share(M, v, z, rng) for M in (100, 200) for v in (1, 3, 10)})
print("== K at N=1000, beta=0.2:", {e: smallest(1000, .2, e) for e in (1e-3, 1e-6, 1e-9, 1e-12)})
print("== K at N=1000, eps=1e-6:", {b: smallest(1000, b, 1e-6) for b in (.1, .15, .2, .25, .3)})
