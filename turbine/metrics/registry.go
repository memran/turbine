package metrics

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

type counterKey struct {
	name   string
	labels string
}

// labelSeparator joins label values in map keys. NUL cannot appear in HTTP
// paths, so values containing commas no longer collide or split incorrectly.
const labelSeparator = "\x00"

type Counter struct {
	name   string
	help   string
	labels []string
	mu     sync.Mutex
	values map[counterKey]int64
}

func (c *Counter) With(labelValues ...string) *counterHandle {
	k := c.key(labelValues)
	return &counterHandle{c: c, key: k}
}

func (c *Counter) key(labelValues []string) counterKey {
	if len(c.labels) == 0 {
		return counterKey{name: c.name}
	}
	return counterKey{name: c.name, labels: strings.Join(labelValues, labelSeparator)}
}

type counterHandle struct {
	c   *Counter
	key counterKey
}

func (h *counterHandle) Inc() { h.Add(1) }
func (h *counterHandle) Add(n int64) {
	h.c.mu.Lock()
	h.c.values[h.key] += n
	h.c.mu.Unlock()
}

type Gauge struct {
	name   string
	help   string
	labels []string
	mu     sync.Mutex
	values map[counterKey]int64
}

func (c *Counter) SnapshotValues() map[string]int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := make(map[string]int64, len(c.values))
	for k, v := range c.values {
		m[k.labels] = v
	}
	return m
}

func (c *Counter) Total() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var total int64
	for _, v := range c.values {
		total += v
	}
	return total
}

func (g *Gauge) With(labelValues ...string) *gaugeHandle {
	return &gaugeHandle{g: g, key: g.key(labelValues)}
}

func (g *Gauge) key(labelValues []string) counterKey {
	if len(g.labels) == 0 {
		return counterKey{name: g.name}
	}
	return counterKey{name: g.name, labels: strings.Join(labelValues, labelSeparator)}
}

type gaugeHandle struct {
	g   *Gauge
	key counterKey
}

func (h *gaugeHandle) Inc() { h.Add(1) }
func (h *gaugeHandle) Dec() { h.Add(-1) }
func (h *gaugeHandle) Add(n int64) {
	h.g.mu.Lock()
	h.g.values[h.key] += n
	h.g.mu.Unlock()
}
func (h *gaugeHandle) Set(n int64) {
	h.g.mu.Lock()
	h.g.values[h.key] = n
	h.g.mu.Unlock()
}

func (g *Gauge) SnapshotValues() map[string]int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	m := make(map[string]int64, len(g.values))
	for k, v := range g.values {
		m[k.labels] = v
	}
	return m
}

type histoKey struct {
	name   string
	labels string
}
type histoVals struct {
	buckets []int64
	sum     float64
	count   int64
}

type Histogram struct {
	name    string
	help    string
	labels  []string
	buckets []float64
	mu      sync.Mutex
	values  map[histoKey]*histoVals
}

func NewHistogram(name, help string, buckets []float64, labels ...string) *Histogram {
	if len(buckets) == 0 {
		buckets = defaultBuckets
	}
	return &Histogram{
		name: name, help: help, labels: labels, buckets: buckets,
		values: make(map[histoKey]*histoVals),
	}
}

var defaultBuckets = []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 5}

func (h *Histogram) With(labelValues ...string) *histogramHandle {
	return &histogramHandle{h: h, key: h.key(labelValues)}
}

func (h *Histogram) key(labelValues []string) histoKey {
	if len(h.labels) == 0 {
		return histoKey{name: h.name}
	}
	return histoKey{name: h.name, labels: strings.Join(labelValues, labelSeparator)}
}

type histogramHandle struct {
	h   *Histogram
	key histoKey
}

func (h *histogramHandle) Observe(val float64) {
	h.h.mu.Lock()
	v, ok := h.h.values[h.key]
	if !ok {
		v = &histoVals{buckets: make([]int64, len(h.h.buckets))}
		h.h.values[h.key] = v
	}
	v.count++
	v.sum += val
	for i, b := range h.h.buckets {
		if val <= b {
			v.buckets[i]++
		}
	}
	h.h.mu.Unlock()
}

func (h *Histogram) SnapshotValues() map[string]struct {
	Buckets []int64
	Sum     float64
	Count   int64
} {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := make(map[string]struct {
		Buckets []int64
		Sum     float64
		Count   int64
	}, len(h.values))
	for k, v := range h.values {
		b := make([]int64, len(v.buckets))
		copy(b, v.buckets)
		m[k.labels] = struct {
			Buckets []int64
			Sum     float64
			Count   int64
		}{Buckets: b, Sum: v.sum, Count: v.count}
	}
	return m
}

type Registry struct {
	counters   map[string]*Counter
	gauges     map[string]*Gauge
	histograms map[string]*Histogram
	mu         sync.RWMutex
	prefix     string
	startup    map[string]string
}

func NewRegistry() *Registry {
	return &Registry{
		counters:   make(map[string]*Counter),
		gauges:     make(map[string]*Gauge),
		histograms: make(map[string]*Histogram),
		prefix:     "turbine_",
		startup:    make(map[string]string),
	}
}

func (r *Registry) SetStartupInfo(key, value string) {
	r.mu.Lock()
	r.startup[key] = value
	r.mu.Unlock()
}

func (r *Registry) Counter(name, help string, labels ...string) *Counter {
	c := &Counter{
		name: r.prefix + name, help: help, labels: labels,
		values: make(map[counterKey]int64),
	}
	r.mu.Lock()
	r.counters[c.name] = c
	r.mu.Unlock()
	return c
}

func (r *Registry) Gauge(name, help string, labels ...string) *Gauge {
	g := &Gauge{
		name: r.prefix + name, help: help, labels: labels,
		values: make(map[counterKey]int64),
	}
	r.mu.Lock()
	r.gauges[g.name] = g
	r.mu.Unlock()
	return g
}

func (r *Registry) CounterByName(name string) *Counter {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.counters[r.prefix+name]
}

func (r *Registry) GaugeByName(name string) *Gauge {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.gauges[r.prefix+name]
}

func (r *Registry) HistogramByName(name string) *Histogram {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.histograms[r.prefix+name]
}

func (r *Registry) Histogram(name, help string, buckets []float64, labels ...string) *Histogram {
	h := NewHistogram(r.prefix+name, help, buckets, labels...)
	r.mu.Lock()
	r.histograms[h.name] = h
	r.mu.Unlock()
	return h
}

func (r *Registry) RenderPrometheus(w io.Writer) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for k, v := range r.startup {
		name := r.prefix + k
		fmt.Fprintf(w, "# HELP %s %s\n", name, v)
		fmt.Fprintf(w, "# TYPE %s gauge\n", name)
		fmt.Fprintf(w, "%s 1\n", name)
	}

	for _, c := range r.counters {
		fmt.Fprintf(w, "# HELP %s %s\n", c.name, c.help)
		fmt.Fprintf(w, "# TYPE %s counter\n", c.name)
		c.mu.Lock()
		keys := sortedCounterKeys(c.values)
		for _, k := range keys {
			r.writeWithLabels(w, c.name, c.labels, k.labels, float64(c.values[k]))
		}
		c.mu.Unlock()
	}

	for _, g := range r.gauges {
		fmt.Fprintf(w, "# HELP %s %s\n", g.name, g.help)
		fmt.Fprintf(w, "# TYPE %s gauge\n", g.name)
		g.mu.Lock()
		keys := sortedCounterKeys(g.values)
		for _, k := range keys {
			r.writeWithLabels(w, g.name, g.labels, k.labels, float64(g.values[k]))
		}
		g.mu.Unlock()
	}

	for _, h := range r.histograms {
		fmt.Fprintf(w, "# HELP %s %s\n", h.name, h.help)
		fmt.Fprintf(w, "# TYPE %s histogram\n", h.name)
		h.mu.Lock()
		hkeys := sortedHistoKeys(h.values)
		for _, hk := range hkeys {
			v := h.values[hk]
			ls := r.labelStr(h.labels, hk.labels)
			for bi, b := range h.buckets {
				fmt.Fprintf(w, "%s_bucket{%sle=\"%s\"} %d\n", h.name, ls, formatFloat(b), v.buckets[bi])
			}
			fmt.Fprintf(w, "%s_bucket{%sle=\"+Inf\"} %d\n", h.name, ls, v.count)
			fmt.Fprintf(w, "%s_sum{%s} %g\n", h.name, ls, v.sum)
			fmt.Fprintf(w, "%s_count{%s} %d\n", h.name, ls, v.count)
		}
		h.mu.Unlock()
	}
}

func (r *Registry) writeWithLabels(w io.Writer, name string, labelNames []string, labelValues string, val float64) {
	if len(labelNames) == 0 {
		fmt.Fprintf(w, "%s %g\n", name, val)
		return
	}
	vals := strings.Split(labelValues, labelSeparator)
	fmt.Fprintf(w, "%s{", name)
	for i, n := range labelNames {
		if i > 0 {
			fmt.Fprint(w, ",")
		}
		v := ""
		if i < len(vals) {
			v = vals[i]
		}
		fmt.Fprintf(w, "%s=%q", n, v)
	}
	fmt.Fprintf(w, "} %g\n", val)
}

func (r *Registry) labelStr(names []string, values string) string {
	vals := strings.Split(values, labelSeparator)
	var b strings.Builder
	for i, n := range names {
		if i > 0 {
			b.WriteByte(',')
		}
		v := ""
		if i < len(vals) {
			v = vals[i]
		}
		fmt.Fprintf(&b, "%s=%q", n, v)
	}
	return b.String()
}

func sortedCounterKeys(m map[counterKey]int64) []counterKey {
	keys := make([]counterKey, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].name != keys[j].name {
			return keys[i].name < keys[j].name
		}
		return keys[i].labels < keys[j].labels
	})
	return keys
}

func sortedHistoKeys(m map[histoKey]*histoVals) []histoKey {
	keys := make([]histoKey, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].name != keys[j].name {
			return keys[i].name < keys[j].name
		}
		return keys[i].labels < keys[j].labels
	})
	return keys
}

func formatFloat(f float64) string {
	if f == float64(int64(f)) {
		return fmt.Sprintf("%d", int64(f))
	}
	return fmt.Sprintf("%g", f)
}
