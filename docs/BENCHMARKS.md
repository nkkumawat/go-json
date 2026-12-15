# Benchmark and profiling report

All numbers in this file were measured; nothing is estimated. Raw data is in
`benchmarks/results/`.

## Environment

| | |
|---|---|
| Machine | Apple M3 Pro, 11 cores, macOS (darwin/arm64) |
| Go | go1.26.5 |
| Libraries | encoding/json (std), fastjson (this repo), bytedance/sonic v1.16.0, goccy/go-json v0.12.0, json-iterator/go v1.1.12, segmentio/encoding v0.5.4 |
| Method | `go test -bench . -benchtime=200ms`, 10 complete passes over the whole suite (so background noise is spread evenly over the libraries instead of hitting one of them), 10 samples per benchmark |
| Statistics | Tables below show medians (`benchmarks/summarize.py`). `benchmarks/results/benchstat.txt` has the benchstat view with confidence intervals and p-values; every fastjson-vs-std difference quoted here is significant at p=0.000, n=10 |
| Noise | Median inter-quartile spread 3.4% of the median; worst benchmark 16%. An earlier sequential run (`bench_run1_sequential.txt`) was discarded as a headline source because a third of its benchmarks varied by more than 25% between samples |

Limits of these results:

- **One machine, one architecture.** No amd64 hardware was available.
  sonic is designed around an amd64 JIT and AVX2; its arm64 numbers here
  must not be read as its amd64 performance.
- A laptop, not an isolated benchmark host. Differences below roughly 5%
  should be treated as ties.
- CPU usage was not measured separately; for these single-threaded,
  CPU-bound benchmarks ns/op is the CPU cost. GC cost is included in ns/op
  and is visible in the profiles.
- Code generation (easyjson) and `GOEXPERIMENT=jsonv2` were not benchmarked.

Configurations: `fastjson`, `sonic-std`, `goccy`, `jsoniter` and `segmentio`
run with encoding/json semantics (sorted map keys, HTML escaping).
`fastjson-fast` is `fastjson.Fast` for encoding (unsorted keys, no HTML
escaping) and `Options{ZeroCopy: true}` for decoding; `sonic-default` is
sonic's relaxed default configuration. Compare like with like.

## Headline results

Geometric mean over the 11 scenarios, relative to encoding/json (benchstat):

| | Marshal time | Unmarshal time | Marshal allocs/op | Unmarshal allocs/op |
|---|---:|---:|---:|---:|
| fastjson | -50.9% (2.04x faster) | -78.5% (4.65x faster) | -95.9% | -29.4% |
| fastjson-fast | -58.7% (2.42x) | -81.8% (5.49x) | -95.9% | -79.3% |
| goccy/go-json | -58.3% (2.40x) | -80.7% (5.19x) | -95.9% | -25.6% |
| sonic (std-compatible config) | +37.3% (slower) | -71.1% (3.46x) | -52.9% | -24.1% |
| sonic (default config) | +10.5% (slower) | -80.6% (5.16x) | -55.7% | -80.8% |

What the data says, plainly:

1. **fastjson vs encoding/json**: about 2x faster encoding and 4.2x-6.9x
   faster decoding of typed structs, 2.6x-3x faster for dynamic
   (`map[string]any`) documents, with one allocation per `Marshal` call and
   none with `AppendMarshal`/`Encoder`.
2. **fastjson vs goccy/go-json**: goccy is faster on typed data. Per
   scenario fastjson takes 1.10x-1.35x goccy's time for encoding (geomean
   1.18x) and 1.10x-1.37x for decoding typed data (geomean over all
   scenarios 1.12x). fastjson is ahead by about 5% on dynamic documents in
   both directions and by 12% when decoding `map[string]string`; concurrent
   encoding is a tie. So the goal "fastest library" is **not** met on this
   machine; "much faster than encoding/json while matching its behaviour"
   is.
3. **sonic on arm64**: slower than encoding/json for encoding, strong for
   decoding in its default (zero-copy, lazy) configuration, where it wins
   the dynamic, string-heavy and numeric decode scenarios.
4. **Largest remaining gaps for fastjson**: number-heavy payloads (encode
   1.33x, decode 1.37x goccy's time) and long strings (1.3x).

## Recommendation

- Replacing `encoding/json` in existing services where identical output and
  error behaviour matter: fastjson is a reasonable choice. Its equivalence
  with the standard library is enforced by differential and fuzz tests in
  this repository; no such verification was done here for the other
  libraries, so their compatibility is not asserted either way.
- If raw throughput on typed structs is the only criterion, goccy/go-json
  measured 10-35% faster here and is the better pick today.
- On amd64 fleets, benchmark sonic on the real hardware before deciding;
  the suite in `benchmarks/` runs unchanged there.
- For a hot path that only needs a few fields, `fastjson.Get` (or sonic's
  `Get`, which was 3.8x faster than ours here) avoids decoding altogether.

## Scenario key

| Scenario | Payload |
|---|---|
| Small_300B | Flat user object, 14 fields |
| Medium_5KB | Order with nested customer, 14 items, maps, timestamps |
| Large_700KB | Page of 150 orders |
| DeepNested | Linked tree, 64 levels |
| LargeArray | Array of 3000 small objects (~0.5 MB) |
| WideStruct | Struct with 50 fields |
| DynamicMap_5KB / DynamicAny_700KB | The medium / large document as `map[string]any` / `any` |
| StringMap | `map[string]string` with 200 dynamic keys |
| StringHeavy | Articles with long text, some escapes and non-ASCII (~62 KB) |
| NumericHeavy | Integer and float arrays, 2000 elements each (~120 KB) |

## Detailed results

### Marshal

Median time per operation (speed-up vs `std` in parentheses).

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Small_300B | 381 ns | 210 ns (1.82×) | 204 ns (1.87×) | 808 ns (0.47×) | 619 ns (0.62×) | 159 ns (2.40×) | 551 ns (0.69×) | 222 ns (1.72×) |
| Medium_5KB | 6.86 µs | 3.34 µs (2.05×) | 3.28 µs (2.09×) | 11.10 µs (0.62×) | 9.62 µs (0.71×) | 3.04 µs (2.26×) | 10.31 µs (0.67×) | 4.56 µs (1.50×) |
| Large_700KB | 1.05 ms | 530.90 µs (1.98×) | 523.07 µs (2.01×) | 1.61 ms (0.65×) | 1.41 ms (0.74×) | 467.46 µs (2.24×) | 1.56 ms (0.67×) | 693.81 µs (1.51×) |
| DeepNested | 15.26 µs | 8.02 µs (1.90×) | 8.04 µs (1.90×) | 25.86 µs (0.59×) | 23.44 µs (0.65×) | 6.13 µs (2.49×) | 15.63 µs (0.98×) | 8.06 µs (1.89×) |
| LargeArray | 1.02 ms | 526.33 µs (1.93×) | 520.09 µs (1.96×) | 1.88 ms (0.54×) | 1.64 ms (0.62×) | 388.70 µs (2.62×) | 1.54 ms (0.66×) | 578.98 µs (1.76×) |
| WideStruct | 1.30 µs | 697 ns (1.87×) | 697 ns (1.87×) | 2.30 µs (0.57×) | 1.89 µs (0.69×) | 575 ns (2.27×) | 1.89 µs (0.69×) | 872 ns (1.49×) |
| DynamicMap_5KB | 21.70 µs | 7.11 µs (3.05×) | 5.35 µs (4.05×) | 23.05 µs (0.94×) | 20.93 µs (1.04×) | 7.36 µs (2.95×) | 26.90 µs (0.81×) | 11.24 µs (1.93×) |
| DynamicAny_700KB | 3.32 ms | 1.14 ms (2.91×) | 868.56 µs (3.82×) | 3.46 ms (0.96×) | 3.20 ms (1.04×) | 1.19 ms (2.78×) | 4.15 ms (0.80×) | 1.75 ms (1.90×) |
| StringMap | 28.48 µs | 14.75 µs (1.93×) | 4.96 µs (5.74×) | 25.47 µs (1.12×) | 16.69 µs (1.71×) | 13.84 µs (2.06×) | 33.56 µs (0.85×) | 19.32 µs (1.47×) |
| StringHeavy | 46.60 µs | 20.10 µs (2.32×) | 16.50 µs (2.82×) | 45.41 µs (1.03×) | 22.66 µs (2.06×) | 15.29 µs (3.05×) | 108.76 µs (0.43×) | 34.13 µs (1.37×) |
| NumericHeavy | 309.75 µs | 250.64 µs (1.24×) | 250.54 µs (1.24×) | 359.87 µs (0.86×) | 320.41 µs (0.97×) | 187.77 µs (1.65×) | 259.65 µs (1.19×) | 252.72 µs (1.23×) |

Throughput in MB/s.

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Small_300B | 709 | 1287 | 1323 | 334 | 436 | 1699 | 490 | 1219 |
| Medium_5KB | 502 | 1030 | 1050 | 310 | 358 | 1133 | 334 | 755 |
| Large_700KB | 495 | 978 | 993 | 322 | 368 | 1111 | 333 | 749 |
| DeepNested | 459 | 872 | 870 | 271 | 298 | 1141 | 448 | 868 |
| LargeArray | 814 | 1576 | 1594 | 442 | 505 | 2133 | 538 | 1432 |
| WideStruct | 723 | 1353 | 1354 | 410 | 499 | 1640 | 499 | 1082 |
| DynamicMap_5KB | 159 | 485 | 643 | 149 | 165 | 468 | 128 | 306 |
| DynamicAny_700KB | 156 | 456 | 598 | 150 | 163 | 435 | 125 | 297 |
| StringMap | 249 | 481 | 1429 | 278 | 425 | 512 | 211 | 367 |
| StringHeavy | 1320 | 3061 | 3728 | 1355 | 2715 | 4023 | 566 | 1802 |
| NumericHeavy | 397 | 491 | 491 | 342 | 384 | 655 | 474 | 487 |

Allocated bytes / allocations per operation.

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Small_300B | 288 / 1 | 288 / 1 | 288 / 1 | 312 / 2 | 307 / 2 | 288 / 1 | 296 / 2 | 288 / 1 |
| Medium_5KB | 4643 / 39 | 3457 / 1 | 3457 / 1 | 4190 / 10 | 4221 / 10 | 3457 / 1 | 9452 / 99 | 3698 / 16 |
| Large_700KB | 702288 / 5701 | 524429 / 1 | 524429 / 1 | 692326 / 1204 | 633718 / 1203 | 524417 / 1 | 2110158 / 14562 | 560656 / 2251 |
| DeepNested | 8194 / 1 | 8194 / 1 | 8194 / 1 | 8288 / 2 | 8226 / 2 | 8194 / 1 | 8202 / 2 | 8194 / 1 |
| LargeArray | 835757 / 1 | 835762 / 1 | 835761 / 1 | 1293063 / 4 | 848268 / 2 | 835760 / 1 | 835771 / 2 | 835757 / 1 |
| WideStruct | 1024 / 1 | 1024 / 1 | 1024 / 1 | 1058 / 2 | 1047 / 2 | 1024 / 1 | 1032 / 2 | 1024 / 1 |
| DynamicMap_5KB | 16052 / 370 | 3456 / 1 | 3456 / 1 | 5894 / 27 | 5877 / 27 | 3456 / 1 | 27951 / 394 | 3458 / 1 |
| DynamicAny_700KB | 2414105 / 55362 | 524419 / 1 | 524416 / 1 | 910652 / 3755 | 885155 / 3754 | 524417 / 1 | 4424032 / 58981 | 524695 / 2 |
| StringMap | 22790 / 402 | 8194 / 1 | 8194 / 1 | 8374 / 3 | 8345 / 3 | 8194 / 1 | 35900 / 215 | 11400 / 201 |
| StringHeavy | 65553 / 1 | 65562 / 1 | 65549 / 1 | 67922 / 2 | 65966 / 2 | 65549 / 1 | 65561 / 2 | 65552 / 1 |
| NumericHeavy | 131106 / 1 | 131105 / 1 | 131105 / 1 | 135106 / 2 | 131154 / 2 | 131105 / 1 | 131114 / 2 | 131104 / 1 |

### Unmarshal

Median time per operation (speed-up vs `std` in parentheses).

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Small_300B | 2.37 µs | 386 ns (6.15×) | 318 ns (7.46×) | 795 ns (2.98×) | 595 ns (3.98×) | 327 ns (7.25×) | 812 ns (2.92×) | 486 ns (4.88×) |
| Medium_5KB | 31.68 µs | 6.22 µs (5.09×) | 5.10 µs (6.21×) | 9.23 µs (3.43×) | 6.95 µs (4.56×) | 5.68 µs (5.58×) | 9.85 µs (3.22×) | 11.32 µs (2.80×) |
| Large_700KB | 4.68 ms | 962.36 µs (4.86×) | 797.34 µs (5.87×) | 1.34 ms (3.49×) | 1.00 ms (4.66×) | 871.95 µs (5.37×) | 1.49 ms (3.13×) | 1.76 ms (2.66×) |
| DeepNested | 77.09 µs | 18.28 µs (4.22×) | 15.35 µs (5.02×) | 26.65 µs (2.89×) | 21.51 µs (3.58×) | 15.43 µs (5.00×) | 23.47 µs (3.29×) | 21.89 µs (3.52×) |
| LargeArray | 6.59 ms | 1.20 ms (5.48×) | 1.00 ms (6.58×) | 1.97 ms (3.35×) | 1.48 ms (4.46×) | 976.75 µs (6.75×) | 2.49 ms (2.65×) | 1.51 ms (4.38×) |
| WideStruct | 7.88 µs | 1.14 µs (6.91×) | 1.05 µs (7.48×) | 2.14 µs (3.68×) | 1.68 µs (4.70×) | 1.01 µs (7.80×) | 3.32 µs (2.37×) | 1.73 µs (4.55×) |
| DynamicMap_5KB | 31.34 µs | 11.83 µs (2.65×) | 10.21 µs (3.07×) | 14.01 µs (2.24×) | 8.41 µs (3.73×) | 12.49 µs (2.51×) | 21.93 µs (1.43×) | 24.50 µs (1.28×) |
| DynamicAny_700KB | 4.48 ms | 1.76 ms (2.55×) | 1.53 ms (2.92×) | 2.08 ms (2.16×) | 1.12 ms (4.01×) | 1.84 ms (2.43×) | 3.25 ms (1.38×) | 5.12 ms (0.88×) |
| StringMap | 52.09 µs | 13.88 µs (3.75×) | 9.71 µs (5.37×) | 13.46 µs (3.87×) | 7.35 µs (7.09×) | 15.73 µs (3.31×) | 22.55 µs (2.31×) | 13.03 µs (4.00×) |
| StringHeavy | 266.57 µs | 37.06 µs (7.19×) | 31.60 µs (8.44×) | 46.39 µs (5.75×) | 20.79 µs (12.82×) | 28.61 µs (9.32×) | 93.70 µs (2.84×) | 91.38 µs (2.92×) |
| NumericHeavy | 1.06 ms | 213.97 µs (4.98×) | 214.27 µs (4.97×) | 169.50 µs (6.28×) | 134.18 µs (7.94×) | 155.62 µs (6.84×) | 536.56 µs (1.98×) | 317.82 µs (3.35×) |

Throughput in MB/s.

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Small_300B | 114 | 700 | 850 | 340 | 453 | 826 | 332 | 555 |
| Medium_5KB | 109 | 554 | 675 | 373 | 496 | 607 | 350 | 304 |
| Large_700KB | 111 | 540 | 651 | 387 | 517 | 596 | 348 | 295 |
| DeepNested | 91 | 383 | 456 | 262 | 325 | 453 | 298 | 320 |
| LargeArray | 126 | 690 | 828 | 422 | 561 | 849 | 333 | 551 |
| WideStruct | 120 | 828 | 896 | 440 | 562 | 933 | 284 | 544 |
| DynamicMap_5KB | 110 | 291 | 337 | 246 | 410 | 276 | 157 | 141 |
| DynamicAny_700KB | 116 | 296 | 339 | 250 | 465 | 282 | 160 | 101 |
| StringMap | 136 | 511 | 731 | 527 | 965 | 451 | 314 | 544 |
| StringHeavy | 231 | 1660 | 1946 | 1326 | 2959 | 2150 | 656 | 673 |
| NumericHeavy | 116 | 575 | 574 | 726 | 917 | 791 | 229 | 387 |

Allocated bytes / allocations per operation.

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Small_300B | 608 / 17 | 320 / 10 | 224 / 2 | 808 / 14 | 733 / 6 | 320 / 10 | 480 / 25 | 416 / 10 |
| Medium_5KB | 9223 / 191 | 8411 / 148 | 6986 / 41 | 10669 / 162 | 9338 / 55 | 8320 / 142 | 9403 / 223 | 38344 / 154 |
| Large_700KB | 1492684 / 27321 | 1425652 / 22061 | 1211570 / 6011 | 1534992 / 23707 | 1327036 / 7657 | 1419162 / 21163 | 1570028 / 33464 | 5816754 / 22957 |
| DeepNested | 19752 / 529 | 15876 / 448 | 14340 / 256 | 25726 / 515 | 24084 / 323 | 15877 / 448 | 15364 / 512 | 18944 / 448 |
| LargeArray | 2527178 / 33022 | 2383409 / 27016 | 2095341 / 3016 | 4682586 / 30007 | 4394584 / 6007 | 2194827 / 27013 | 2994624 / 72017 | 2418074 / 27011 |
| WideStruct | 1240 / 29 | 936 / 20 | 760 / 6 | 2280 / 24 | 2153 / 10 | 936 / 20 | 1432 / 74 | 1015 / 19 |
| DynamicMap_5KB | 20856 / 634 | 15805 / 369 | 14372 / 264 | 21292 / 533 | 19252 / 73 | 17037 / 530 | 24023 / 805 | 24680 / 537 |
| DynamicAny_700KB | 3068020 / 91663 | 2372864 / 55163 | 2157252 / 39411 | 3090636 / 79319 | 2702522 / 9463 | 2557050 / 79316 | 3578180 / 118333 | 3283925 / 80820 |
| StringMap | 30248 / 617 | 26904 / 415 | 18901 / 15 | 27638 / 408 | 19731 / 8 | 26896 / 414 | 33297 / 815 | 22464 / 407 |
| StringHeavy | 96944 / 505 | 74638 / 366 | 31745 / 96 | 140293 / 406 | 98458 / 136 | 74668 / 366 | 127405 / 628 | 88088 / 424 |
| NumericHeavy | 234456 / 199 | 233618 / 143 | 233618 / 143 | 210700 / 56 | 209458 / 56 | 184375 / 135 | 360048 / 5955 | 171152 / 88 |

### Valid

Median time per operation (speed-up vs `std` in parentheses).

| Scenario | std | fastjson | sonic-std | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|
| Small_300B | 666 ns | 150 ns (4.45×) | 278 ns (2.39×) | 129 ns (5.15×) | 444 ns (1.50×) | 187 ns (3.57×) |
| Medium_5KB | 8.66 µs | 2.11 µs (4.10×) | 3.29 µs (2.63×) | 1.79 µs (4.84×) | 6.37 µs (1.36×) | 3.09 µs (2.80×) |
| Large_700KB | 1.29 ms | 331.28 µs (3.90×) | 492.76 µs (2.62×) | 280.56 µs (4.61×) | 949.59 µs (1.36×) | 492.80 µs (2.62×) |
| StringHeavy | 122.17 µs | 11.15 µs (10.95×) | 6.97 µs (17.53×) | 11.65 µs (10.48×) | 88.98 µs (1.37×) | 22.91 µs (5.33×) |
| NumericHeavy | 271.82 µs | 103.45 µs (2.63×) | 121.48 µs (2.24×) | 95.68 µs (2.84×) | 324.16 µs (0.84×) | 131.59 µs (2.07×) |

Throughput in MB/s.

| Scenario | std | fastjson | sonic-std | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|
| Small_300B | 405 | 1807 | 970 | 2088 | 608 | 1448 |
| Medium_5KB | 398 | 1629 | 1046 | 1924 | 541 | 1115 |
| Large_700KB | 402 | 1568 | 1054 | 1851 | 547 | 1054 |
| StringHeavy | 504 | 5515 | 8828 | 5279 | 691 | 2685 |
| NumericHeavy | 453 | 1190 | 1013 | 1286 | 380 | 935 |

Allocated bytes / allocations per operation.

| Scenario | std | fastjson | sonic-std | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|
| Small_300B | 0 / 0 | 0 / 0 | 0 / 0 | 0 / 0 | 112 / 13 | 0 / 0 |
| Medium_5KB | 0 / 0 | 0 / 0 | 0 / 0 | 0 / 0 | 1504 / 175 | 0 / 0 |
| Large_700KB | 9 / 0 | 0 / 0 | 86 / 0 | 624 / 0 | 225800 / 26257 | 0 / 0 |
| StringHeavy | 0 / 0 | 0 / 0 | 1 / 0 | 3 / 0 | 69147 / 431 | 0 / 0 |
| NumericHeavy | 1 / 0 | 0 / 0 | 21 / 0 | 26 / 0 | 30602 / 1916 | 0 / 0 |

### ParallelMarshal

Median time per operation (speed-up vs `std` in parentheses).

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Medium_5KB | 1.52 µs | 746 ns (2.04×) | 731 ns (2.09×) | 2.02 µs (0.75×) | 1.71 µs (0.89×) | 746 ns (2.05×) | 2.66 µs (0.57×) | 1.05 µs (1.46×) |

Throughput in MB/s.

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Medium_5KB | 2259 | 4618 | 4711 | 1705 | 2019 | 4619 | 1294 | 3294 |

Allocated bytes / allocations per operation.

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Medium_5KB | 4641 / 39 | 3456 / 1 | 3456 / 1 | 4258 / 10 | 4249 / 10 | 3456 / 1 | 9460 / 99 | 3697 / 16 |

### ParallelUnmarshal

Median time per operation (speed-up vs `std` in parentheses).

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Medium_5KB | 6.38 µs | 2.01 µs (3.18×) | 1.68 µs (3.80×) | 1.92 µs (3.32×) | 1.47 µs (4.34×) | 1.92 µs (3.33×) | 2.63 µs (2.43×) | 6.45 µs (0.99×) |

Throughput in MB/s.

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Medium_5KB | 540 | 1714 | 2052 | 1791 | 2340 | 1798 | 1310 | 534 |

Allocated bytes / allocations per operation.

| Scenario | std | fastjson | fastjson-fast | sonic-std | sonic-default | goccy | jsoniter | segmentio |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Medium_5KB | 9223 / 191 | 8413 / 148 | 6989 / 41 | 10868 / 162 | 9384 / 55 | 8322 / 142 | 9402 / 223 | 38345 / 154 |

### AppendMarshal

Median time per operation (speed-up vs `std` in parentheses).

| Scenario | std-Marshal | fastjson-AppendMarshal |
|---|---:|---:|
| Medium_5KB | 7.07 µs | 3.12 µs (2.26×) |

Throughput in MB/s.

| Scenario | std-Marshal | fastjson-AppendMarshal |
|---|---:|---:|
| Medium_5KB | 487 | 1102 |

Allocated bytes / allocations per operation.

| Scenario | std-Marshal | fastjson-AppendMarshal |
|---|---:|---:|
| Medium_5KB | 4642 / 39 | 0 / 0 |

### Encoder

Median time per operation (speed-up vs `std` in parentheses).

| Scenario | std | fastjson |
|---|---:|---:|
| Medium_5KB | 6.63 µs | 3.17 µs (2.09×) |

Throughput in MB/s.

| Scenario | std | fastjson |
|---|---:|---:|
| Medium_5KB | 519 | 1087 |

Allocated bytes / allocations per operation.

| Scenario | std | fastjson |
|---|---:|---:|
| Medium_5KB | 1185 / 38 | 0 / 0 |

### Decoder

Median time per operation (speed-up vs `std` in parentheses).

| Scenario | std | fastjson |
|---|---:|---:|
| NDJSON_200xSmall | 444.69 µs | 127.15 µs (3.50×) |

Throughput in MB/s.

| Scenario | std | fastjson |
|---|---:|---:|
| NDJSON_200xSmall | 123 | 429 |

Allocated bytes / allocations per operation.

| Scenario | std | fastjson |
|---|---:|---:|
| NDJSON_200xSmall | 76288 / 2411 | 68392 / 2003 |

### Get

Median time per operation (speed-up vs `std` in parentheses).

| Scenario | std-Unmarshal | fastjson-Get | sonic-Get | jsoniter-Get |
|---|---:|---:|---:|---:|
| Medium_5KB | 17.25 µs | 1.93 µs (8.94×) | 505 ns (34.16×) | 6.15 µs (2.81×) |

Throughput in MB/s.

| Scenario | std-Unmarshal | fastjson-Get | sonic-Get | jsoniter-Get |
|---|---:|---:|---:|---:|
| Medium_5KB | 200 | 1784 | 6821 | 560 |

Allocated bytes / allocations per operation.

| Scenario | std-Unmarshal | fastjson-Get | sonic-Get | jsoniter-Get |
|---|---:|---:|---:|---:|
| Medium_5KB | 416 / 12 | 0 / 0 | 24 / 1 | 1656 / 180 |


## Buffer strategy (pooling vs allocation)

`go test -run '^$' -bench BufferStrategy .` in the root module, medians of 5
(`benchmarks/results/buffer_strategy.txt`).

| Strategy | 300 B | 5 KB | 100 KB |
|---|---:|---:|---:|
| Pooled buffer + exact-size copy (what `Marshal` does) | 310 ns, 1 alloc | 12.5 µs, 1 alloc | 191 µs, 1 alloc |
| Fresh buffer grown by append | 527 ns, 6 allocs | 19.5 µs, 13 allocs | 285 µs, 24 allocs |
| Fresh buffer, 1 KB initial capacity | 490 ns, 2 allocs | 13.8 µs, 7 allocs | 291 µs, 18 allocs |
| Fresh buffer, exact capacity known in advance (upper bound for size hints) | 366 ns, 2 allocs | 11.7 µs, 2 allocs | 199 µs, 2 allocs |
| Caller-owned buffer (`AppendMarshal`) | 216 ns, 0 allocs | 6.4 µs, 0 allocs | (noisy sample) |

Pooling plus one copy is 35-40% faster than growing a fresh buffer and
within noise of a perfect size hint, without needing one. This run was taken
separately from the main suite and is noisier; the 100 KB caller-buffer
sample was slower than the pooled one, which is not plausible and is
reported as noise rather than hidden.

## Profiling

Text profiles are in `docs/profiles/` (pprof `-top`).

Encoding the medium document without allocation (`cpu_encode_medium.txt`):

```
      flat  flat%   sum%        cum   cum%
     0.57s 19.13% 19.13%      2.75s 92.28%  github.com/nkkumawat/go-json.(*structEncoder).encode
     0.35s 11.74% 30.87%      0.51s 17.11%  github.com/nkkumawat/go-json.appendShortDecimal
     0.24s  8.05% 38.93%      0.69s 23.15%  github.com/nkkumawat/go-json.appendStringBytes
     0.23s  7.72% 46.64%      0.32s 10.74%  github.com/nkkumawat/go-json.firstSpecial
     0.21s  7.05% 53.69%      0.21s  7.05%  runtime.memmove
     0.19s  6.38% 60.07%      0.19s  6.38%  github.com/nkkumawat/go-json.appendUint
     0.15s  5.03% 65.10%      0.15s  5.03%  runtime.pthread_cond_signal
     0.13s  4.36% 69.46%      0.17s  5.70%  internal/runtime/maps.(*Iter).Next
     0.11s  3.69% 73.15%      0.47s 15.77%  github.com/nkkumawat/go-json..mapEncoder.mapStrEncoder[go.shape.string].func8
     0.10s  3.36% 76.51%      0.71s 23.83%  github.com/nkkumawat/go-json.appendFloat
     0.08s  2.68% 79.19%      0.09s  3.02%  github.com/nkkumawat/go-json.escMaskHTML (inline)
     0.06s  2.01% 81.21%      2.07s 69.46%  github.com/nkkumawat/go-json.(*encBuilder).sliceEncoder.func2
```

Time is spread over the struct loop, float formatting, string scanning and
copying. Before optimisation `strconv` float formatting was 21% of this
profile and sorted-map lookups 17%; the short-decimal fast path and
stack-sorted small maps were added in response.

Decoding the medium document (`cpu_decode_medium.txt`):

```
      flat  flat%   sum%        cum   cum%
     1.11s 22.02% 22.02%      1.11s 22.02%  runtime.kevent
     0.55s 10.91% 32.94%      0.55s 10.91%  runtime.madvise
     0.50s  9.92% 42.86%      0.50s  9.92%  runtime.pthread_cond_wait
     0.38s  7.54% 50.40%      0.38s  7.54%  runtime.pthread_kill
     0.31s  6.15% 56.55%      0.34s  6.75%  github.com/nkkumawat/go-json.(*decodeState).scanString
     0.22s  4.37% 60.91%      0.22s  4.37%  runtime.usleep
     0.18s  3.57% 64.48%      0.22s  4.37%  runtime.tryDeferToSpanScan
     0.16s  3.17% 67.66%      0.16s  3.17%  runtime.pthread_cond_signal
     0.15s  2.98% 70.63%      0.31s  6.15%  runtime.scanObjectsSmall
     0.11s  2.18% 72.82%      1.34s 26.59%  github.com/nkkumawat/go-json.(*structDecoder).decode
     0.10s  1.98% 74.80%      0.13s  2.58%  runtime.mallocgcTiny
     0.06s  1.19% 75.99%      0.06s  1.19%  github.com/nkkumawat/go-json.(*decodeState).readFloat
     0.06s  1.19% 77.18%      0.06s  1.19%  runtime.memequal
     0.06s  1.19% 78.37%      0.06s  1.19%  runtime.memmove
```

More than half of the samples are in the Go runtime (allocation, GC and its
worker scheduling), not in parsing. That is why hand-written SIMD scanning
was not pursued: the scanner (`scanString`, `skipWS`) is under 10% of the
profile.

Allocated bytes while decoding the medium document
(`mem_decode_medium.txt`):

```
Showing top 15 nodes out of 61
      flat  flat%   sum%        cum   cum%
42626.25kB 44.99% 44.99% 42626.25kB 44.99%  reflect.growslice
20839.50kB 21.99% 66.98% 23365.59kB 24.66%  github.com/nkkumawat/go-json.mapStrDecoder[go.shape.string].func1
15077.80kB 15.91% 82.89% 15078.27kB 15.91%  github.com/nkkumawat/go-json.(*decodeState).readString
```

Slice growth (`reflect.growslice`) accounts for 45% of allocated bytes:
slices are grown geometrically because the element count is not known in
advance. This is the most promising remaining optimisation (for example
counting elements ahead for large-element slices); it was not implemented.

## Optimisations made on the evidence above

| Change | Evidence | Effect (noisy single runs, same session) |
|---|---|---|
| Short-decimal float formatting | `strconv` = 21% of encode profile | Medium encode about 5.4 µs to 4.7 µs |
| Small maps sorted on the stack while iterating | map iteration + lookup = 17% | included above |
| Clean-string fast path, cheaper SWAR masks, 16-byte loop | string encoding = 23% | StringHeavy encode about 33 µs to 30 µs |
| Digits written in place (`appendUint`) | `strconv` copies via a temporary buffer | small; within noise |
| Inline opcode dispatch for numeric slices, flattened integer parser, float32 fast path | NumericHeavy decode 372 µs vs goccy 206 µs | about 372 µs to 280 µs |
| Whitespace fast paths in struct/array loops | `skipWS` = 3% flat | small; within noise |

These before/after figures come from individual runs during development and
carry the same noise caveat; only the final tables above were measured with
repeated interleaved passes.

## Reproducing

```bash
cd benchmarks
go test -c -o /tmp/bench.test .
for i in $(seq 10); do /tmp/bench.test -test.run '^$' -test.bench . -test.benchtime=200ms; done | tee results/bench.txt
go run golang.org/x/perf/cmd/benchstat@latest -col /lib -table .name results/bench.txt
python3 summarize.py results/bench.txt
```
