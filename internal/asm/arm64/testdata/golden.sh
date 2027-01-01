#!/bin/sh
# Regenerates golden.txt, the encodings LLVM's assembler gives the instructions of
# cases.s, which `go test -run TestEncodings -cases` writes. Run in this directory.
set -e
MC=${MC:-llvm-mc-18}
$MC -triple=aarch64 -mattr=+neon -show-encoding cases.s 2>&1 |
  sed -n 's/.*encoding: \[0x\(..\),0x\(..\),0x\(..\),0x\(..\)\].*/\4\3\2\1/p' > enc.tmp
if [ "$(wc -l < enc.tmp)" != "$(wc -l < cases.s)" ]; then
  echo "llvm-mc rejected some instructions:" >&2
  $MC -triple=aarch64 -mattr=+neon -show-encoding cases.s 2>&1 | grep -A2 error >&2
  rm enc.tmp; exit 1
fi
paste enc.tmp cases.s > golden.txt
rm enc.tmp
