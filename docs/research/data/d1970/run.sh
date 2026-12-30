#!/bin/sh
# D1970's 10,000-page runs: one render at a time, each probe under
# /usr/bin/time -l (CPU = user + sys, max RSS), the PDF streamed into SHA-256.
# Built as §21 says: the Java probe (EwPeak.java) into jb/ with gen/java and
# host/java, the C# probe (EwPeak.cs as Program.cs) into csbin/ with
# gen/csharp and host/csharp; ledger-10000.html is financial.py --pages 10000.
cd "$(dirname "$0")"
for mode in loop route whole; do
  for host in java csharp; do
    if [ "$host" = java ]; then
      set -- /opt/homebrew/opt/openjdk/bin/java -Xmx24g -cp jb com._3sln.nome.EwPeak "$mode" ledger-10000.html
    else
      set -- dotnet csbin/cs.dll "$mode" ledger-10000.html
    fi
    s=$(date +%s)
    /usr/bin/time -l "$@" > "out-$host-$mode.txt" 2> "time-$host-$mode.txt"
    echo "$host $mode rc=$? wall=$(( $(date +%s) - s )) $(cat out-$host-$mode.txt) load=$(uptime | sed 's/.*averages: //')" >> results.txt
  done
done
