package monitor

import (
	"strings"
	"sync"
	"time"

	"droidscope/internal/i18n"
	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

const hardwareRefreshInterval = 2 * time.Minute

// hardwareLanguages lists the languages the specification sheet is rendered for.
// The sheet is measured once per refresh and written in every language at that
// moment, so reading the page never costs another WMI query.
var hardwareLanguages = []i18n.Lang{i18n.EN, i18n.FA}

// HardwareCollector gathers the static specification sheet. Every field is
// optional: a locked-down machine can deny one WMI class while the rest still
// resolve, so each lookup records its own failure and the page shows what it
// actually has.
//
// The sheet is stored as facts plus one rendered payload per language. Labels
// and detail fragments are catalog keys until render time, which is what lets the
// same measurement answer in English or Persian.
type HardwareCollector struct {
	mu        sync.Mutex
	rendered  map[i18n.Lang]types.HardwareInfo
	lastAt    time.Time
	loaded    bool
	lastError error
}

func NewHardwareCollector() *HardwareCollector {
	return &HardwareCollector{}
}

// Refresh re-reads every source now, instead of waiting for the interval.
func (c *HardwareCollector) Refresh() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadLocked()
}

// Collect returns the cached specification sheet in English.
func (c *HardwareCollector) Collect() types.HardwareInfo {
	return c.CollectLang(i18n.EN)
}

// CollectLang returns the cached specification sheet with every label and detail
// written in lang. The sheet is measured at most once per refresh interval; a
// language that was not rendered falls back to English.
func (c *HardwareCollector) CollectLang(lang i18n.Lang) types.HardwareInfo {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.loaded || time.Since(c.lastAt) > hardwareRefreshInterval {
		c.loadLocked()
	}

	info, ok := c.rendered[lang]
	if !ok {
		info = c.rendered[i18n.EN]
	}

	// The payload is shared by every caller, so each one gets its own item slice
	// and cannot corrupt the cache by editing the sheet it was handed.
	info.Items = append([]types.HardwareItem(nil), info.Items...)
	return info
}

// loadLocked queries the sources once and renders the sheet in every supported
// language from that single measurement. Callers must hold c.mu.
func (c *HardwareCollector) loadLocked() {
	facts := hardwareFacts{}
	var rows []hardwareRow

	if processor, err := winapi.QueryProcessor(); err == nil {
		detail := []hardwareDetailPart{{
			key:    "hardware.cpu.cores",
			params: i18n.Args("cores", processor.Cores, "threads", processor.Threads),
		}}
		if processor.MaxMHz > 0 {
			detail = append(detail, hardwareDetailPart{
				key:    "hardware.cpu.frequency",
				params: i18n.Args("ghz", i18n.Fixed(processor.MaxMHz/1000, 2)),
			})
		}
		rows = append(rows, hardwareRow{
			labelKey: "hardware.label.processor",
			value:    processor.Model,
			detail:   detail,
		})
	} else {
		c.lastError = err
	}

	if memory, err := winapi.QueryMemoryHardware(); err == nil && len(memory.Modules) > 0 {
		totalGB := 0.0
		for _, module := range memory.Modules {
			totalGB += module.CapacityGB
		}
		detail := make([]hardwareDetailPart, 0, 3)
		if memory.MemoryType != "" && memory.MemoryType != "Unknown" {
			detail = append(detail, hardwareDetailPart{raw: memory.MemoryType})
		}
		if memory.SpeedMTs > 0 {
			detail = append(detail, hardwareDetailPart{raw: i18n.Num(memory.SpeedMTs) + " MT/s"})
		}
		detail = append(detail, hardwareDetailPart{
			key:    "hardware.memory.slots",
			params: i18n.Args("used", len(memory.Modules), "total", memory.SlotsTotal),
		})
		rows = append(rows, hardwareRow{
			labelKey: "hardware.label.memory",
			value:    i18n.Fixed(totalGB, 0) + " GB",
			detail:   detail,
		})
	}

	if board, err := winapi.QueryMotherboard(); err == nil {
		value := strings.Join(nonEmpty(board.Manufacturer, board.Product), " ")
		if value != "" {
			detail := []hardwareDetailPart(nil)
			if board.Version != "" && board.Version != "NO DPK" {
				detail = append(detail, hardwareDetailPart{raw: board.Version})
			}
			rows = append(rows, hardwareRow{labelKey: "hardware.label.motherboard", value: value, detail: detail})
		}
	}

	if gpus, err := winapi.QueryGPU(); err == nil && len(gpus) > 0 {
		names := make([]string, 0, len(gpus))
		detail := make([]hardwareDetailPart, 0, len(gpus))
		for _, gpu := range gpus {
			names = append(names, gpu.Name)
			if gpu.DriverVersion != "" {
				detail = append(detail, hardwareDetailPart{
					key:    "hardware.gpu.driver",
					params: i18n.Args("version", gpu.DriverVersion),
				})
			}
		}
		rows = append(rows, hardwareRow{
			labelKey: "hardware.label.graphics",
			value:    strings.Join(names, " / "),
			detail:   detail,
		})
	}

	if osInfo, err := winapi.QueryOperatingSystem(); err == nil {
		detail := make([]hardwareDetailPart, 0, 1)
		if osInfo.Build != "" {
			detail = append(detail, hardwareDetailPart{
				key:    "hardware.os.build",
				params: i18n.Args("build", osInfo.Build),
			})
		}
		rows = append(rows, hardwareRow{labelKey: "hardware.label.os", value: osInfo.Caption, detail: detail})
		if osInfo.Caption != "" {
			facts.platform = osInfo.Caption
		}
	}

	if computer, err := winapi.QueryComputerSystem(); err == nil {
		if computer.SystemType != "" {
			facts.systemType = computer.SystemType
		}
		rows = append(rows, hardwareRow{
			labelKey: "hardware.label.systemModel",
			value:    strings.Join(nonEmpty(computer.Manufacturer, computer.Model), " "),
			detail:   []hardwareDetailPart{{raw: computer.SystemType}},
		})
	}

	if bios, err := winapi.QueryBIOS(); err == nil {
		facts.firmware = strings.TrimSpace(bios.Manufacturer + " " + bios.Version)
		rows = append(rows, hardwareRow{
			labelKey: "hardware.label.bios",
			value:    facts.firmware,
			detail:   []hardwareDetailPart{{raw: dateOnly(bios.ReleaseDate)}},
		})
	}

	if disks, err := winapi.QueryPhysicalDisks(); err == nil {
		// The Storage namespace reports the real bus; Win32_DiskDrive calls every
		// modern drive "SCSI" because that is the driver stack it sits on.
		media, mediaErr := winapi.QueryPhysicalDiskMedia()
		busByDisk := map[uint32]string{}
		if mediaErr == nil {
			for _, entry := range media {
				busByDisk[entry.Index] = busTypeLabel(entry.BusType, entry.MediaType)
			}
		}

		for _, disk := range disks {
			capacity := float64(disk.Size) / (1024 * 1024 * 1024)
			detail := make([]hardwareDetailPart, 0, 2)
			bus := busByDisk[disk.Index]
			if bus == "" {
				bus = disk.InterfaceType
			}
			if bus != "" {
				detail = append(detail, hardwareDetailPart{raw: bus})
			}
			if capacity > 0 {
				detail = append(detail, hardwareDetailPart{raw: i18n.Fixed(capacity, 0) + " GB"})
			}
			rows = append(rows, hardwareRow{labelKey: "hardware.label.storage", value: disk.Model, detail: detail})
		}
	}

	// Secure Boot is a firmware state, not a WMI field on every machine, so it
	// is reported as unknown unless the registry can be read. The state is read
	// once here and written per language by render, rather than once per
	// language through the secureBootStateLang wrapper.
	facts.secureBoot = secureBootRead()
	facts.hypervisor = hypervisorRead()
	facts.rows = rows

	collectedAt := time.Now().Format("2006-01-02 15:04:05")
	rendered := make(map[i18n.Lang]types.HardwareInfo, len(hardwareLanguages))
	for _, lang := range hardwareLanguages {
		rendered[lang] = facts.render(lang, collectedAt)
	}

	c.rendered = rendered
	c.lastAt = time.Now()
	c.loaded = true
}

// hardwareFacts is the specification sheet as measured, before any sentence is
// written: the machine-wide values plus one row per source that resolved.
type hardwareFacts struct {
	platform   string
	systemType string
	firmware   string
	secureBoot secureBootStatus
	hypervisor hypervisorStatus
	rows       []hardwareRow
}

// hardwareRow is one card of the sheet. The label is a catalog key and the
// value is whatever the source reported, so only the label changes with the
// language.
type hardwareRow struct {
	labelKey string
	value    string
	detail   []hardwareDetailPart
}

// hardwareDetailPart is one piece of a row's detail line. A part either names a
// catalog key with its values, or carries text that is shown verbatim — a memory
// type, a bus name, a firmware date.
type hardwareDetailPart struct {
	key    string
	raw    string
	params i18n.P
}

// render writes the payload in lang. Values, dates and units are passed through
// unchanged; only the labels and the detail fragments go through the catalog.
func (f hardwareFacts) render(lang i18n.Lang, collectedAt string) types.HardwareInfo {
	info := types.HardwareInfo{
		SystemType:  f.systemType,
		Platform:    f.platform,
		Firmware:    f.firmware,
		SecureBoot:  f.secureBoot.text(lang),
		Hypervisor:  f.hypervisor.text(lang),
		DataSource:  i18n.T(lang, "hardware.dataSource", nil),
		CollectedAt: collectedAt,
	}

	if len(f.rows) == 0 {
		return info
	}

	items := make([]types.HardwareItem, 0, len(f.rows))
	for _, row := range f.rows {
		items = append(items, types.HardwareItem{
			Label:  i18n.T(lang, row.labelKey, nil),
			Value:  row.value,
			Detail: row.detailText(lang),
		})
	}
	info.Items = items
	return info
}

// detailText joins the row's fragments the way the sheet has always shown them.
func (r hardwareRow) detailText(lang i18n.Lang) string {
	if len(r.detail) == 0 {
		return ""
	}
	parts := make([]string, 0, len(r.detail))
	for _, part := range r.detail {
		text := part.raw
		if part.key != "" {
			text = i18n.T(lang, part.key, part.params)
		}
		if text == "" {
			continue
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, " · ")
}

func (c *HardwareCollector) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastError
}

// dateOnly trims a firmware release date to its day part. The WMI value has no
// meaningful time, so showing 00:00:00 only adds noise.
func dateOnly(value string) string {
	if len(value) >= 10 && value[4] == '-' && value[7] == '-' {
		return value[:10]
	}
	return value
}

// busTypeLabel turns a STORAGE_BUS_TYPE value into the short label the hardware
// card shows, falling back to the media type when the bus is unknown.
func busTypeLabel(busType uint16, mediaType uint16) string {
	switch busType {
	case 17:
		return "NVMe"
	case 11:
		return "SATA"
	case 10:
		return "SAS"
	case 7:
		return "USB"
	case 8:
		return "RAID"
	case 14:
		return "Virtual"
	}
	return mediaTypeName(mediaType)
}
