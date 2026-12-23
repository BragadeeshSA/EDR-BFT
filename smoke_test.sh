#!/bin/sh
# Quick check (under a minute): one simulation and one small prototype network.
set -e
cd "$(dirname "$0")"
echo "Simulator, EDR-BFT, 1,000 nodes, committee of 181 (about 1,447 transactions per second expected):"
echo '{"Proto":"edr","N":1000,"K":181,"Txs":2000,"TxB":500,"BW":1e8,"Delay":0.05,"Jit":0.1,"Fan":4,"Cores":4,"Ver":45e-6,"Sign":23e-6,"Pair":1.02e-3,"BlsSign":0.46e-3,"Timeout":5,"Blocks":10,"LeafOnly":true,"Seed":1000}' | sim/sim
echo "Prototype, 14 nodes, committee of 7, two double voters (honestExcluded must be 0):"
echo '{"N":14,"K":7,"Epochs":2,"Slots":4,"Txs":20,"TxB":500,"Fan":4,"BW":1e8,"Delay":0.02,"Jit":0.1,"Equiv":2,"Silent":0,"Slow":1,"Seed":5}' | proto/proto
