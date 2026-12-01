# DroidScope

[![CI](https://github.com/zyron-orion/DroidScope/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/zyron-orion/DroidScope/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zyron-orion/DroidScope?style=flat-square&color=2ea44f)](https://github.com/zyron-orion/DroidScope/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/zyron-orion/DroidScope/total?style=flat-square)](https://github.com/zyron-orion/DroidScope/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%20%7C%2011%20x64-0078D6?style=flat-square)](https://github.com/zyron-orion/DroidScope/releases/latest)
[![License](https://img.shields.io/badge/license-MIT-blue?style=flat-square)](LICENSE)

**Read this in:** English · [فارسی](README.fa.md)

**A Windows performance-analysis platform that explains what your machine is
doing — and why.**

Real CPU, memory, storage, network, process and hardware readings, plus thirteen
analysis engines that turn those numbers into answers. Built with Go, Wails and
React. Everything runs locally.

**No cloud. No account. No tracking. Just your system.**

- Thirteen capabilities, all backed by real engines — no mock-ups, no placeholder data
- History stored in SQLite on your own disk
- Rule-based diagnosis you can inspect: every finding shows its evidence
- One-click PDF report, generated offline
- Single executable (~20 MB), no installer and no administrator rights required

## Screenshots

Real frames from the running application reading this machine — no mock data,
no retouching. The interface is English here; every screen is also available in
Persian, right to left.

**Dashboard** — health score, live load and the current limiting factor.

![Dashboard](docs/screenshots/en-dashboard.png)

**System Detective** — each finding carries the measurements behind it.

![System Detective](docs/screenshots/en-detective.png)

**Storage Analyzer** — a real folder scan: treemap, largest files and suggestions
DroidScope never acts on by itself.

![Storage Analyzer](docs/screenshots/en-analyzer.png)

**Driver intelligence** — the device tree with versions and signature state.

![Driver intelligence](docs/screenshots/en-drivers.png)

**Network Detective** — which process owns which socket, with the estimate
labelled as an estimate.

![Network Detective](docs/screenshots/en-network.png)

**Automation rules** — thresholds with duration and cooldown, evaluated every
second, alerts in-app.

![Automation rules](docs/screenshots/en-automation.png)

Also available: [Health breakdown](docs/screenshots/en-health.png) ·
[Application profiles](docs/screenshots/en-profiles.png).

## Quick start

Two builds are attached to every [release](../../releases):

- **Portable** — `DroidScope.exe`. Run it; nothing is installed.
- **Installer** — `DroidScope-0.4.1-Windows10-11-x64-Setup.exe`. Installs per user
  (no administrator prompt), adds Start Menu shortcuts and an uninstaller under
  `%LOCALAPPDATA%\DroidScope`.

Requirements: Windows 10 (1809 or newer) or Windows 11, 64-bit, with the Microsoft
Edge WebView2 runtime. WebView2 ships with Windows 11 and with current Windows 10
updates; the installer offers the download page if it is missing.

The binaries are not code-signed, so Windows SmartScreen may show **"Windows
Protected your PC"** on first launch: choose **More info → Run anyway**. They are
built by GitHub Actions from this repository, and each release links its build.

Uninstalling removes the per-user folder, including the SQLite history inside it.
Copy `%LOCALAPPDATA%\DroidScope\droidscope.db` first if you want to keep the data.

To build it yourself, see [Build it](#build-it).

## The thirteen capabilities

Each one is a real engine in Go with a matching view in the interface. Nothing is
a mock-up: every panel reads from the backend, and every button calls a bound
method.

## How the interface is organised

Ten pages, grouped by what you are trying to do. Each page opens on its main
view; the detailed monitor screens live as tabs inside the page they belong to,
so the sidebar stays short without hiding anything.

| Page | Views |
| --- | --- |
| **Overview** | Dashboard · Health · CPU · Memory · Storage · Processes |
| **System Detective** | Diagnosis · Bottleneck |
| **Performance History** | Stored history and summary |
| **App Intelligence** | Application profiles · Leak watcher |
| **Hardware & Thermal** | Thermal · Hardware · Drivers |
| **Network Detective** | Analysis · Traffic & adapter |
| **Performance Profiles** | The four profiles |
| **Diagnostic Center** | Report · System information |
| **Storage Analyzer** | Folder scan, treemap, large files, suggestions |
| **Automation** | Threshold rules and the alert history |

The current tab is part of the URL (`#/overview/cpu`), so a view can be linked to
and survives a reload. Routes from earlier versions still work: `#/cpu` opens
Overview → CPU, `#/health` opens Overview → Health, and so on.

Every view distinguishes four states, because they mean different things:

- **Loading** — the first reading has not arrived yet.
- **Empty** — the source answered and has nothing to report.
- **Unsupported** — this machine cannot provide the reading at all, as with a
  missing thermal sensor. This is labelled "Not available on this device" and is
  never dressed up as an empty result.
- **Error** — the request itself failed, with a retry action.

### Languages

The interface ships in **English** and **Persian (فارسی)**, switchable from the
sidebar and remembered between runs.

| | English | Persian |
| --- | --- | --- |
| Layout | left-to-right | right-to-left, mirrored |
| Font | system UI (Segoe UI on Windows) | **Vazirmatn** variable, bundled in `src/assets/fonts` |
| Digits | 0-9 | **0-9** — deliberately not Persian digits |

Persian switches the document to `dir="rtl"`, which mirrors the shell, reverses
the navigation and flips the directional icons. Values that mix Latin and numbers,
such as `5.8 GB DDR4`, use `unicode-bidi: plaintext` so the number does not jump
to the wrong end of the line.

**Numbers are always Latin.** Every date and number is formatted with the `en-US`
locale regardless of interface language, so a count reads `1,234` in both, never
`۱٬۲۳۴`. Persian translations therefore never contain Persian numerals, and the
bundled font is the standard Vazirmatn build rather than its `FD`
(Farsi-digits) variant.

The interface chrome — navigation, headings, tabs, metric labels, table headers,
buttons and the state messages — is fully translated. So is the analysis prose:
the Go engines render every finding, evidence line, piece of advice, thermal
note, health explanation and profile description through a message catalog in
`internal/i18n`, interpolating the same measured values into both languages. A
Persian page therefore contains no English sentences.

The diagnostic **PDF report follows the same language**. English documents keep
the compact built-in Helvetica faces. Persian documents embed Vazirmatn and are
laid out right-to-left: the same shaping stack the interface relies on is
implemented in `internal/report/pdf_font.go` (bidi segmentation, a pure-Go
HarfBuzz port, a Type0 font with a ToUnicode map), so the printed page has
joined letters, correct order and Latin digits. Document metadata stays English
so the file stays searchable in file managers. One property of right-to-left PDF
text layers remains: copying a Persian paragraph may return its letters in
visual order, while the page itself reads correctly.

Translations live in two places: interface strings in `src/i18n/` (`core` in
`index.ts`, the monitor views in `pages.ts`, the analysis views in
`advanced.ts`), and engine sentences in `internal/i18n/` next to the code that
produces them. A missing Persian key falls back to English at runtime, and a
test enforces that every English message has a Persian one which interpolates
the same values.

| # | Capability | What it actually does | Page |
| --- | --- | --- | --- |
| 1 | **System Detective** | 18 rules compare live counters against fixed thresholds. Each finding carries the measurements that produced it and a suggested action. Runs locally on every 10s tick; no model, no cloud. | System Detective → Diagnosis |
| 2 | **Performance Timeline** | Every sample is written to SQLite. Raw rows kept 24 h, hourly averages 30 d. Ranges from 1 minute to 30 days are read back from the database, gaps included. | Performance History |
| 3 | **App Behavior Fingerprint** | The process table is folded into per-application profiles every 30 seconds: CPU average and peak, memory average and peak, disk I/O, run count, trend, and an inferred category. A browser's many processes are summed into one profile. Persisted across restarts. | App Intelligence → Application profiles |
| 4 | **Thermal Intelligence** | Probes four Windows sensor interfaces, records which responded and why each failure happened, and reports thermal pressure and throttling by comparing measured clock against the rated clock. | Hardware & Thermal → Thermal |
| 5 | **Network Detective** | Reads the kernel TCP table with the owning PID per endpoint, and apportions system-wide byte counters across processes by socket ownership. Labelled an estimate, because Windows has no per-process network counter. | Network Detective → Analysis |
| 6 | **Bottleneck Detector** | Ranks CPU, memory, disk and network by measured saturation over a 60-second window and names the limiting factor, with a confidence level and advice. GPU is reported as unavailable rather than guessed. | System Detective → Bottleneck |
| 7 | **Resource Leak Watcher** | Fits a least-squares line through each process's memory history. A process is listed only if growth exceeds the threshold, the window is long enough, and R² ≥ 0.55. Always phrased as *possible*, never certain. | App Intelligence → Leak watcher |
| 8 | **Smart Performance Profiles** | Gaming, Productivity, Power Saving and Balanced, each mapped to a different Windows power plan. Reversible through a recorded baseline. No services stopped, no registry edits, no security changes, no frame-rate promises. | Performance Profiles |
| 9 | **System Health Score** | 0–100 from CPU 24%, memory 26%, storage 20%, thermal 16%, stability 14%. A category without data is excluded and its weight redistributed, so a missing sensor never lowers the score. | Overview → Health |
| 10 | **Diagnostic Report** | Writes a multi-page PDF 1.4 to `Documents\DroidScope Reports`, generated locally with no library and no network call. Every section states where its numbers came from. | Diagnostic Center → Report |
| 11 | **Smart Disk Analyzer** | Walks a folder on demand with an eight-second budget, aggregates every immediate child, finds the 50 largest files and flags known heavy folders such as `%TEMP%`, the update cache and installer downloads. Read-only: it never deletes or moves anything, and every row has an "open in Explorer" action instead. | Storage Analyzer |
| 12 | **Driver & Device Intelligence** | Reads `Win32_PnPEntity` and `Win32_PnPSignedDriver` and merges them per device: Config Manager error codes, devices with no driver, unsigned drivers, driver versions and INF names. Cached for five minutes because the query costs a couple of seconds. | Hardware & Thermal → Drivers |
| 13 | **Smart Automation Rules** | Threshold rules over live values (CPU, memory, CPU temperature, disk busy/free) with duration and cooldown, evaluated every second. A rule fires an alert only after the condition has held for the configured time; alerts appear in-app with the measured value and the threshold. Rules persist in SQLite; three disabled presets ship as examples. | Automation |

## Build it

Prerequisites:

| Tool | Version used | Purpose |
| --- | --- | --- |
| Go | 1.27+ | Backend and desktop shell |
| MinGW-w64 GCC | 16.2.0 (UCRT) | cgo, required by Wails on Windows |
| Node.js | 20+ (24.21.0 used) | Frontend build |
| Wails CLI | 2.17.1 | Bundles frontend and backend into one exe |

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
npm install
wails build
```

`wails build` runs the frontend build itself, embeds the result, and writes
`build/bin/DroidScope.exe`. Add `-clean` to rebuild from scratch.

`dist/` is not tracked in git because both Vite and Wails empty it before
building. Use `wails build` rather than a bare `go build` on a fresh clone: the
Go embed step needs that folder to exist.

`build.bat` wraps the same steps and also runs the test suite:

```bash
build.bat            # build
build.bat clean      # rebuild from scratch
build.bat installer  # build, then compile the Inno Setup installer
```

To work on the interface with live reload:

```bash
wails dev
```

`npm run dev` on its own serves the frontend in a browser, but there is no Go
process behind it, so every page reports that live data is unavailable. That is
the intended behaviour, not a bug.

### Building an installer

Wails emits a plain executable, which is enough for most users. `installer\DroidScope.iss`
is a complete Inno Setup 6 script for a per-user installer with no admin prompt:

```bash
wails build
iscc installer\DroidScope.iss
```

That writes `installer\Output\DroidScope-0.4.1-Setup.exe`. The script checks for the
WebView2 runtime and warns rather than blocking, creates Start Menu and optional
desktop shortcuts, launches the app afterwards, and removes the database on
uninstall.

The workflows in `.github/workflows/` build and test every push, and produce both
the standalone executable and the installer on a version tag.
```

## Where data is stored

```
%APPDATA%\DroidScope\droidscope.db
```

A single SQLite file (WAL mode). Tables:

| Table | Holds | Retention |
| --- | --- | --- |
| `samples` | One row per second: CPU, memory, disk, network, temperature, process and thread counts, per-core load | 24 hours |
| `samples_hourly` | Hourly averages folded from `samples` | 30 days |
| `apps` | Per-application profile, one row per executable name | until cleared |
| `app_samples` | Per-application memory/CPU history, used as leak evidence | 24 hours |
| `health` | One row per health evaluation | 30 days |
| `findings` | Detected issues with severity and evidence, one row per ongoing issue rather than per evaluation | 7 days |
| `settings` | Key/value, including the power-plan baseline | permanent |

Writes are batched in one transaction every 5 seconds rather than one per sample.
Repeat writes are idempotent: history rows are keyed on application and timestamp,
and an ongoing finding updates its existing row with fresh measurements instead of
inserting a duplicate.
If the database cannot be opened the app still runs, using in-memory history, and
says so on the Timeline page.

## What is measured

| Area | Source | Notes |
| --- | --- | --- |
| CPU usage, per-core load | `GetSystemTimes` via gopsutil | Sampled once a second; per-core series kept separately |
| CPU model, cores, cache, socket | `Win32_Processor` | Read once at startup |
| CPU frequency | PDH `% Processor Performance` | Scaled against the rated clock |
| CPU temperature | ACPI thermal zone counter, then WMI thermal zones | Four sources probed; each outcome listed in the UI |
| Memory in use, available | `GlobalMemoryStatusEx` | The same numbers Task Manager shows |
| Cached, committed, commit limit | PDH memory counters | Commit limit includes the page file |
| Memory modules, slots, speed | `Win32_PhysicalMemory` | Slot count from `Win32_PhysicalMemoryArray` |
| Volumes, capacity, free space | `Win32_LogicalDisk` + `GetDiskFreeSpaceEx` | Per-volume, not per-physical-disk |
| Drive media type, health | `MSFT_PhysicalDisk` | Distinguishes NVMe, SSD and HDD |
| Disk throughput, busy time | PDH disk counters | Busy time is clamped at 100% |
| Network rates, totals | `GetIfTable2` | One syscall for every interface; filter miniports excluded so bytes are not double-counted |
| Adapter addresses, gateway, DNS | `Win32_NetworkAdapter(Configuration)` | Physical adapters; virtual ones still appear in the counter list |
| Latency | ICMP echo to the active gateway | 10s cadence; no internet ICMP needed |
| Process list, CPU, memory | `NtQuerySystemInformation` | One syscall, includes protected processes |
| Suspended processes | Thread wait-reason scan | Reported as status, never guessed |
| TCP endpoints with owner PID | `GetExtendedTcpTable` | IPv4 and IPv6 |
| Per-process disk I/O | `GetProcessIoCounters` | Only for processes that can be opened; denials are normal and silent |
| Power plans | `powercfg` | Read, switched and restored; works without elevation |
| Hardware sheet | WMI + registry + firmware state | Each field optional |

No value is estimated, interpolated or filled in. When a source is unavailable the
field says so instead of showing a plausible number.

## Known limits

These are limits of Windows and of the hardware, not of the code, and the
interface states each one where it applies.

- **Temperature** is exposed through interfaces many laptop and desktop firmwares
  only partly implement. DroidScope probes four and shows a probe log with the
  exact failure reason for each. On a machine with no sensor it reports
  "unavailable" rather than a guess.
- **Per-application network traffic** cannot be measured on Windows without a
  network driver. DroidScope shows the socket table with real owning PIDs, and
  apportions the system-wide counters across them as a clearly-labelled estimate.
- **GPU utilisation** has no documented counter available to a standard user
  process. The bottleneck detector reports the GPU signal as unavailable instead
  of inferring it from memory use.
- **Fan speeds and voltages** need a kernel-mode driver.
- **Per-process disk I/O** is only readable for processes the user can open. On a
  typical non-elevated session that is roughly 40% of them; the rest are skipped
  silently and are visible in the aggregate counters only.
- **Leak detection is statistical, not proof.** A rising memory graph can be a
  cache doing its job. The watcher requires steady growth over several minutes
  and still words every result as a possibility.
- **Windows hides power plans.** "High performance" and "Power saver" are absent
  from `powercfg /list` on many Windows 11 machines. Applying a profile that
  needs one enables it from the built-in template, which is a normal power plan
  the user can remove from Windows' own settings.
- **Ending a process** requires the same rights the process itself has. Windows
  system processes and processes owned by another user are refused, and the
  reason is shown in the UI.
- **Session totals** on the network page are the adapter counters since the last
  boot, not since the app started.

## Tests

```bash
go test ./...
```

Covers the diagnosis rules, the bottleneck ranking, health scoring, leak
detection and linear fitting, application fingerprinting, the SQLite store
(schema, round-trip, retention, rollup, reopen), the PDF generator including a
structural parser that validates the cross-reference table, and the profile
mapping.

An integration test starts the real sampler and calls every accessor the UI can
reach, checking that each returns coherent values: no NaN, no out-of-range
percentage, no profile exposed with a single sample, no GPU ever named as the
bottleneck. It also closes the sampler twice and reads from it afterwards.

Those hardware-dependent tests skip under `-short`, which is what CI runs:

```bash
go test -short ./...
```

Two further tests touch the real power configuration and are skipped unless
asked:

```bash
$env:DROIDSCOPE_LIVE_POWER='1'; go test ./internal/monitor/ -run Power
```

They switch plans, verify the change, restore the original, and remove any plan
they created.

### Developer tools

Two small programs exist for verification. They are separate binaries and are not
part of the shipped application.

```bash
# Dump one real reading from every engine to JSON
go run ./cmd/snapshot <db-path> <out.json> [duration]

# Serve dist/ with a stubbed Wails bridge that replays that JSON, so the pages
# can be rendered and inspected without the desktop shell
go run ./cmd/rendercheck dist <snapshot.json> 8791
```

## Layout

```
main.go                     Wails entry point, window options, asset embedding
app.go                      Bound API surface; the only type the UI can call
explorer_windows.go         Opens the report folder
internal/types/
  types.go                  Monitor structs shared with the frontend
  advanced.go               Analysis structs shared with the frontend
internal/winapi/            Windows-specific data access
  pdh.go                    Performance counter query wrapper
  process.go                Process enumeration and kill
  procnet.go                Per-process I/O and the TCP table
  memory.go                 GlobalMemoryStatusEx
  wmi.go                    WMI classes
  thermal.go                ACPI thermal zones, storage reliability, fans
  power.go                  Power plan read, switch, enable, restore
  iftable.go                All interface counters in one GetIfTable2 call
  icmp.go                   Gateway latency
  security.go               Elevation check, process error messages
internal/monitor/           Collection and analysis; knows nothing about the UI
  sampler.go                One polling loop; caches snapshots for the UI to read
  cpu.go, memory.go, ...    One collector per subsystem
  detective.go              18 diagnosis rules
  bottleneck.go             Weighted pressure ranking
  health.go                 Weighted 0-100 score
  fingerprint.go            Application profiles and leak detection
  thermal.go                Sensor probing, pressure, throttling
  netdetective.go           Socket ownership and traffic attribution
  profiles.go               Power-plan profiles and restore
  persist.go                Non-blocking queue feeding the database
internal/store/             SQLite persistence
  store.go                  Schema, batching, retention
  query.go                  Ranges, rollup, settings, findings
  apps.go                   Application profile storage
internal/i18n/              Every sentence the engines write, in both languages
  i18n.go                   Lang, lookup, interpolation, digit-safe formatting
  detective.go, health.go, ...   One catalog file per engine
internal/report/            PDF generation
  pdf.go                    PDF 1.4 writer and text layout
  pdf_font.go               Embedded Vazirmatn, bidi and shaping for RTL reports
  fonts/                    The two TrueType faces and their OFL licence
  report.go                 Report sections
src/services/backend.ts     Typed bridge to the Go methods
src/hooks/                  Polling hooks over that bridge
src/pages/Workspace.tsx     The ten pages, and which views each one holds
src/pages/Pages.tsx         The monitor views, reused as tabs inside the pages
src/pages/Advanced.tsx      The analysis views, reused as tabs inside the pages
src/components/ui.tsx       Shared panels, badges, meters, score ring
```

The sampler runs one tick per second. Slower engines have their own cadence
(insights 10s, leaks 30s, health and hardware 5m, rollup 1m), and every background
loop has a cancellation path. Page requests read cached snapshots, so opening more
pages does not cost more CPU.

The slow engines run once at startup as well as on their interval, so the health
and diagnosis pages show a real result immediately instead of waiting five
minutes for the first evaluation.

## Resource use

Measured on an AMD Ryzen 7 7730U (8C/16T) with 8 GB of RAM, idle:

| Component | CPU | Working set |
| --- | --- | --- |
| Go backend alone (all engines, no UI) | 0.83% of one core | 32 MB |
| Host process with the window open | ~0.3% of total capacity | ~64 MB |
| WebView2 renderer (Microsoft's runtime) | included above | ~130 MB |

The backend is the part this project controls. The WebView2 renderer is a fixed
cost of any WebView-based desktop application.

## Privacy

DroidScope makes no network requests of its own. The only outbound traffic is an
optional ICMP echo to **your own gateway**, used to measure local latency; it
never leaves your network.

There is no account, no telemetry, no crash reporting and no update check. The
database and any generated reports stay on your disk, and deleting the executable
removes the application completely — uninstalling also removes `%APPDATA%\DroidScope`
unless you copy the database out first.

## Contributing

Issues and pull requests are welcome. Before opening a PR:

```bash
gofmt -l .        # should print nothing
go vet ./...
go test -short ./...
npm run build     # typechecks as part of the build
```

Two guidelines keep the project honest, and a change that breaks them will be
asked to change:

1. **Never display a number that was not measured.** If a source is unavailable,
   say so. An estimate is acceptable only when it is labelled as one in the
   interface, the way the per-application network shares are.
2. **Never claim certainty the data does not support.** Leak detection says
   *possible*. The bottleneck detector reports confidence. The GPU signal says
   unavailable rather than inferring.

## License

[MIT](LICENSE).

