"""Checks the failure-probability calculation against values published in related work (Section 7.11).
Usage: python check_published.py"""
from fractions import Fraction
from math import comb
from scipy.optimize import brentq
from scipy.stats import binom


def exact(N, F, K):
    f = (K - 1) // 3
    return Fraction(sum(comb(F, j) * comb(N - F, K - j) for j in range(f + 1, min(K, F) + 1)), comb(N, K))


def size(p, eps):
    return next(K for K in range(4, 10**5, 3) if p(K) <= eps)


if __name__ == "__main__":
    print("N = 1,000, 2^-40, 10/20/25/30% Byzantine:", [size(lambda K: exact(1000, F, K), 2**-40) for F in (100, 200, 250, 300)])
    print("N = 1,000, 1e-9, 20%:", size(lambda K: exact(1000, 200, K), 1e-9))
    print("binomial, 1e-6, 20%:", size(lambda K: binom.sf((K - 1) // 3, K, .2), 1e-6))
    for K in (50, 100, 500, 1000, 3000):
        print("tolerated share, committee", K, [round(brentq(lambda b: binom.sf((K - 1) // 3, K, b) - e, 1e-4, .333), 3) for e in (1e-6, 1e-9, 1e-12)])
    for K in (4, 10, 21, 181, 229):
        print("unsafe draw, N = 1,000, 20%, K =", K, float(exact(1000, 200, K)))
