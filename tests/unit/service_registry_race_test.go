package unit

import (
	"fmt"
	"sync"
	"testing"

	"smedi-sme-db/app/contracts"
)

func TestServiceRegistryConcurrentAccess(t *testing.T) {
	sf := contracts.NewServiceFactory()
	sf.EnableValidation(false)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func(i int) { defer wg.Done(); _ = sf.RegisterService(fmt.Sprintf("svc-%d", i%5), nil) }(i)
		go func() { defer wg.Done(); _ = sf.ListServices(); _, _ = sf.GetService("svc-1") }()
	}
	wg.Wait()
}
