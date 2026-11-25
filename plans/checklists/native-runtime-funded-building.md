# Funded ordinary building on the opt-in native retail pin

- [x] Reproduce generated native AI city stalling at `BuildFront` on a funded Granary; confirm the immutable pin did not contain the building feat source.
- [x] Pin the parsed source building feat IDs and byte hash from `feat.txt`; preserve existing pins and fail closed for builds whose feat writes are not joined.
- [x] Verify the source sequence against `bldque.cpp` and `CityEvent.cpp`: `BuildFront`, `CreateBuilding`, and `ZeroProduction`.
- [x] Basic RED/GREEN pin assertion against the selected installation. Disposable TEMP PostgreSQL only: modified copied retail rules to make the Granary cost 1, then drove actual startup and turns. A restart at year 3/revision 24 completed at revision 25: `BuildFront/281`, `CreateBuilding/282`, `ZeroProduction/283`, Grant of Granary, zero stock, and the legitimate Shrine successor. The committed ordinary body was `move-unit`; it did not create the building itself.
- [ ] Building feat writes, paid production, affected Gaia/wonder branches and full governor completion remain separate.
