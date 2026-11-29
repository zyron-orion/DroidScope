DroidScope 0.2.0 — local Windows performance analysis

A Windows performance-analysis platform that explains what your machine is
doing and why. Everything runs on the device: no cloud, no account, no
tracking.

## Downloads

| File | What it is |
| --- | --- |
| `DroidScope-0.2.0-Windows10-11-x64-Portable.exe` | Standalone. Run it, nothing to install |
| `DroidScope-0.2.0-Windows10-11-x64-Setup.exe` | Per-user installer, no administrator prompt |
| `SHA256SUMS.txt` | Checksums for both files |

**Supported:** Windows 10 (1809 or newer) and Windows 11, 64-bit. One binary
covers both releases.

**Requires:** the Microsoft Edge WebView2 runtime, which ships with Windows 11
and with current Windows 10 updates.

## Ten capabilities

1. **System Detective** — 18 rules, every finding carries its measured evidence
2. **Performance Timeline** — SQLite history, 24 h raw and 30 d hourly rollup
3. **App Behaviour Fingerprint** — per-application profiles, processes summed by name
4. **Thermal Intelligence** — four sensor sources probed, each outcome recorded
5. **Network Detective** — kernel TCP table with owning PID, estimated per-app share
6. **Bottleneck Detector** — weighted saturation ranking with a confidence level
7. **Resource Leak Watcher** — least-squares trend, reported as possible, never certain
8. **Smart Performance Profiles** — four distinct Windows power plans, fully reversible
9. **System Health Score** — weighted 0–100, missing data reweighted rather than penalised
10. **Diagnostic Report** — PDF 1.4 written locally by a hand-rolled generator

## Interface

Eight pages grouped by what you are trying to do, with the detailed monitor
views as tabs inside them. English and Persian, the latter right-to-left with
the bundled Vazirmatn font. Numbers are always Latin digits in both languages.

Every view distinguishes four states, because they mean different things:
loading, empty, unsupported by this hardware, and error.

## Verification

- 66 Go tests: the engines, the SQLite store, a structural PDF parser that
  validates the cross-reference table, and a live sampler that calls every
  bound method and checks for NaN, out-of-range values and single-sample profiles
- The installer was installed silently, the installed application was run and
  wrote its database, then it was uninstalled and the folder was removed
- Both release binaries were built from this tag
