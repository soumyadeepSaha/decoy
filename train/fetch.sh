#!/bin/sh
# Downloads the public corpora used to train and score the name detector.
set -eu
cd "$(dirname "$0")"; mkdir -p data
uner=https://raw.githubusercontent.com/UniversalNER/UNER_English-EWT/master
wnut=https://raw.githubusercontent.com/leondz/emerging_entities_17/master
for s in train dev test; do curl -fsSL -o data/ewt-$s.iob2 "$uner/en_ewt-ud-$s.iob2"; done
curl -fsSL -o data/wnut-train.conll "$wnut/wnut17train.conll"
curl -fsSL -o data/wnut-dev.conll "$wnut/emerging.dev.conll"
curl -fsSL -o data/wnut-test.conll "$wnut/emerging.test.annotated"
echo "ready: train/data"
