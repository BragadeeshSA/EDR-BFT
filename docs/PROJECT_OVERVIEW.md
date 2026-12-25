# EDR-BFT: project overview

This document explains the project in plain language: the question behind it, the proposed solution, how the work was carried out, what was found, and where each part can be found in this repository. No knowledge of blockchains is needed.

## 1. The question

Several organisations, such as the manufacturers, carriers and retailers of a supply chain, can share one ledger that is not controlled by any of them. Their computers, called **nodes**, have to agree on every new block of records, even if some of the nodes are faulty or dishonest. Such nodes are called **Byzantine**, and protocols that tolerate them are called Byzantine fault-tolerant (BFT).

In the classical protocol PBFT, every node sends its votes to every other node. With 1,000 nodes, this means about two million messages for one block. A common way to reduce this load is to let a small **committee**, drawn at random, decide on behalf of all, much like a jury.

The project asks: **how can such a committee be chosen so that the risk of a bad committee is known and stays very small, even if dishonest nodes try to influence the selection?**

## 2. The idea

EDR-BFT stands for *Evidence-based Delegated-Random Byzantine Fault Tolerance*. It builds on the delegated-random structure of DRBFT (Zhan et al., 2021) and adds a fixed order of steps before the draw. It works like a public lottery: the list of participants is closed first, and only then is the winning number drawn.

```mermaid
flowchart LR
    A["1. Evidence<br/>a node is excluded only<br/>if it signed two<br/>conflicting messages"] --> B["2. Pool freeze<br/>the list of candidates<br/>is closed"]
    B --> C["3. Seed<br/>a joint signature on the list<br/>gives one random number"]
    C --> D["4. Draw<br/>the list is shuffled and the<br/>first K nodes are taken"]
    D --> E["5. Consensus<br/>the committee agrees<br/>on each block"]
    E --> F["All other nodes receive<br/>the block and its proof"]
    E -. "prepares the next committee" .-> A
```

| Design rule | Reason |
|---|---|
| Exclusion only on proof | An honest node can never be removed, not even a slow one |
| Pool closed before the seed exists | The list cannot be adapted to a known random number |
| Only one possible seed | Nobody can try several numbers and keep the best one |
| Committee size from an exact formula | The risk is chosen in advance, for example one in a million per term |

## 3. How the work was carried out

```mermaid
flowchart TD
    Q["Question and design rules"] --> P["Proofs<br/>safety for every strategy in the model,<br/>agreement and liveness"]
    P --> S["Exact calculations<br/>committee sizes, risk, fairness"]
    S --> M["Simulator<br/>networks of 100 to 10,000 nodes"]
    M --> T["Prototype<br/>real messages and signatures,<br/>used to check the simulator"]
    M --> N["Mixed network conditions<br/>regions, unequal links, lost messages"]
    M --> R["Comparison with related<br/>committee designs"]
    T --> O["Results and stated limits"]
    N --> O
    R --> O
```

1. **Proofs.** It was proved that the calculated risk holds for every strategy allowed by the adversary model, including the choice of which dishonest nodes are exposed, and when.
2. **Exact calculations.** Committee sizes and risks were computed exactly. A risk of one in a million is too small to be observed in a test run.
3. **Simulation.** EDR-BFT, PBFT and HotStuff were run with the same network, the same cryptographic costs and the same way of passing on blocks, so that only the protocols differ.
4. **Prototype.** A working version with real signatures and real messages was built. The links between the nodes are emulated. It was used to check the times given by the simulator and to test the selection rules with misbehaving nodes.
5. **Mixed conditions.** The comparison was repeated with nodes in different regions, unequal connections and messages that have to be sent again.
6. **Comparison with related designs.** Committee sizes used in related work were run in the same simulator, and the calculations were checked against published values.

## 4. Main results

All values are for 20% Byzantine nodes and a risk of at most one in a million per term, unless stated otherwise.

| Question | Result |
|---|---|
| How large must the committee be? | 181 members for 1,000 nodes |
| How many messages are needed per block? | 66,159 instead of 1,998,999 with PBFT, about 30 times fewer |
| What does the fixed order bring? | If ten dishonest nodes could be exposed after the seed is known, the risk would be 136 times higher |
| Speed with 1,000 nodes, one block at a time | 1,447 transactions per second (TPS); PBFT 1,118; HotStuff run by all nodes 1,009 |
| Speed with 10,000 nodes, eight blocks in progress | 5,866 TPS; HotStuff run by all nodes 2,686 |
| Speed under mixed network conditions, one block at a time | 28% to 32% above PBFT on average, and ahead on all 40 networks tested |
| Does the simulator match the prototype? | Within about 5% for up to 31 voting members; the largest difference is 12%, at 43 members |

![Throughput by network size](../figures/p1_fig3.png)

**When does a committee help most?** It always reduces the number of messages and of voting nodes. It raises the speed clearly when votes are the limiting factor, that is, with fast links, thousands of nodes or costly message handling. With eight blocks in progress on slow links and up to 1,000 nodes, all protocols reach similar speeds.

## 5. From a question to the code

| To find out... | look at | Paper |
|---|---|---|
| how committee sizes and risks are computed | `analysis.py`, `analysis_v2.py` | Section 5 |
| what happens if the pool stays open after the seed | `order.c`, `late.c` | Section 5.3 |
| how adversary strategies were tested | `bench/strategies.c` | Section 5.1 |
| how the protocols are simulated | `sim/main.go` | Section 6.2 |
| how the prototype works | `proto/main.go` | Sections 6.4 and 7.9 |
| what the key handover costs | `bench/reshare/` | Section 7.8 |
| how the mixed conditions were run | `sim/run_v4.py` | Section 7.10 |
| how the values were checked against related work | `check_published.py` | Section 7.11 |
| the raw results behind the tables | `results/` | Section 7 |
| how the figures are drawn | `make_figures.py` | Figures 1 to 5 |

A good starting point is `sh setup.sh`, followed by `sh smoke_test.sh`. The second script runs one simulation and one small prototype network in under a minute. The commands for every table are listed in the [README](../README.md).

## 6. What the results do and do not cover

- The proofs, risks, committee sizes and message counts follow from the rules of the protocol and are the same on any hardware.
- Speeds depend on machines and links. The large networks were simulated, and the prototype was run with emulated links and at most 86 nodes. Absolute speeds have to be measured in each installation.
- It is assumed that fewer than one third of all nodes are Byzantine, and that the set of Byzantine nodes does not change between the pool freeze and the end of a term.
- The code was written for research. It has had no security audit and is not meant for production use.

## 7. Next steps

- a pilot with a few organisations next to an existing system, including the key handover and the replacement of a failed leader in the prototype
- a test over a wide-area network
- a combination with protocols in which many nodes propose blocks at the same time
- a draw that takes the organisations behind the nodes into account

## 8. Terms

| Term | Meaning |
|---|---|
| Block | A group of records that is added to the ledger together |
| Byzantine node | A node that may break any rule |
| Committee | The small group of nodes that votes on behalf of all |
| Epoch (term) | The period served by one committee |
| Pool | The list of nodes from which the committee is drawn |
| Seed | The random number that decides the draw |
| Threshold signature | A signature that a group can only produce together |
| TPS | Transactions per second |
| PBFT, HotStuff | Two established BFT protocols used for comparison |
