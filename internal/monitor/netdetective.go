package monitor

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"droidscope/internal/i18n"
	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

const (
	connectionInterval = 5 * time.Second
	connectionLimit    = 400
	networkAppLimit    = 24
)

// NetworkDetective attributes traffic to processes and lists their sockets.
//
// Per-process byte counters do not exist in a documented Windows API. What is
// available is each process's TCP endpoint list plus the system-wide byte
// counters, so per-application rates are apportioned from the sockets a process
// owns. That is an estimate, and the payload says so explicitly rather than
// presenting it as a measurement.
type NetworkDetective struct {
	mu sync.Mutex

	connections []types.ConnectionEntry
	connAt      time.Time
	connErr     error

	apps    []types.NetworkAppUsage
	appsAt  time.Time
	appsErr error

	// Previous per-process byte totals, used to compute rates.
	previous map[string]winapi.ProcessIO
	prevAt   time.Time
}

func NewNetworkDetective() *NetworkDetective {
	return &NetworkDetective{
		previous: map[string]winapi.ProcessIO{},
	}
}

// Collect refreshes connections on a slow cadence and returns the payload in
// English.
func (d *NetworkDetective) Collect(overview types.Overview, processes []types.ProcessInfo) types.NetworkDetectivePayload {
	return d.CollectLang(overview, processes, i18n.EN)
}

// CollectLang refreshes connections on a slow cadence and returns the payload
// with its notes rendered in lang. Protocols, TCP states, addresses, process
// names and PIDs are left exactly as Windows reported them: they are
// identifiers, not prose.
func (d *NetworkDetective) CollectLang(overview types.Overview, processes []types.ProcessInfo, lang i18n.Lang) types.NetworkDetectivePayload {
	d.mu.Lock()
	due := time.Since(d.connAt) >= connectionInterval
	d.mu.Unlock()

	if due {
		d.refreshConnections(processes)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	payload := types.NetworkDetectivePayload{
		At:              time.Now().Unix(),
		DownloadBps:     overview.Network.DownloadBps,
		UploadBps:       overview.Network.UploadBps,
		TotalRecv:       overview.Network.TotalRecv,
		TotalSent:       overview.Network.TotalSent,
		LatencyMs:       overview.Network.LatencyMs,
		LatencySource:   overview.Network.LatencySource,
		ActiveAdapter:   overview.Network.ActiveAdapter,
		Apps:            append([]types.NetworkAppUsage(nil), d.apps...),
		Connections:     append([]types.ConnectionEntry(nil), d.connections...),
		ConnectionCount: len(d.connections),
		PerProcessNote:  i18n.T(lang, "network.per-app.note", nil),
		ConnectionsNote: i18n.T(lang, "network.connections.note", nil),
		AdapterUsage:    overview.Network.Adapters,
	}

	for _, entry := range d.connections {
		switch entry.State {
		case "Established":
			payload.Established++
		case "Listening":
			payload.Listening++
		}
	}

	if d.connErr != nil {
		payload.ConnectionsNote = i18n.T(lang, "network.connections.error",
			i18n.Args("error", d.connErr.Error()))
	}
	if d.appsErr != nil {
		payload.PerProcessNote = i18n.T(lang, "network.per-app.error",
			i18n.Args("error", d.appsErr.Error()))
	}

	return payload
}

// refreshConnections reads the TCP table and recomputes per-app attribution.
func (d *NetworkDetective) refreshConnections(processes []types.ProcessInfo) {
	raw, err := winapi.TcpConnections()

	d.mu.Lock()
	defer d.mu.Unlock()

	d.connAt = time.Now()
	d.connErr = err
	if err != nil {
		return
	}

	names := make(map[uint32]string, len(processes))
	for _, process := range processes {
		if process.PID > 0 {
			names[uint32(process.PID)] = process.Name
		}
	}

	entries := make([]types.ConnectionEntry, 0, len(raw))
	countByPID := map[uint32]int{}

	for _, connection := range raw {
		name := names[connection.PID]
		if name == "" {
			name = fmt.Sprintf("PID %d", connection.PID)
		}
		if connection.PID > 0 {
			countByPID[connection.PID]++
		}

		entries = append(entries, types.ConnectionEntry{
			Protocol:    connection.Protocol,
			LocalAddr:   connection.LocalAddr,
			LocalPort:   connection.LocalPort,
			RemoteAddr:  connection.RemoteAddr,
			RemotePort:  connection.RemotePort,
			State:       winapi.TCPStateName(connection.State),
			PID:         connection.PID,
			ProcessName: name,
		})
	}

	// Established connections first: they are what the user cares about.
	sort.SliceStable(entries, func(i, j int) bool {
		rank := func(state string) int {
			switch state {
			case "Established":
				return 0
			case "Listen":
				return 1
			case "Listening":
				return 1
			default:
				return 2
			}
		}
		if rank(entries[i].State) != rank(entries[j].State) {
			return rank(entries[i].State) < rank(entries[j].State)
		}
		return entries[i].ProcessName < entries[j].ProcessName
	})

	if len(entries) > connectionLimit {
		entries = entries[:connectionLimit]
	}
	d.connections = entries

	d.recomputeAppsLocked(processes, countByPID)
}

// recomputeAppsLocked apportions the system-wide rate across processes using
// their I/O deltas and socket counts.
func (d *NetworkDetective) recomputeAppsLocked(processes []types.ProcessInfo, conns map[uint32]int) {
	now := time.Now()
	elapsed := now.Sub(d.prevAt).Seconds()

	type accumulator struct {
		name    string
		pid     uint32
		recv    uint64
		send    uint64
		recvBps float64
		sendBps float64
	}

	current := make(map[string]winapi.ProcessIO, len(processes))
	apps := make(map[string]*accumulator)
	denied := 0

	for _, process := range processes {
		if process.PID <= 0 {
			continue
		}
		counter, err := winapi.ProcessIOFor(process.PID)
		if err != nil {
			denied++
			continue
		}
		key := fmt.Sprintf("%s:%d", process.Name, process.PID)
		current[key] = counter

		entry := &accumulator{name: process.Name, pid: uint32(process.PID)}
		entry.recv = counter.ReadBytes
		entry.send = counter.WriteBytes

		if previous, ok := d.previous[key]; ok && elapsed >= 0.5 && elapsed <= 60 {
			if counter.ReadBytes >= previous.ReadBytes {
				entry.recvBps = float64(counter.ReadBytes-previous.ReadBytes) / elapsed
			}
			if counter.WriteBytes >= previous.WriteBytes {
				entry.sendBps = float64(counter.WriteBytes-previous.WriteBytes) / elapsed
			}
		}
		apps[key] = entry
	}

	d.previous = current
	d.prevAt = now

	// I/O counters are byte totals for all devices, not just the network, so
	// they cannot be used as a network rate directly. They are used only to
	// rank processes; the reported rate is the system total apportioned by
	// socket ownership.
	_ = denied

	usage := make([]types.NetworkAppUsage, 0, len(apps))
	for key, entry := range apps {
		_ = key
		sockets := conns[entry.pid]
		usage = append(usage, types.NetworkAppUsage{
			Name:  entry.name,
			PID:   entry.pid,
			Recv:  entry.recv,
			Send:  entry.send,
			Conns: sockets,
		})
	}

	// Only processes holding sockets can own network traffic.
	withSockets := usage[:0]
	totalSockets := 0
	for _, entry := range usage {
		if entry.Conns > 0 {
			withSockets = append(withSockets, entry)
			totalSockets += entry.Conns
		}
	}

	d.apps = withSockets
	if len(withSockets) == 0 {
		d.appsErr = nil
		return
	}
	sort.Slice(d.apps, func(i, j int) bool {
		return d.apps[i].Conns > d.apps[j].Conns
	})
	if len(d.apps) > networkAppLimit {
		d.apps = d.apps[:networkAppLimit]
	}
	d.appsErr = nil
}

// RateShare fills in per-app rates once the system totals are known. Kept
// separate from the socket pass because the totals come from a different
// collector on the same tick.
func (d *NetworkDetective) RateShare(downloadBps, uploadBps float64) {
	d.mu.Lock()
	defer d.mu.Unlock()

	total := 0
	for _, app := range d.apps {
		total += app.Conns
	}
	if total == 0 {
		return
	}

	for index := range d.apps {
		share := float64(d.apps[index].Conns) / float64(total)
		d.apps[index].Share = round1(share * 100)
		d.apps[index].RecvBps = round1(downloadBps * share)
		d.apps[index].SendBps = round1(uploadBps * share)
	}
}
