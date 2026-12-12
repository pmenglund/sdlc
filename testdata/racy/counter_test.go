package racy

import (
	"sync"
	"testing"
)

func TestConcurrentAdd(t *testing.T) {
	var c Counter
	var wg sync.WaitGroup
	wg.Go(c.Add)
	wg.Go(c.Add)
	wg.Wait()
}
