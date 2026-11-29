package monitor

import (
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/net"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

const (
	latencyInterval = 10 * time.Second
	latencyTimeout  = 900 * time.Millisecond

	// Querying the adapter table costs about 300ms because WMI has to join two
	// classes. Addresses, gateways and DNS only change when the network does, so
	// this is refreshed on a slow cadence rather than every few seconds.
	adapterInterval = 60 * time.Second

	// A rate needs a window long enough to average out counter granularity.
	// Below this the sample is skipped; above it the baseline is stale (the app
	// was suspended), so it is also treated as a fresh start.
	minRateWindow = 0.25
	maxRateWindow = 30.0
)

type NetworkCollector struct {
	mu         sync.Mutex
	pinger     *winapi.Pinger
	adapters   []winapi.AdapterDetail
	adaptersAt time.Time
	adaptersOK bool

	previous    map[string]winapi.IfCounter
	previousAt  time.Time
	activeName  string
	activeRecv  float64
	activeSent  float64
	connections int

	latency       *float64
	latencySource string
	latencyAt     time.Time

	lastError error
}

func NewNetworkCollector() *NetworkCollector {
	return &NetworkCollector{
		pinger:   winapi.NewPinger(),
		previous: map[string]winapi.IfCounter{},
	}
}

func (c *NetworkCollector) Prime() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sampleCountersLocked()
	c.refreshAdaptersLocked()
}

func (c *NetworkCollector) Collect() types.NetStats {
	c.mu.Lock()
	defer c.mu.Unlock()

	if time.Since(c.adaptersAt) > adapterInterval {
		c.refreshAdaptersLocked()
	}

	stats := types.NetStats{
		ActiveAdapter: c.activeName,
		LatencyMs:     c.latency,
		LatencySource: c.latencySource,
	}

	if current, err := winapi.InterfaceCounters(); err == nil {
		now := time.Now()
		elapsed := now.Sub(c.previousAt).Seconds()

		// A rate is only meaningful over a real window. The first tick after
		// priming lands a few milliseconds after the baseline, and dividing by
		// that produces an enormous phantom spike, so short windows keep the
		// previous reading instead of computing one.
		if elapsed < minRateWindow || elapsed > maxRateWindow {
			c.previous = indexCounters(current)
			c.previousAt = now
			stats.DownloadBps = c.activeRecv
			stats.UploadBps = c.activeSent
		} else {
			var totalRecv, totalSent uint64
			perAdapterRecv := map[string]float64{}
			perAdapterSent := map[string]float64{}

			for _, counter := range current {
				totalRecv += counter.Recv
				totalSent += counter.Sent

				before, seen := c.previous[counter.Name]
				if !seen {
					continue
				}

				// Windows reuses adapter names, so a counter that went backwards
				// means the interface restarted; treat it as a fresh baseline.
				if counter.Recv < before.Recv || counter.Sent < before.Sent {
					continue
				}

				recvRate := float64(counter.Recv-before.Recv) / elapsed
				sentRate := float64(counter.Sent-before.Sent) / elapsed
				perAdapterRecv[counter.Name] = recvRate
				perAdapterSent[counter.Name] = sentRate

				stats.DownloadBps += recvRate
				stats.UploadBps += sentRate
			}

			stats.TotalRecv = totalRecv
			stats.TotalSent = totalSent

			c.previous = indexCounters(current)
			c.previousAt = now

			// Report per-adapter rates on the adapter list so the detail panel
			// can show which interface is actually carrying traffic.
			for index := range c.adapters {
				name := c.adapters[index].Name
				c.adapters[index].RecvBps = perAdapterRecv[name]
				c.adapters[index].SendBps = perAdapterSent[name]
			}
			c.activeRecv = stats.DownloadBps
			c.activeSent = stats.UploadBps
		}
	} else {
		c.lastError = err
	}

	if connections, err := net.Connections("tcp"); err == nil {
		established := 0
		for _, connection := range connections {
			if connection.Status == "ESTABLISHED" {
				established++
			}
		}
		c.connections = established
	}
	stats.Connections = c.connections

	c.refreshLatencyLocked()
	stats.LatencyMs = c.latency
	stats.LatencySource = c.latencySource

	stats.Adapters = make([]types.AdapterInfo, 0, len(c.adapters))
	for _, adapter := range c.adapters {
		stats.Adapters = append(stats.Adapters, types.AdapterInfo{
			Name:        adapter.Name,
			Description: adapter.Description,
			MAC:         adapter.MAC,
			IPv4:        adapter.IPv4,
			Gateway:     adapter.Gateway,
			DNS:         adapter.DNS,
			LinkMbps:    round1(adapter.LinkMbps),
			Type:        adapter.Type,
			Active:      adapter.Connected && adapter.IPv4 != "",
			RecvBps:     adapter.RecvBps,
			SendBps:     adapter.SendBps,
		})
	}

	return stats
}

func (c *NetworkCollector) sampleCountersLocked() {
	if current, err := winapi.InterfaceCounters(); err == nil {
		c.previous = indexCounters(current)
		c.previousAt = time.Now()
	}
}

// indexCounters keys the interface list by name, which is the identifier the
// adapter table and the rate comparison both use.
func indexCounters(counters []winapi.IfCounter) map[string]winapi.IfCounter {
	indexed := make(map[string]winapi.IfCounter, len(counters))
	for _, counter := range counters {
		indexed[counter.Name] = counter
	}
	return indexed
}

func (c *NetworkCollector) refreshAdaptersLocked() {
	adapters, err := winapi.QueryNetworkAdapters()
	if err != nil {
		c.lastError = err
		return
	}

	// Keep only physical adapters that Windows considers connected. A machine
	// with a VPN, WSL and Hyper-V exposes a dozen virtual interfaces that would
	// bury the one the user cares about.
	visible := make([]winapi.AdapterDetail, 0, len(adapters))
	active := ""
	for _, adapter := range adapters {
		if adapter.Connected && adapter.IPv4 != "" {
			visible = append(visible, adapter)
			if active == "" {
				active = adapter.Name
			}
		}
	}
	for _, adapter := range adapters {
		if !adapter.Connected || adapter.IPv4 == "" {
			visible = append(visible, adapter)
		}
	}

	if len(visible) > 0 {
		c.adapters = visible
		c.adaptersOK = true
		c.adaptersAt = time.Now()
		c.lastError = nil
	}
	if active != "" {
		c.activeName = active
	}
}

// refreshLatencyLocked pings the active adapter's gateway. Measuring the local
// hop avoids blaming the app for a slow internet path, and a missing gateway
// falls back to a public resolver.
func (c *NetworkCollector) refreshLatencyLocked() {
	if time.Since(c.latencyAt) < latencyInterval {
		return
	}
	c.latencyAt = time.Now()

	target := ""
	source := ""
	for _, adapter := range c.adapters {
		if adapter.Gateway != "" && adapter.Connected {
			target = adapter.Gateway
			source = "Gateway " + adapter.Gateway
			break
		}
	}
	if target == "" {
		target = "1.1.1.1"
		source = "1.1.1.1"
	}

	rtt, err := c.pinger.Ping(target, latencyTimeout)
	if err != nil {
		c.latency = nil
		c.latencySource = "unreachable"
		return
	}

	value := round1(rtt)
	c.latency = &value
	c.latencySource = source
}

func (c *NetworkCollector) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastError
}

func (c *NetworkCollector) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pinger.Close()
}
