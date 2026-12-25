PERFCHECK: code-alignment hypothesis test (SourceResult)
instruction streams base vs cand IDENTICAL (250 lines normalized objdump diff empty except TEXT header path)
addresses: base SourceResult 0x5e0460 (mod4096=1120) cand 0x5dff20 (mod4096=3872); both mod64=32 mod32=0; New also shifted (0x5df0e0 vs 0x5deae0)
same-binary A/A (base vs aa copy-built): medians 49.8 vs 50.8 (+1.04ns/+2.1%) — identical source+bytes copies differ, so ~1ns is within binary-instance variance
field-layout variants A/B/C/D/P3/P4 on real+base trees: all +1.3~2.4% (none recovered base) — layout is not the lever
CONCLUSION: +1.1ns (~2%) on a 50ns map+mutex function with byte-identical machine code and zero added ops is code-placement (I-cache/set) variance between distinct binaries, magnified by 1s-bench sample size. Fix by alignment padding would be tuning to this host/seed = fragile and not a code property.
