"""Redraws the figures from results/. Usage: python make_figures.py  (needs numpy, pandas, scipy, matplotlib)
The flow diagram p1_fig1 contains no data."""
import json, os
import numpy as np, pandas as pd, matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib.patches import FancyBboxPatch
from matplotlib.ticker import NullLocator
from scipy.stats import hypergeom, t as student
HERE = os.path.dirname(os.path.abspath(__file__)); R = os.path.join(HERE, "results"); OUT = os.path.join(HERE, "figures"); os.makedirs(OUT, exist_ok=True)
plt.rcParams.update({"font.family": "DejaVu Sans", "font.size": 8, "axes.labelsize": 8, "xtick.labelsize": 7, "ytick.labelsize": 7, "axes.spines.top": False,
                     "axes.spines.right": False, "legend.frameon": False, "savefig.dpi": 400, "savefig.bbox": "tight", "axes.linewidth": .8})
BL, OR, GN, PU, GR = "#1F5FA8", "#D1602A", "#2E8B6A", "#7A5BA8", "#777777"
S = pd.read_csv(os.path.join(R, "sweeps.csv")); load = lambda f: json.load(open(os.path.join(R, f)))
def ser(tag, x, **kw):
    d = S[S.tag == tag]
    for k, v in kw.items(): d = d[d[k] == v]
    g = d.groupby(x)[["tps", "lat"]]; m = g.mean(); n = g.count().tps
    m["ci"] = student.ppf(.975, np.maximum(n - 1, 1)) * g.std().tps / np.sqrt(n)
    return m
X = pd.DataFrame([dict(tag=r["tag"], Proto=r["cfg"]["Proto"], N=r["cfg"]["N"], K=r["cfg"]["K"], Beta=r["cfg"].get("Beta"), tps=r["tps"], lat=r["lat"]) for r in load("extra.json")])
pfail = lambda M, F, K: hypergeom.sf((K - 1) // 3, M, F, K)
def letter(a, s): a.text(-.16, 1.03, s, transform=a.transAxes, fontsize=10, fontweight="bold")
def save(fig, name): fig.savefig(os.path.join(OUT, name + ".png")); plt.close(fig)
def logx(a, t, l): a.set_xscale("log"); a.set_xticks(t); a.set_xticklabels(l); a.xaxis.set_minor_locator(NullLocator())
def box(ax, x, y, w, h, title, lines, c):
    ax.add_patch(FancyBboxPatch((x, y), w, h, boxstyle="round,pad=0,rounding_size=1.2", fc="white", ec=c, lw=1.2))
    ax.text(x + w / 2, y + h - 3, title, ha="center", va="center", fontsize=8, fontweight="bold")
    for i, s in enumerate(lines): ax.text(x + w / 2, y + h - 7.6 - 3.9 * i, s, ha="center", va="center", fontsize=7)
def arr(ax, a, b, c=GR): ax.annotate("", xy=b, xytext=a, arrowprops=dict(arrowstyle="-|>", color=c, lw=1.1, shrinkA=0, shrinkB=0))
NT, NL = [100, 200, 500, 1000, 2000, 5000, 10000], ["100", "200", "500", "1k", "2k", "5k", "10k"]

def p1_fig1():
    fig, ax = plt.subplots(figsize=(7.1, 3.0)); ax.set_xlim(0, 142); ax.set_ylim(0, 60); ax.axis("off")
    ax.text(0, 58, "Once per epoch, in this order", color=BL, va="center"); ax.text(115, 58, "Once per block", color=OR, va="center")
    for x, w, t, l in ((0, 25, "1  Evidence", ["proof means two", "conflicting signed", "votes or blocks"]), (28.5, 25, "2  Pool freeze", ["finalised block", "fixes pool and", "its digest $\\rho_e$"]), (57, 25, "3  Seed", ["unique threshold", "signature on $\\rho_e$", "gives the seed"]), (85.5, 25, "4  Draw", ["K = 3f + 1 of M,", "K from exact", "sizing"])): box(ax, x, 32, w, 22, t, l, BL)
    box(ax, 115, 32, 27, 22, "5  Consensus", ["block by relay tree", "prepare, commit", "quorum 2f + 1"], OR)
    for a, b in ((25, 28.5), (53.5, 57), (82, 85.5), (110.5, 115)): arr(ax, (a, 43), (b, 43))
    box(ax, 109, 4, 33, 16, "Learners", ["N \u2212 K nodes get block", "and certificate"], GR); arr(ax, (128.5, 32), (128.5, 20))
    ax.plot([119, 119, 41], [32, 26, 26], color=BL, lw=1.1); arr(ax, (12.5, 26), (12.5, 32), BL); ax.plot([41, 12.5], [26, 26], color=BL, lw=1.1)
    ax.text(55, 22.8, "evidence and shares of the current epoch prepare the next one", fontsize=7, color=BL, ha="center", va="center")
    ax.text(47, 11, "Every step is recorded on the ledger, so any node\ncan recompute the pool, the seed and the committee.", fontsize=7, ha="center", va="center", color="#444444"); save(fig, "p1_fig1")

def p1_fig2():
    cur, cap = load("curves.json"), load("capture.json"); Ms = [50, 100, 200, 400, 800]
    fig, (a, b) = plt.subplots(1, 2, figsize=(7.1, 2.9))
    for be, m, c in (("0.1", "o", GN), ("0.2", "s", BL), ("0.25", "^", PU), ("0.3", "D", OR)):
        k, p = np.array(cur[be]).T; s = p > 1e-12; k, p = k[s], p[s]; i = np.arange(0, len(k), max(1, len(k) // 7))
        a.semilogy(k, p, color=c, lw=1.3); a.plot(k[i], p[i], m, color=c, ms=4)
    a.axhline(1e-6, color=GR, lw=.9, ls="--"); a.set_ylim(1e-12, 2.5); a.set_xlim(-6, 410); a.set_yticks([1, 1e-3, 1e-6, 1e-9, 1e-12]); a.minorticks_off()
    for s, x, y, c in (("\u03b2 = 0.10", 105, 4e-11, GN), ("\u03b2 = 0.20", 305, 2e-11, BL), ("\u03b2 = 0.25", 300, 4e-4, PU), ("\u03b2 = 0.30", 300, 3e-1, OR)): a.text(x, y, s, color=c, va="center")
    a.text(235, 4e-6, "\u03b5 = 10\u207b\u2076", fontsize=7, color="#444444", va="center"); a.set_xlabel("Committee size K (M = 1,000)"); a.set_ylabel("Probability committee is unsafe"); letter(a, "a")
    for z, l, m, c in (("0", "most votes win, uniform votes", "o", OR), ("1.0", "most votes win, concentrated votes", "^", PU)):
        v = np.array([cap[f"{z}|{M}"] for M in Ms]); b.errorbar(Ms, v[:, 0], yerr=[v[:, 0] - v[:, 1], v[:, 2] - v[:, 0]], color=c, marker=m, ms=4.5, lw=1.3, capsize=2, label=l)
    b.plot(Ms, [.2] * 5, color=BL, marker="s", ms=4.5, lw=1.3, label="evidence-based pool (this work)"); b.axhline(1 / 3, color=GR, lw=.9, ls="--"); b.text(46, .30, "1/3", fontsize=7, va="center", color="#444444")
    logx(b, Ms, Ms); b.set_ylim(0, 1.2); b.set_yticks([0, .25, .5, .75, 1]); b.set_xlim(44, 910); b.set_xlabel("Candidate pool size M (N = 1,000)"); b.set_ylabel("Byzantine share of the pool"); b.legend(fontsize=7, loc="upper right"); letter(b, "b")
    fig.tight_layout(w_pad=2); save(fig, "p1_fig2")

V3 = pd.DataFrame([dict(tag=r["tag"], P={"edr": "edr", "pbft-tree": "pbft-tree"}.get(r["cfg"]["Proto"], "hs-com" if r["cfg"].get("K") else "hotstuff"), N=r["cfg"]["N"], W=r["cfg"]["Pipe"], Msg=r["cfg"].get("Msg", 0) * 1e6, tps=r.get("tpsSteady", r["tps"]), lat=r["lat"]) for r in load("v3.json")])
FOUR = (("edr", "EDR-BFT (this work)", "s", BL, 1.8), ("hs-com", "HotStuff, same committee", "v", "#B08A00", 1.2), ("pbft-tree", "PBFT, all nodes", "o", GN, 1.2), ("hotstuff", "HotStuff, all nodes", "^", PU, 1.2))
def bars(a, d, x, c, m, w, l, sc=1):
    g = d.groupby(x).tps; n = g.count(); h = student.ppf(.975, np.maximum(n - 1, 1)) * g.std().fillna(0) / np.sqrt(n)
    a.errorbar(n.index, g.mean() / sc, yerr=h / sc, color=c, marker=m, ms=4.5, lw=w, capsize=2, label=l)
def key(fig, a): fig.legend(*a.get_legend_handles_labels(), loc="lower center", ncols=4, fontsize=7, bbox_to_anchor=(.5, -.03)); fig.tight_layout(rect=(0, .06, 1, 1), w_pad=2)
# Shows: Throughput against network size, one block at a time (a) and eight in flight (b), four protocols.
# Methods: p1_fig3.png
# 1. Simulated each protocol for 100 to 10,000 nodes with the default settings.
# 2. (a) runs one consensus instance at a time, (b) keeps up to eight in flight and leaves out 12 warm-up blocks.
# 3. Points are means over runs and bars are 95% t intervals.
def p1_fig3():
    fig, (a, b) = plt.subplots(1, 2, figsize=(7.1, 3.1)); eight = V3[(V3.W == 8) & ((V3.tag == "NP") | (V3.tag == "W"))]
    for p, l, m, c, w in FOUR:
        d = ser("N", "N", Proto=p) if p != "hs-com" else X[X.tag == "HC"].groupby("N")[["tps", "lat"]].mean(); a.plot(d.index, d.tps, color=c, marker=m, ms=4.5, lw=w, label=l); bars(b, eight[eight.P == p], "N", c, m, w, l)
    for x in (a, b): logx(x, NT, NL); x.set_xlabel("Nodes in the network, N"); x.set_ylabel("Throughput (transactions/s)"); x.set_xlim(85, 12000)
    a.set_ylim(0, 2000); b.set_ylim(0, 8000); a.set_title("One block at a time", fontsize=8, loc="left"); b.set_title("Eight blocks in flight", fontsize=8, loc="left"); letter(a, "a"); letter(b, "b"); key(fig, a); save(fig, "p1_fig3")
# Shows: Throughput against blocks in flight (a) and against handling cost per message (b), 1,000 nodes, four protocols.
# Methods: p1_fig4.png
# 1. (a) varied the number of blocks in flight from 1 to 16 on 100 Mbit/s links.
# 2. (b) charged each message sent or received a fixed time on one core, on 1 Gbit/s links with 32 blocks in flight.
# 3. Points are means over runs after warm-up; bars are 95% t intervals; PBFT in (b) is one run per point.
def p1_fig4():
    fig, (a, b) = plt.subplots(1, 2, figsize=(7.1, 3.1))
    for p, l, m, c, w in FOUR: bars(a, V3[(V3.tag == "W") & (V3.P == p)], "W", c, m, w, l); bars(b, V3[(V3.tag == "MC") & (V3.P == p)], "Msg", c, m, w, l, 1000)
    logx(a, [1, 2, 4, 8, 16], [1, 2, 4, 8, 16]); a.set_ylim(0, 7000); a.set_xlabel("Blocks in flight (100 Mbit/s)"); a.set_ylabel("Throughput (transactions/s)")
    b.set_xticks([2, 10, 50]); b.set_xlim(-2, 53); b.set_xticks([0, 10, 20, 30, 40, 50]); b.set_ylim(0, 70); b.set_xlabel("Handling time per message (\u00b5s, 1 Gbit/s)"); b.set_ylabel("Throughput (thousand transactions/s)"); letter(a, "a"); letter(b, "b"); key(fig, a); save(fig, "p1_fig4")

def p1_fig5():
    fig, (a, b) = plt.subplots(1, 2, figsize=(7.1, 2.9)); d = ser("K", "K"); a.axvspan(5, 179, color="#F6E3D9", lw=0); a.plot(d.index, d.tps, color=BL, lw=1.6)
    for k, y in zip(d.index, d.tps): a.plot(k, y, marker="s", ms=5, color=BL, mfc="white" if pfail(1000, 200, int(k)) > 1e-6 else BL)
    t = [7, 13, 31, 61, 100, 181, 400]; logx(a, t, t); a.set_xlim(6, 450); a.set_ylim(0, 4000); a.text(33, 3650, "misses the safety target", fontsize=7, color="#8A3A10", ha="center", va="center")
    a.set_xlabel("Committee size K (N = 1,000)"); a.set_ylabel("Throughput, one block at a time (tx/s)"); letter(a, "a")
    N, K = np.array(NT, float), np.array([61, 97, 151, 181, 202, 217, 223], float)
    b.plot(N, (N - 1) + 2 * N * (N - 1), color=GN, marker="o", ms=4.5, lw=1.2); b.plot(N, (K - 1) + 2 * K * (K - 1) + N - K, color=BL, marker="s", ms=4.5, lw=1.8); b.plot(N, 7 * (N - 1), color=PU, marker="^", ms=4.5, lw=1.2)
    logx(b, NT, NL); b.set_yscale("log"); b.set_yticks([1e3, 1e4, 1e5, 1e6, 1e7, 1e8]); b.set_yticklabels(["1k", "10k", "100k", "1M", "10M", "100M"]); b.yaxis.set_minor_locator(NullLocator())
    b.text(1150, 9e6, "PBFT", color=GN, ha="right"); b.text(3200, 2.6e5, "EDR-BFT", color=BL, ha="center"); b.text(1300, 3.2e3, "HotStuff", color=PU, va="center")
    b.set_ylim(400, 4e8); b.set_xlabel("Nodes in the network, N"); b.set_ylabel("Messages per block"); letter(b, "b"); fig.tight_layout(w_pad=2); save(fig, "p1_fig5")

if __name__ == "__main__":
    for f in (p1_fig1, p1_fig2, p1_fig3, p1_fig4, p1_fig5): f()
