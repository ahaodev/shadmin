package authz

import (
	"sync"
	"testing"
)

func TestManagerConcurrentSnapshotPublication(t *testing.T) {
	manager, first := testManagerWithPermissions(t, func(permissions *PermissionSet) {
		mustAddRoleForUser(t, permissions, "u1", "r1")
		mustAddPolicy(t, permissions, "r1", "/api/x", "GET")
	})
	second := newPermissionSet()
	mustAddRoleForUser(t, second, "u1", "r1")
	mustAddPolicy(t, second, "r1", "/api/x", "GET")

	const iterations = 2000
	var wg sync.WaitGroup
	wg.Add(2)

	// Barrier: neither goroutine enters its loop before the other one is ready.
	start := make(chan struct{})

	go func() {
		defer wg.Done()
		<-start
		for range iterations {
			if allowed, err := manager.CheckPermission("u1", "/api/x", "GET"); err != nil || !allowed {
				t.Errorf("CheckPermission = (%v, %v), want (true, nil)", allowed, err)
				return
			}
		}
	}()

	go func() {
		defer wg.Done()
		<-start
		for generation := int64(1); generation <= iterations; generation++ {
			permissions := first
			if generation%2 == 0 {
				permissions = second
			}
			if err := manager.ReplaceSnapshot(permissions, generation); err != nil {
				t.Error(err)
				return
			}
			if !manager.MarkSnapshotFresh(generation) {
				t.Errorf("MarkSnapshotFresh(%d) rejected the published snapshot", generation)
				return
			}
		}
	}()

	close(start)
	wg.Wait()
}
