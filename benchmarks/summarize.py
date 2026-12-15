#!/usr/bin/env python3
"""Turn `go test -bench` output into Markdown tables of medians.

Usage: python3 summarize.py results/bench.txt > results/summary.md
(benchstat gives the statistically rigorous view; this is the compact one.)
"""
import re, sys, statistics, collections

rows = collections.defaultdict(lambda: collections.defaultdict(list))
pat = re.compile(r'^Benchmark(\S+?)/lib=(\S+?)-\d+\s+\d+\s+([\d.]+) ns/op(?:\s+([\d.]+) MB/s)?\s+(\d+) B/op\s+(\d+) allocs/op')
for line in open(sys.argv[1]):
    m = pat.match(line)
    if m:
        name, lib, ns, mbs, bop, allocs = m.groups()
        rows[name][lib].append((float(ns), float(mbs or 0), int(bop), int(allocs)))

def med(vals, i):
    return statistics.median(v[i] for v in vals)

def fmt_ns(ns):
    if ns >= 1e6: return f"{ns/1e6:.2f} ms"
    if ns >= 1e3: return f"{ns/1e3:.2f} µs"
    return f"{ns:.0f} ns"

groups = collections.OrderedDict()
for name in rows:
    groups.setdefault(name.split('/')[0], []).append(name)

for g, names in groups.items():
    libs = []
    for n in names:
        for l in rows[n]:
            if l not in libs: libs.append(l)
    print(f"### {g}\n")
    print("Median time per operation (speed-up vs `std` in parentheses).\n")
    print("| Scenario | " + " | ".join(libs) + " |")
    print("|---|" + "---:|" * len(libs))
    for n in names:
        base = med(rows[n][libs[0]], 0) if libs[0] in rows[n] else None
        cells = []
        for l in libs:
            if l not in rows[n]: cells.append("–"); continue
            ns = med(rows[n][l], 0)
            c = fmt_ns(ns)
            if base and l != libs[0]: c += f" ({base/ns:.2f}×)"
            cells.append(c)
        print(f"| {n.split('/',1)[1]} | " + " | ".join(cells) + " |")
    print("\nThroughput in MB/s.\n")
    print("| Scenario | " + " | ".join(libs) + " |")
    print("|---|" + "---:|" * len(libs))
    for n in names:
        print(f"| {n.split('/',1)[1]} | " + " | ".join(f"{med(rows[n][l],1):.0f}" if l in rows[n] else "–" for l in libs) + " |")
    print("\nAllocated bytes / allocations per operation.\n")
    print("| Scenario | " + " | ".join(libs) + " |")
    print("|---|" + "---:|" * len(libs))
    for n in names:
        print(f"| {n.split('/',1)[1]} | " + " | ".join(f"{med(rows[n][l],2):.0f} / {med(rows[n][l],3):.0f}" if l in rows[n] else "–" for l in libs) + " |")
    print()
