# EDR-BFT

Code and raw results for the paper *EDR-BFT: Evidence-Based Committee Selection with a Fixed Pool and a Unique Seed for Consortium Blockchains* by Bragadeesh Srinivasan Ananthanarayanan, Jayakumar Chandrasekaran and Surendar Madhawa, Garden City University, Bengaluru, India.

EDR-BFT selects a small committee that runs Byzantine fault-tolerant consensus for a consortium blockchain. A node leaves the candidate pool only on cryptographic proof that it voted twice, the pool is final before the random seed exists, and the seed is a threshold signature with a single valid value.

![The steps of EDR-BFT](figures/p1_fig1.png)

**New here?** The [project overview](docs/PROJECT_OVERVIEW.md) explains the question, the method, the results and the structure of this repository in plain language.

## Quick start

Requirements: Linux, Go 1.21 or later, gcc, git, and Python 3 with the packages in `requirements.txt`.

```
pip install -r requirements.txt
sh setup.sh       # fetches the BLS library and builds every program
sh smoke_test.sh  # one simulation and one small prototype network
python make_figures.py    # redraws all figures from the stored results
```

## Contents

| Path | What it is | In the paper |
|---|---|---|
| `sim/` | Discrete-event simulator of EDR-BFT, PBFT and HotStuff | Section 6.2 |
| `proto/` | Prototype: real messages over TCP, Ed25519 and BLS12-381 signatures, emulated link bandwidth and delay | Sections 6.4 and 7.9 |
| `bench/reshare/` | Cost of the key handover | Section 7.8 |
| `bench/draw/` | Speed of the seeded draw | Section 4.4 |
| `bench/msgcost.c` | Cost of sending and receiving a small message | Section 7.2 |
| `bench/strategies.c` | Adversary strategies for Theorem 1 | Section 5.1 |
| `analysis.py`, `analysis_v2.py` | Committee sizes, vote capture, seed variants, fairness | Section 5 |
| `order.c`, `late.c` | Risk when the pool stays open after the seed (`late.c` is the fast version for K = 181) | Section 5.3 |
| `check_published.py` | Failure probabilities compared with values published in related work | Section 7.11 |
| `results/` | Raw results of all runs | Section 7 |
| `docs/PROJECT_OVERVIEW.md` | Overview of the project in plain language | |
| `make_figures.py`, `figures/` | Figures 1 to 5 | |

## Reproducing the tables

Run `sh setup.sh` first. The times are for two processor cores.

| Command | Output | Tables and figures |
|---|---|---|
| `python sim/run_all.py` | `results/sweeps.json` | Tables 8 and 10, Fig. 5 |
| `python sim/run_extra.py` | HotStuff on the committee, more seeds | Tables 8 and 9 |
| `python sim/run_v3.py` | `sim/v3.json` (about 30 min) | Tables 8, 9 and 11, Figs. 3 and 4 |
| `python sim/run_v4.py` | `sim/v4.json` (about 10 min) | Tables 13 and 14 |
| `python check_published.py` | printed | Table 14, Section 7.11 |
| `python proto/run_proto.py`, `python proto/run_proto_v3.py` | `proto/*.json` (about 35 min) | Table 12, protocol checks |
| `python analysis.py`, `python analysis_v2.py` | printed | Tables 3, 4 and 6, Fig. 2 |
| `./late 1000 200 181 10 100000 11` | printed (arguments: N F K x trials seed) | Table 5 |

`make_figures.py` reads `results/`. To redraw the figures from new runs, copy the new `.json` files there.

## Scope

- The simulator can place nodes in regions, give them unequal bandwidth and add retransmission delays (off by default). It does not model congestion control or disk access. The handling cost of a message is a parameter.
- The prototype runs all nodes on one host with emulated links and processes one block at a time. A trusted dealer takes the place of the key handover, and view change is left to the simulator.
- This is research code. It has had no security audit and is not meant for production use.

## License and citation

MIT License, see `LICENSE`. Citation details are in `CITATION.cff`. The BLS library [blst](https://github.com/supranational/blst) is fetched separately and has its own license.
