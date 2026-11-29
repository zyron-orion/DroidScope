# Bundled fonts

`Vazirmatn-Variable.woff2` is the variable build of **Vazirmatn 33.0.3**, used for
the Persian interface. It ships every weight from 100 to 900 in one file.

- Source: https://github.com/rastikerdar/vazirmatn
- Licence: SIL Open Font License 1.1 — see `OFL.txt`

The file is committed rather than pulled from npm so the build needs no network
access, which matches how the rest of the application behaves.

This is the plain build, not the `FD` (Farsi-digits) variant: the interface shows
numbers in Latin digits in both languages, so the font must not remap them.
