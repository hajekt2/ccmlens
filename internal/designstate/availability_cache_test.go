package designstate

import (
	"sync"
	"testing"
)

func TestConcurrentPathCache(t *testing.T) {
	start := make(chan struct{})
	var workers sync.WaitGroup
	for range 32 {
		workers.Go(func() {
			<-start
			if len(pathSet(ScopeObject)) == 0 {
				t.Error("object paths are empty")
			}
		})
	}
	close(start)
	workers.Wait()
}
