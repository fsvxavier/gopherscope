// File reference.go holds the healthy reference service: a paced request loop with JSON encoding, a bounded connection pool, a
// bounded cache and workers that stop with their context. It has no planted defect, so every detector must stay quiet on it at
// high and critical severity (BE-F4-006; PRJ-11). It is registered as a sample without markers.

package reference

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// Shape of the service. The numbers are fixed so that every session does the same work (PRJ-11).
const (
	workers  = 4
	poolSize = 4
	cacheMax = 256
	batch    = 40
	tick     = time.Millisecond
)

// request is the payload of one simulated call. Its JSON is encoded and decoded on every call, as a handler does.
type request struct {
	ID    int      `json:"id"`
	Name  string   `json:"name"`
	Tags  []string `json:"tags"`
	Score []int    `json:"score"`
}

// cache keeps at most cacheMax encoded responses and drops the oldest key when it is full.
type cache struct {
	mu    sync.Mutex
	items map[int][]byte
	order []int
}

// put stores v under k and evicts the oldest entry when the cache is full, so its size never passes cacheMax.
func (c *cache) put(k int, v []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.items[k]; !ok {
		c.order = append(c.order, k)
	}
	c.items[k] = v
	if len(c.order) > cacheMax {
		delete(c.items, c.order[0])
		c.order = c.order[1:]
	}
}

// pool bounds the number of calls in flight: a call takes a token and gives it back when done.
type pool chan struct{}

// handle does one simulated call: it takes a pool token, encodes the request, caches the response, and decodes it back.
func handle(ctx context.Context, p pool, c *cache, id int) error {
	select {
	case p <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-p }()
	req := request{ID: id, Name: "item", Tags: []string{"a", "b"}, Score: []int{id, id + 1, id + 2}}
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	c.put(id%cacheMax, b)
	var back request
	return json.Unmarshal(b, &back)
}

// worker runs batch calls on every tick until ctx ends. The ticker keeps the load fixed: between two ticks it is idle.
func worker(ctx context.Context, p pool, c *cache, seed int) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for i := 0; i < batch; i++ {
				if err := handle(ctx, p, c, seed+n*batch+i); err != nil {
					return
				}
			}
		}
	}
}

// Run serves the load until ctx ends: workers start, handle their batches on each tick, and Run returns only after every worker has
// stopped (RFC-0004 §5 R6 is not triggered: each worker parks on its ticker between batches).
func Run(ctx context.Context) {
	p := make(pool, poolSize)
	c := &cache{items: make(map[int][]byte, cacheMax)}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			worker(ctx, p, c, seed*1_000_000)
		}(w)
	}
	wg.Wait()
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "reference",
		Run:    Run,
		Fixed:  Run,
		Source: "internal/testprog/reference/reference.go",
	})
}
