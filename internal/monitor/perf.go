package monitor

import (
	"sync"

	"droidscope/internal/winapi"
)

// PDH counter paths. These are English names; winapi.Query falls back to the
// machine's localized names when a translation rejects them.
const (
	pdhDiskRead  = `\PhysicalDisk(_Total)\Disk Read Bytes/sec`
	pdhDiskWrite = `\PhysicalDisk(_Total)\Disk Write Bytes/sec`
	pdhDiskBusy  = `\PhysicalDisk(_Total)\% Disk Time`
	pdhCPUFreq   = `\Processor Information(_Total)\% Processor Performance`
	pdhQueueLen  = `\System\Processor Queue Length`

	pdhCacheBytes  = `\Memory\Cache Bytes`
	pdhCommitted   = `\Memory\Committed Bytes`
	pdhCommitLimit = `\Memory\Commit Limit`
	pdhStandbyNorm = `\Memory\Standby Cache Normal Priority Bytes`
	pdhStandbyRes  = `\Memory\Standby Cache Reserve Bytes`
	pdhStandbyCore = `\Memory\Standby Cache Core Bytes`
	pdhModified    = `\Memory\Modified Page List Bytes`
	pdhFreeZero    = `\Memory\Free & Zero Page List Bytes`
)

// perfCounters wraps one PDH query shared by every collector, so a tick costs
// a single Collect call instead of one per collector.
type perfCounters struct {
	mu    sync.Mutex
	query *winapi.Query
	err   error
	ready bool
}

func newPerfCounters() *perfCounters {
	return &perfCounters{}
}

func (p *perfCounters) ensure() {
	if p.ready {
		return
	}
	p.ready = true

	paths := []string{
		pdhDiskRead, pdhDiskWrite, pdhDiskBusy, pdhCPUFreq, pdhQueueLen,
		pdhCacheBytes, pdhCommitted, pdhCommitLimit,
		pdhStandbyNorm, pdhStandbyRes, pdhStandbyCore, pdhModified, pdhFreeZero,
	}

	query, err := winapi.OpenQuery(paths)
	if err != nil {
		p.err = err
		return
	}

	// Rate counters return no value until PDH holds two samples.
	query.Collect()
	p.query = query
}

// Collect advances the counters. Call once per tick before reading values.
func (p *perfCounters) Collect() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensure()
	if p.query != nil {
		p.query.Collect()
	}
}

func (p *perfCounters) value(path string) (float64, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.query == nil {
		return 0, false
	}
	return p.query.Value(path)
}

func (p *perfCounters) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func (p *perfCounters) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.query != nil {
		p.query.Close()
		p.query = nil
	}
}
