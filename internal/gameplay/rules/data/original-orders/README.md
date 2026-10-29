# Original CTP2 execution-order schema

`order.cdb` is an exact copy of supplied read-only `ctp2/ctp2_source_code/ctp2_code/gs/newdb/order.cdb` (SHA256 `f47645841795046fb7ddca2a2d5e6093ad7efd05e92682e754b2f0b9008573db`). It is schema source, not newly authored C++ implementation, game-data values or authenticity certification. Preserve the original source-release licensing context.

The Go-only parser embeds this separately from the six AI schemas, preserving existing original-AI catalog schema digests/hashes. Tests always pin its literal digest and compare with local source when available. `.gitattributes` preserves exact source CRLF/whitespace bytes. No C++ compiler/new executable oracle is used.

Strict admission covers execution coefficients, optional range, target/unit pretest flags and source presence/defaults. UI fields are preserved/typed; external icon/localization authenticity and resource closure are not claimed. Bundled post-retail Orders.txt has unsupported UnitPretest_CanUpgrade and must not be silently treated as original policy. Original execution-order import is explicit, not a migration of legacy rule pins/importers.
