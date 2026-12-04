package metrics

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

type AppMetricsFunc func() map[string]any

// RequireToken protects a handler with a bearer token. Use it whenever the
// metrics endpoint is reachable from an untrusted network.
func RequireToken(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := ""
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			got = strings.TrimSpace(auth[len("Bearer "):])
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func Handler(reg *Registry, appMetrics AppMetricsFunc) http.HandlerFunc {
	htmlTmpl := template.Must(template.New("metrics").Funcs(template.FuncMap{
		"humanBytes":  humanBytes,
		"humanDur":    humanDuration,
		"pct":         pct,
		"bar":         bar,
		"methodClass": methodClass,
		"sub":         func(a, b int) int { return a - b },
	}).Parse(metricsHTML))

	return func(w http.ResponseWriter, r *http.Request) {
		format := r.URL.Query().Get("format")
		if format == "html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			data := collectHTML(reg, appMetrics)
			htmlTmpl.Execute(w, data)
			return
		}
		if format == "json" {
			w.Header().Set("Content-Type", "application/json")
			data := collectJSON(reg, appMetrics)
			json.NewEncoder(w).Encode(data)
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		reg.RenderPrometheus(w)
		if appMetrics != nil {
			writeAppMetrics(w, appMetrics())
		}
	}
}

// ── HTML template data ─────────────────────────────────────────────

type routeRow struct {
	Method  string
	Path    string
	Type    string
	Handler string
	Count   int64
	AvgDur  string
}

type htmlData struct {
	AppName   string
	Version   string
	Env       string
	GoVersion string
	GoOS      string
	GoArch    string
	Uptime    string
	UptimeSec float64

	Goroutines  int
	NumCPU      int
	HeapAlloc   uint64
	HeapInuse   uint64
	HeapSys     uint64
	StackInuse  uint64
	GCCycles    uint32
	GCLastPause float64
	LastGC      string

	HTTPRequestsTotal int64
	HTTPInFlight      int64
	HTTP4xx           int64
	HTTP5xx           int64
	TotalDurationSec  float64
	AvgDurationSec    float64

	DBMaxOpen      int
	DBOpen         int
	DBInUse        int
	DBIdle         int
	DBWaitCount    int64
	DBWaitDuration float64

	CacheHits      int64
	CacheMisses    int64
	CacheHitPct    float64
	CacheSize      int64
	CacheEvictions int64

	LuaPoolSize int
	LuaPoolIdle int

	Routes []routeRow
}

// ── HTML template ───────────────────────────────────────────────────

const metricsHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="refresh" content="5">
<title>Turbine Metrics</title>
<style>
*,*::before,*::after{box-sizing:border-box;margin:0;padding:0}
:root{--bg:#0d1117;--card:#161b22;--border:#30363d;--text:#c9d1d9;--muted:#8b949e;--accent:#58a6ff;--green:#3fb950;--yellow:#d29922;--red:#f85149;--purple:#bc8cff}
body{background:var(--bg);color:var(--text);font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif;font-size:14px;line-height:1.5;padding:24px}
header{margin-bottom:24px}
header h1{font-size:24px;font-weight:600;color:#fff}
header .sub{color:var(--muted);font-size:13px;margin-top:2px}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(320px,1fr));gap:16px}
.full{grid-column:1/-1}
.card{background:var(--card);border:1px solid var(--border);border-radius:8px;padding:16px}
.card h2{font-size:13px;font-weight:600;text-transform:uppercase;letter-spacing:.05em;color:var(--muted);margin-bottom:12px}
.stat-row{display:flex;justify-content:space-between;padding:4px 0;border-bottom:1px solid rgba(48,54,61,.4)}
.stat-row:last-child{border-bottom:none}
.stat-label{color:var(--muted)}
.stat-value{font-family:'SF Mono','Cascadia Code','Fira Code','Consolas',monospace;color:#fff}
.stat-value.green{color:var(--green)}
.stat-value.yellow{color:var(--yellow)}
.stat-value.red{color:var(--red)}
.stat-value.accent{color:var(--accent)}
.stat-value.purple{color:var(--purple)}
.bar-wrap{height:6px;background:var(--border);border-radius:3px;margin-top:4px;overflow:hidden}
.bar-fill{height:100%;border-radius:3px;transition:width .3s ease}
.bar-fill.green{background:var(--green)}
.bar-fill.yellow{background:var(--yellow)}
.bar-fill.red{background:var(--red)}
.bar-fill.accent{background:var(--accent)}
.bar-fill.purple{background:var(--purple)}
.up{color:var(--green)}
.route-table{width:100%;border-collapse:collapse;font-size:13px;margin-top:4px}
.route-table th{text-align:left;color:var(--muted);font-weight:600;padding:6px 8px;border-bottom:1px solid var(--border)}
.route-table td{padding:6px 8px;border-bottom:1px solid rgba(48,54,61,.4);font-family:'SF Mono','Cascadia Code','Fira Code','Consolas',monospace;color:#fff}
.route-table tr:last-child td{border-bottom:none}
.route-table .count{text-align:right;font-variant-numeric:tabular-nums}
.method-badge{display:inline-block;padding:1px 6px;border-radius:3px;font-size:11px;font-weight:600;text-transform:uppercase}
.method-GET{background:rgba(63,185,80,.15);color:var(--green)}
.method-POST{background:rgba(88,166,255,.15);color:var(--accent)}
.method-PUT{background:rgba(188,140,255,.15);color:var(--purple)}
.method-PATCH{background:rgba(210,153,34,.15);color:var(--yellow)}
.method-DELETE{background:rgba(248,81,73,.15);color:var(--red)}
.method-HEAD{background:rgba(139,148,158,.15);color:var(--muted)}
.method-OPTIONS{background:rgba(139,148,158,.15);color:var(--muted)}
.label-go{color:var(--accent)}
.label-lua{color:var(--purple)}
</style>
</head>
<body>
<header>
<h1>Turbine Metrics</h1>
<div class="sub">{{.AppName}} v{{.Version}} · {{.Env}} · <span class="up">●</span> up {{.Uptime}}</div>
</header>
<div class="grid">

{{/* System */}}
<section class="card">
<h2>System</h2>
<div class="stat-row"><span class="stat-label">Go</span><span class="stat-value">{{.GoVersion}} {{.GoOS}}/{{.GoArch}}</span></div>
<div class="stat-row"><span class="stat-label">CPUs</span><span class="stat-value">{{.NumCPU}}</span></div>
<div class="stat-row"><span class="stat-label">Goroutines</span><span class="stat-value accent">{{.Goroutines}}</span></div>
</section>

{{/* Memory */}}
<section class="card">
<h2>Memory</h2>
<div class="stat-row"><span class="stat-label">Heap Alloc</span><span class="stat-value">{{humanBytes .HeapAlloc}}</span></div>
<div class="stat-row"><span class="stat-label">Heap Inuse</span><span class="stat-value">{{humanBytes .HeapInuse}}</span></div>
<div class="stat-row"><span class="stat-label">Heap Sys</span><span class="stat-value">{{humanBytes .HeapSys}}</span></div>
<div class="stat-row"><span class="stat-label">Stack Inuse</span><span class="stat-value">{{humanBytes .StackInuse}}</span></div>
{{if gt .HeapSys 0}}
<div class="stat-row"><span class="stat-label">Heap Usage</span><span class="stat-value">{{pct .HeapAlloc .HeapSys}}%</span></div>
<div class="bar-wrap"><div class="bar-fill {{bar .HeapAlloc .HeapSys}}" style="width:{{pct .HeapAlloc .HeapSys}}%"></div></div>
{{end}}
</section>

{{/* GC */}}
<section class="card">
<h2>GC</h2>
<div class="stat-row"><span class="stat-label">Cycles</span><span class="stat-value">{{.GCCycles}}</span></div>
<div class="stat-row"><span class="stat-label">Last Pause</span><span class="stat-value">{{printf "%.2f" .GCLastPause}} ms</span></div>
<div class="stat-row"><span class="stat-label">Since</span><span class="stat-value">{{.LastGC}}</span></div>
</section>

{{/* HTTP */}}
<section class="card">
<h2>HTTP</h2>
<div class="stat-row"><span class="stat-label">Total Requests</span><span class="stat-value accent">{{.HTTPRequestsTotal}}</span></div>
<div class="stat-row"><span class="stat-label">In Flight</span><span class="stat-value">{{.HTTPInFlight}}</span></div>
{{if gt .HTTP4xx 0}}<div class="stat-row"><span class="stat-label">4xx</span><span class="stat-value yellow">{{.HTTP4xx}}</span></div>{{end}}
{{if gt .HTTP5xx 0}}<div class="stat-row"><span class="stat-label">5xx</span><span class="stat-value red">{{.HTTP5xx}}</span></div>{{end}}
<div class="stat-row"><span class="stat-label">Total Duration</span><span class="stat-value">{{humanDur .TotalDurationSec}}</span></div>
{{if gt .HTTPRequestsTotal 0}}<div class="stat-row"><span class="stat-label">Avg Duration</span><span class="stat-value">{{printf "%.1f" .AvgDurationSec}} ms</span></div>{{end}}
</section>

{{/* DB */}}
{{if gt .DBMaxOpen 0}}
<section class="card">
<h2>Database</h2>
<div class="stat-row"><span class="stat-label">Open</span><span class="stat-value">{{.DBOpen}}</span></div>
<div class="stat-row"><span class="stat-label">In Use</span><span class="stat-value">{{.DBInUse}}</span></div>
<div class="stat-row"><span class="stat-label">Idle</span><span class="stat-value">{{.DBIdle}}</span></div>
<div class="stat-row"><span class="stat-label">Max Open</span><span class="stat-value">{{.DBMaxOpen}}</span></div>
<div class="stat-row"><span class="stat-label">Utilization</span><span class="stat-value">{{pct .DBOpen .DBMaxOpen}}%</span></div>
<div class="bar-wrap"><div class="bar-fill {{bar .DBOpen .DBMaxOpen}}" style="width:{{pct .DBOpen .DBMaxOpen}}%"></div></div>
<div class="stat-row"><span class="stat-label">Waits</span><span class="stat-value">{{.DBWaitCount}} ({{printf "%.1f" .DBWaitDuration}}s)</span></div>
</section>
{{end}}

{{/* Lua */}}
{{if gt .LuaPoolSize 0}}
<section class="card">
<h2>Lua VM Pool</h2>
<div class="stat-row"><span class="stat-label">Pool Size</span><span class="stat-value accent">{{.LuaPoolSize}}</span></div>
<div class="stat-row"><span class="stat-label">Idle</span><span class="stat-value green">{{.LuaPoolIdle}}</span></div>
<div class="stat-row"><span class="stat-label">In Use</span><span class="stat-value">{{sub .LuaPoolSize .LuaPoolIdle}}</span></div>
</section>
{{end}}

{{/* Cache */}}
{{if gt .CacheHits 0}}
<section class="card">
<h2>Cache</h2>
<div class="stat-row"><span class="stat-label">Hits</span><span class="stat-value green">{{.CacheHits}}</span></div>
<div class="stat-row"><span class="stat-label">Misses</span><span class="stat-value">{{.CacheMisses}}</span></div>
<div class="stat-row"><span class="stat-label">Hit Rate</span><span class="stat-value {{if ge .CacheHitPct 90}}green{{else if ge .CacheHitPct 70}}yellow{{else}}red{{end}}">{{printf "%.1f" .CacheHitPct}}%</span></div>
<div class="bar-wrap"><div class="bar-fill {{if ge .CacheHitPct 90}}green{{else if ge .CacheHitPct 70}}yellow{{else}}red{{end}}" style="width:{{printf "%.0f" .CacheHitPct}}%"></div></div>
<div class="stat-row"><span class="stat-label">Evictions</span><span class="stat-value">{{.CacheEvictions}}</span></div>
</section>
{{end}}

{{/* Routes */}}
{{if .Routes}}
<section class="card full">
<h2>Routes</h2>
<table class="route-table">
<thead><tr><th>Method</th><th>Path</th><th>Handler</th><th>Type</th><th class="count">Requests</th><th class="count">Avg</th></tr></thead>
<tbody>
{{range $i, $r := .Routes}}
<tr><td><span class="method-badge method-{{$r.Method}}">{{$r.Method}}</span></td><td>{{$r.Path}}</td><td>{{$r.Handler}}</td><td class="label-{{$r.Type}}">{{$r.Type}}</td><td class="count">{{$r.Count}}</td><td class="count">{{$r.AvgDur}}</td></tr>
{{end}}
</tbody>
</table>
</section>
{{end}}

</div>
</body>
</html>`

// ── template helpers ───────────────────────────────────────────────

func humanBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return strconv.FormatUint(b, 10) + " B"
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

func humanDuration(sec float64) string {
	d := time.Duration(sec * float64(time.Second))
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	secs := int(d.Seconds()) % 60
	var parts []string
	if days > 0 {
		parts = append(parts, strconv.Itoa(days)+"d")
	}
	if hours > 0 {
		parts = append(parts, strconv.Itoa(hours)+"h")
	}
	if mins > 0 {
		parts = append(parts, strconv.Itoa(mins)+"m")
	}
	parts = append(parts, strconv.Itoa(secs)+"s")
	return strings.Join(parts, " ")
}

func pct(a, b any) string {
	af := toFloat64(a)
	bf := toFloat64(b)
	if bf == 0 {
		return "0"
	}
	return strconv.Itoa(int(af / bf * 100))
}

func bar(a, b any) string {
	af := toFloat64(a)
	bf := toFloat64(b)
	if bf == 0 {
		return "green"
	}
	r := af / bf
	switch {
	case r < 0.6:
		return "green"
	case r < 0.85:
		return "yellow"
	default:
		return "red"
	}
}

func toFloat64(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case uint64:
		return float64(n)
	case float64:
		return n
	default:
		return 0
	}
}

func methodClass(m string) string {
	return "method-" + m
}

// ── data collection ────────────────────────────────────────────────

func collectHTML(reg *Registry, appMetrics AppMetricsFunc) htmlData {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	uptimeSec := time.Since(startTime).Seconds()

	d := htmlData{
		AppName:     "turbine",
		Version:     "dev",
		Env:         "development",
		GoVersion:   runtime.Version(),
		GoOS:        runtime.GOOS,
		GoArch:      runtime.GOARCH,
		Uptime:      humanDuration(uptimeSec),
		UptimeSec:   uptimeSec,
		Goroutines:  runtime.NumGoroutine(),
		NumCPU:      runtime.NumCPU(),
		HeapAlloc:   mem.Alloc,
		HeapInuse:   mem.HeapInuse,
		HeapSys:     mem.HeapSys,
		StackInuse:  mem.StackInuse,
		GCCycles:    mem.NumGC,
		GCLastPause: float64(mem.PauseNs[(mem.NumGC+255)%256]) / 1e6,
	}

	if mem.LastGC > 0 {
		d.LastGC = humanDuration(time.Since(time.Unix(0, int64(mem.LastGC))).Seconds())
	} else {
		d.LastGC = "never"
	}

	// ── HTTP requests counter ──
	c := reg.CounterByName("http_requests_total")
	if c != nil {
		d.HTTPRequestsTotal = c.Total()
		// extract per-route counts + error totals
		routeCounts := make(map[string]int64)
		for labels, val := range c.SnapshotValues() {
			// labels: "method,path,status"
			parts := strings.SplitN(labels, ",", 3)
			if len(parts) != 3 {
				continue
			}
			method, path, status := parts[0], parts[1], parts[2]
			// track 4xx/5xx
			statusCode := statusCodeFromText(status)
			if statusCode >= 400 && statusCode < 500 {
				d.HTTP4xx += val
			} else if statusCode >= 500 {
				d.HTTP5xx += val
			}
			// aggregate by method+path
			key := method + " " + path
			routeCounts[key] += val
		}

		// build route rows from app metrics + counter data
		routeMap := make(map[string]*routeRow)
		if appMetrics != nil {
			extra := appMetrics()
			if routes, ok := extra["routes"].([]map[string]any); ok {
				for _, r := range routes {
					key := r["method"].(string) + " " + r["pattern"].(string)
					handler, _ := r["handler"].(string)
					rtype, _ := r["type"].(string)
					routeMap[key] = &routeRow{
						Method:  r["method"].(string),
						Path:    r["pattern"].(string),
						Type:    rtype,
						Handler: handler,
					}
				}
			}
			// populate app-level fields
			d.AppName = stringVal(extra, "app_name", d.AppName)
			d.Version = stringVal(extra, "app_version", d.Version)
			d.Env = stringVal(extra, "app_env", d.Env)

			if db, ok := extra["db"].(map[string]any); ok {
				d.DBMaxOpen = intVal(db, "max_open")
				d.DBOpen = intVal(db, "open")
				d.DBInUse = intVal(db, "in_use")
				d.DBIdle = intVal(db, "idle")
				d.DBWaitCount = int64Val(db, "wait_count")
				d.DBWaitDuration = float64Val(db, "wait_duration_sec")
			}

			if cache, ok := extra["cache"].(map[string]any); ok {
				d.CacheHits = int64Val(cache, "hits")
				d.CacheMisses = int64Val(cache, "misses")
				hits := float64(d.CacheHits)
				misses := float64(d.CacheMisses)
				if hits+misses > 0 {
					d.CacheHitPct = hits / (hits + misses) * 100
				}
				d.CacheSize = int64Val(cache, "size")
				d.CacheEvictions = int64Val(cache, "evictions")
			}

			if lua, ok := extra["lua"].(map[string]any); ok {
				d.LuaPoolSize = intVal(lua, "pool_size")
				d.LuaPoolIdle = intVal(lua, "pool_idle")
			}
		}

		// merge counter counts + duration into route rows
		h := reg.HistogramByName("http_request_duration_seconds")
		routeDur := make(map[string]float64)
		routeDurCount := make(map[string]int64)
		if h != nil {
			for labels, sv := range h.SnapshotValues() {
				parts := strings.SplitN(labels, ",", 2)
				if len(parts) != 2 {
					continue
				}
				key := parts[0] + " " + parts[1]
				routeDur[key] += sv.Sum
				routeDurCount[key] += sv.Count
				d.TotalDurationSec += sv.Sum
			}
		}

		// emit sorted route rows
		keys := make([]string, 0, len(routeMap))
		for k := range routeMap {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			row := routeMap[k]
			row.Count = routeCounts[k]
			if cnt := routeDurCount[k]; cnt > 0 {
				ms := routeDur[k] / float64(cnt) * 1000
				if ms < 1 {
					row.AvgDur = fmt.Sprintf("%.1fµs", ms*1000)
				} else {
					row.AvgDur = fmt.Sprintf("%.1fms", ms)
				}
			} else {
				row.AvgDur = "-"
			}
			d.Routes = append(d.Routes, *row)
		}
	}

	// ── HTTP in-flight gauge ──
	g := reg.GaugeByName("http_requests_in_flight")
	if g != nil {
		for _, v := range g.SnapshotValues() {
			d.HTTPInFlight += v
		}
	}

	// compute average
	if d.HTTPRequestsTotal > 0 {
		d.AvgDurationSec = d.TotalDurationSec / float64(d.HTTPRequestsTotal) * 1000
	}

	return d
}

// ── extract helpers ────────────────────────────────────────────────

func stringVal(m map[string]any, key, def string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return def
}

func intVal(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int64:
		return int(v)
	case int:
		return v
	}
	return 0
}

func int64Val(m map[string]any, key string) int64 {
	switch v := m[key].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

func float64Val(m map[string]any, key string) float64 {
	v, _ := m[key].(float64)
	return v
}

func statusCodeFromText(s string) int {
	switch s {
	case "OK":
		return 200
	case "Created":
		return 201
	case "No Content":
		return 204
	case "Not Found":
		return 404
	case "Bad Request":
		return 400
	case "Unauthorized":
		return 401
	case "Forbidden":
		return 403
	case "Internal Server Error":
		return 500
	case "Service Unavailable":
		return 503
	default:
		return 0
	}
}

// ── Prometheus text output ─────────────────────────────────────────

func writeAppMetrics(w http.ResponseWriter, extra map[string]any) {
	writeGauge := func(name, help string, val float64, labels ...string) {
		if len(labels) == 0 {
			w.Write([]byte("# HELP turbine_" + name + " " + help + "\n"))
			w.Write([]byte("# TYPE turbine_" + name + " gauge\n"))
			w.Write([]byte("turbine_" + name + " " + formatFloat(val) + "\n"))
			return
		}
		w.Write([]byte("# HELP turbine_" + name + " " + help + "\n"))
		w.Write([]byte("# TYPE turbine_" + name + " gauge\n"))
		w.Write([]byte("turbine_" + name + "{" + labels[0] + "} " + formatFloat(val) + "\n"))
	}

	collected := collectRuntime()
	for k, v := range collected {
		writeGauge(k, v.help, v.val, v.labels...)
	}

	if extra != nil {
		writeNestedGauges(w, "db_connections", extra, "db")
		writeNestedGauges(w, "lua_pool", extra, "lua")
		writeNestedGauges(w, "cache", extra, "cache")
		writeNestedGauges(w, "http", extra, "http")
	}
}

type runtimeMetric struct {
	help   string
	val    float64
	labels []string
}

func collectRuntime() map[string]runtimeMetric {
	m := make(map[string]runtimeMetric)

	m["build_info"] = runtimeMetric{
		help: "Build metadata",
		val:  1,
		labels: []string{
			"go_version=\"" + runtime.Version() + "\"",
			"go_os=\"" + runtime.GOOS + "\"",
			"go_arch=\"" + runtime.GOARCH + "\"",
		},
	}

	m["uptime_seconds"] = runtimeMetric{
		help: "Server uptime in seconds",
		val:  time.Since(startTime).Seconds(),
	}

	m["goroutines"] = runtimeMetric{
		help: "Number of goroutines",
		val:  float64(runtime.NumGoroutine()),
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	m["mem_alloc_bytes"] = runtimeMetric{help: "Current heap allocation", val: float64(mem.Alloc)}
	m["mem_heap_inuse_bytes"] = runtimeMetric{help: "Heap memory in use", val: float64(mem.HeapInuse)}
	m["mem_stack_inuse_bytes"] = runtimeMetric{help: "Stack memory in use", val: float64(mem.StackInuse)}
	m["mem_gc_cycles_total"] = runtimeMetric{help: "Total GC cycles", val: float64(mem.NumGC)}

	m["gc_duration_seconds"] = runtimeMetric{
		help: "GC pause duration in seconds",
		val:  float64(mem.PauseNs[(mem.NumGC+255)%256]) / 1e9,
	}

	return m
}

func writeNestedGauges(w http.ResponseWriter, prefix string, data map[string]any, category string) {
	cat, ok := data[category].(map[string]any)
	if !ok {
		return
	}
	w.Write([]byte("# HELP turbine_" + prefix + " " + category + " subsystem\n"))
	w.Write([]byte("# TYPE turbine_" + prefix + " gauge\n"))
	for k, v := range cat {
		switch val := v.(type) {
		case float64:
			w.Write([]byte("turbine_" + prefix + "{metric=\"" + k + "\"} " + formatFloat(val) + "\n"))
		case int64:
			w.Write([]byte("turbine_" + prefix + "{metric=\"" + k + "\"} " + formatFloat(float64(val)) + "\n"))
		case int:
			w.Write([]byte("turbine_" + prefix + "{metric=\"" + k + "\"} " + formatFloat(float64(val)) + "\n"))
		}
	}
}

func collectJSON(reg *Registry, appMetrics AppMetricsFunc) map[string]any {
	result := make(map[string]any)

	result["build"] = map[string]any{
		"go_version": runtime.Version(),
		"go_os":      runtime.GOOS,
		"go_arch":    runtime.GOARCH,
	}

	result["uptime_seconds"] = time.Since(startTime).Seconds()

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	result["runtime"] = map[string]any{
		"goroutines":        runtime.NumGoroutine(),
		"heap_alloc_bytes":  mem.Alloc,
		"heap_inuse_bytes":  mem.HeapInuse,
		"stack_inuse_bytes": mem.StackInuse,
		"gc_cycles_total":   mem.NumGC,
		"gc_last_pause_sec": float64(mem.PauseNs[(mem.NumGC+255)%256]) / 1e9,
	}

	if appMetrics != nil {
		extra := appMetrics()
		for k, v := range extra {
			result[k] = v
		}
	}

	return result
}

var startTime = time.Now()
