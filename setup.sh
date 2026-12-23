#!/bin/sh
# Fetches the BLS library at the version used for the paper and builds every program.
set -e
cd "$(dirname "$0")"
if [ ! -d proto/blst ]; then
  git clone https://github.com/supranational/blst.git proto/blst
  git -C proto/blst checkout -q b14d398b4fb16e919b1c48b3f74605f2d2d6f226
fi
(cd sim && go build -o sim .)
(cd proto && go build -o proto .)
(cd bench/reshare && go build -o reshare .)
(cd bench/draw && go build -o draw .)
gcc -O2 -o bench/msgcost bench/msgcost.c
gcc -O3 -o bench/strategies bench/strategies.c -lm
gcc -O3 -o order order.c -lm
gcc -O3 -o late late.c -lm
echo "Build finished."
