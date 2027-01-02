## 1. Implementation

- [x] 1.1 One objective matcher, `(?i)^(MAX|MIN)\s*=`, used by the strict and the lenient readers
- [x] 1.2 Refuse a second objective in `ParseLingo` and `ParseLingoFile`
- [x] 1.3 Refuse a stray `*` in the strict readers
- [x] 1.4 Tests: the issue's reproduction in several spellings, a variable that only starts with MAX or MIN, and a second objective
- [x] 1.5 `Docs/lpgen.md`, the README rows for `lp`, the capacity-planning tutorial on `lp.Solve`, and both changelogs
