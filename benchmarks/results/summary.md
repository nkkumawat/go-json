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

