# Dependency-neutral original goal policy compiler

- [x] RED shared compiler and source force-policy API tests without engine/projection dependency.
- [x] Extract the same static Goal/Order compiler into goalpolicy with exact owned OrderPin bindings; no duplicate compiler.
- [x] Extract original optional strength/garrison policy; preserve source flags, coefficients, validation and missing-data semantics.
- [x] Preserve AI public API/local methods and owned snapshots via adapters; replace private compiler-field accesses with existing semantic getters.
- [x] GREEN existing goal/force/owned-order/settlement and complete configured AI normal/race tests; source review and vet.
- [x] Isolated candidate/freeze/source test audit, unchanged normal pre-commit hook and scoped atomic publication while preserving unrelated staged work.
