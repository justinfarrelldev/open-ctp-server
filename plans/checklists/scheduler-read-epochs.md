# Scheduler read epochs

- [x] Review third-round profile (44.00 inclusive CPU seconds in scheduler lanes) and rev97–101 stack inventory. Identical durable bytes alone do not prove an uninterrupted read.
- [ ] Count full scans on current base and optimized build using the same PG16 replay. Compare bodies and final hash.
- [ ] Remove repeated validations within mechanical engine reads. Preserve independent admissions after borrowed calls, context polls, writes, codec copies and Prepare→Apply.
- [ ] Exercise negative controls and review call sites.
