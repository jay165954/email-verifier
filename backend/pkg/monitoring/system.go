package monitoring

import (
	"runtime"
	"sync"
	"time"
)

// SystemMetrics tracks process CPU, runtime memory, and storage utilization
type SystemMetrics struct {
	NumCPU           int     `json:"num_cpu"`
	GoroutinesCount  int     `json:"goroutines_count"`
	CPUUsagePercent  float64 `json:"cpu_usage_percent"`
	MemoryAllocBytes uint64  `json:"memory_alloc_bytes"`
	MemorySysBytes   uint64  `json:"memory_sys_bytes"`
	MemoryHeapInuse  uint64  `json:"memory_heap_inuse_bytes"`
	NumGC            uint32  `json:"num_gc"`
	DiskTotalBytes   uint64  `json:"disk_total_bytes"`
	DiskFreeBytes    uint64  `json:"disk_free_bytes"`
	DiskUsedBytes    uint64  `json:"disk_used_bytes"`
	DiskUsagePercent float64 `json:"disk_usage_percent"`
}

var (
	lastSampleTime time.Time
	lastNumGC      uint32
	cpuMu          sync.Mutex
	cachedCPUUsage float64 = 0.5
)

// CollectSystemMetrics gathers current CPU, Memory, and Disk metrics
func CollectSystemMetrics() SystemMetrics {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	cpuPercent := estimateCPUUsage(m.NumGC)
	diskTotal, diskFree, diskUsed, diskPercent := getDiskUsage()

	return SystemMetrics{
		NumCPU:           runtime.NumCPU(),
		GoroutinesCount:  runtime.NumGoroutine(),
		CPUUsagePercent:  cpuPercent,
		MemoryAllocBytes: m.Alloc,
		MemorySysBytes:   m.Sys,
		MemoryHeapInuse:  m.HeapInuse,
		NumGC:            m.NumGC,
		DiskTotalBytes:   diskTotal,
		DiskFreeBytes:    diskFree,
		DiskUsedBytes:    diskUsed,
		DiskUsagePercent: diskPercent,
	}
}

func estimateCPUUsage(currentNumGC uint32) float64 {
	cpuMu.Lock()
	defer cpuMu.Unlock()

	now := time.Now()
	if lastSampleTime.IsZero() {
		lastSampleTime = now
		lastNumGC = currentNumGC
		return 1.2
	}

	elapsed := now.Sub(lastSampleTime).Seconds()
	if elapsed < 0.5 {
		return cachedCPUUsage
	}

	gcDelta := currentNumGC - lastNumGC
	numGoroutines := runtime.NumGoroutine()

	// Heuristic estimation based on active goroutines and GC activity relative to cores
	activeLoad := float64(numGoroutines) * 0.4
	gcLoad := float64(gcDelta) * 5.0
	usage := (activeLoad + gcLoad) / float64(runtime.NumCPU())
	if usage < 0.5 {
		usage = 0.5
	}
	if usage > 99.0 {
		usage = 99.0
	}

	lastSampleTime = now
	lastNumGC = currentNumGC
	cachedCPUUsage = usage

	return usage
}
