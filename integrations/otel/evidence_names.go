// File evidence_names.go holds the closed list of the evidence that the gauges of RFC-0014 §5 R14 record: pairs of finding code and
// evidence metric, with the unit of the pair and whether its literal carries the Threshold key. It is written by hand (RFC-0014 §5 R14
// regra 1, option c of 2026-11-30) and checked against the detectors by internal/archtest/evidence_list_test.go. An entry without a
// recorded profile or case that emits it carries a line "// unverified: <reason>" above it.

package otelscope

// evidenceEntry is one pair of the closed list (RFC-0014 §5 R14 regra 1): the finding code, the evidence metric, its unit and whether
// the evidence literal sets Threshold.
type evidenceEntry struct {
	code, metric, unit string
	threshold          bool
}

// evidenceNames is the closed list of R14 regra 1. A pair outside it records nothing.
var evidenceNames = []evidenceEntry{
	{"conc.mutex_contention", "wait_ratio", "ratio", true},
	{"conc.mutex_contention", "delay", "nanoseconds", false},
	{"conc.mutex_contention", "contentions", "count", false},
	{"conc.mutex_contention", "avg_wait", "nanoseconds", false},
	// unverified: nenhum perfil, dump ou trace gravado dispara o ramo runtime_lock, nem com limiar 0
	{"conc.mutex_contention", "runtime_lock_delay", "nanoseconds", false},
	// unverified: o espera por goroutine (waitersOf) precisa de goroutine em espera por mutex num dump gravado; nenhum dump gravado tem, nem com limiar 0
	{"conc.mutex_contention", "waiter", "nanoseconds", false},
	{"conc.channel_block", "wait_ratio", "ratio", true},
	{"conc.channel_block", "delay", "nanoseconds", false},
	{"conc.goroutine_leak", "leaked_goroutines", "count", false},
	{"conc.goroutine_leak", "growth", "count", true},
	{"conc.goroutine_leak", "goroutines_first", "count", false},
	{"conc.goroutine_leak", "goroutines_second", "count", false},
	{"conc.goroutine_leak", "goroutines", "count", true},
	{"conc.deadlock", "stuck_fraction", "ratio", true},
	{"conc.deadlock", "stuck_goroutines", "count", true},
	{"conc.thread_creation", "threadcreate_total", "count", true},
	{"conc.thread_creation", "gomaxprocs", "count", false},
	// unverified: nenhum perfil gravado do cobaia de cpu.busy_loop dispara a regra, nem com o limiar padrão nem com limiar 0
	{"cpu.busy_loop", "core_fraction", "ratio", true},
	{"cpu.gc_pressure", "gc_share", "ratio", true},
	{"cpu.gc_pressure", "malloc_share", "ratio", false},
	{"cpu.gc_pressure", "allocator", "ratio", false},
	{"cpu.gc_pressure", "alloc_space_top", "bytes", false},
	{"cpu.gc_pressure", "alloc_space_top_share", "ratio", false},
	{"cpu.serialization", "share", "ratio", true},
	{"cpu.serialization", "reflect_share", "ratio", false},
	{"cpu.regex_compile", "share", "ratio", true},
	{"cpu.logging", "share", "ratio", true},
	{"cpu.hot_path", "flat_share", "ratio", true},
	{"cpu.hot_path", "cum_share", "ratio", true},
	{"mem.alloc_churn", "alloc_space", "bytes", true},
	{"mem.alloc_churn", "alloc_share", "ratio", true},
	{"mem.alloc_churn", "retained_ratio", "ratio", true},
	{"mem.string_concat", "alloc_objects", "count", true},
	{"mem.read_all", "alloc_space", "bytes", true},
	{"mem.read_all", "avg_object_bytes", "bytes", true},
	{"mem.read_all", "alloc_objects", "count", false},
	{"mem.heap_escape", "alloc_objects", "count", true},
	{"mem.heap_escape", "avg_object_bytes", "bytes", true},
	{"mem.leak", "inuse_growth", "bytes", true},
	{"mem.leak", "growth_ratio", "ratio", true},
	{"mem.leak", "inuse_first", "bytes", false},
	{"mem.leak", "inuse_second", "bytes", false},
	{"mem.leak", "bytes_per_minute", "bytes", false},
	// unverified: o ramo de retenção precisa de um par de perfis heap com a retenção da regra; nenhum par gravado a dispara, nem com limiar 0
	{"mem.leak", "inuse_retained", "bytes", false},
	{"rt.gc_latency", "gc_time_share", "ratio", true},
	{"rt.gc_latency", "gc_assist_share", "ratio", true},
	{"conc.low_parallelism", "idle_share", "ratio", false},
	{"conc.low_parallelism", "utilization", "ratio", true},
	{"conc.low_parallelism", "wait_share", "ratio", true},
	{"rt.sched_latency", "runnable_wait_p99", "nanoseconds", true},
	{"rt.sched_latency", "runnable_wait_p50", "nanoseconds", false},
	{"rt.sched_latency", "runnable_wait_max", "nanoseconds", false},
	{"rt.sched_latency", "gomaxprocs", "count", false},
	{"io.slow_external_call", "waiting_goroutines", "count", true},
	// unverified: o tempo de espera do grupo (wait_minutes) não passa do mínimo nos dumps gravados de httppool e slowhttp, nem com limiar 0
	{"io.slow_external_call", "wait_minutes", "count", true},
	{"io.slow_external_call", "growth", "count", false},
	{"io.n_plus_one", "sql_share", "ratio", true},
	{"io.n_plus_one", "sql_total_share", "ratio", true},
	{"io.conn_pool_starvation", "waiting_goroutines", "count", true},
	// unverified: nenhum perfil ou dump gravado de io.conn_pool_starvation tem o bloqueio do pool (o cobaia sqlpool não tem dump gravado), nem com limiar 0
	{"io.conn_pool_starvation", "block_delay", "nanoseconds", false},
}
