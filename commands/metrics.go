package commands

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Metrics struct {
	startedAt   time.Time
	connections atomic.Int64
	commands    atomic.Int64
	mu          sync.Mutex
	cmdCounts   map[string]int64
}

var metrics = &Metrics{
	startedAt: time.Now(),
	cmdCounts: map[string]int64{},
}

func TrackConnection() {
	metrics.connections.Add(1)
}

func TrackCommand(cmd string) {
	cmd = strings.TrimSpace(strings.ToLower(cmd))
	if cmd == "" {
		return
	}
	if i := strings.IndexByte(cmd, ' '); i > 0 {
		cmd = cmd[:i]
	}
	if cmd == "sudo" {
		cmd = "sudo-hire-me"
	}
	metrics.commands.Add(1)
	metrics.mu.Lock()
	metrics.cmdCounts[cmd]++
	metrics.mu.Unlock()
}

func MetricsSummary() string {
	metrics.mu.Lock()
	type kv struct {
		k string
		v int64
	}
	var kvs []kv
	for k, v := range metrics.cmdCounts {
		kvs = append(kvs, kv{k, v})
	}
	metrics.mu.Unlock()
	sort.Slice(kvs, func(i, j int) bool { return kvs[i].v > kvs[j].v })
	var top []string
	for i, kv := range kvs {
		if i >= 5 {
			break
		}
		top = append(top, fmt.Sprintf("%s=%d", kv.k, kv.v))
	}
	uptime := time.Since(metrics.startedAt).Round(time.Second)
	return fmt.Sprintf("uptime=%s connections=%d commands=%d top=[%s]",
		uptime, metrics.connections.Load(), metrics.commands.Load(), strings.Join(top, ", "))
}
