// File labeled.go holds the labelled variant of the hotpath sample: the same loop run by goroutines that carry a pprof label, so a test can
// tell groups of samples apart in the profile (RFC-0014 §5 R10). It is apart from main.go so that the marked line of main.go does not move.

package hotpath

import (
	"context"
	"runtime/pprof"
	"sync"
)

// RunLabeled runs the defective version in workers goroutines at once, each inside pprof.Do with the label key=value, and returns when ctx
// ends. Its samples carry the label; the loop and its depth are the ones of run, so cpu.hot_path is still the rule that reports them.
func RunLabeled(ctx context.Context, key, value string, workers int) {
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pprof.Do(ctx, pprof.Labels(key, value), func(ctx context.Context) { run(ctx) })
		}()
	}
	wg.Wait()
}
