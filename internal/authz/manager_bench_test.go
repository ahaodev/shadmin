package authz

import (
	"fmt"
	"testing"
)

var benchRoles = []string{"bench-admin", "bench-ops", "bench-auditor", "bench-viewer", "bench-developer", "bench-support", "bench-finance", "bench-guest"}

const benchUser = "bench-user"
const benchObj = "/api/v1/system/bench-res119/:id"

func setupBenchPolicy(tb testing.TB) (*SnapshotManager, *PermissionSet) {
	tb.Helper()
	m, _ := testManagerWithPermissions(tb, func(e *PermissionSet) {
		for _, role := range benchRoles {
			for i := range 120 {
				obj := fmt.Sprintf("/api/v1/system/bench-res%03d/:id", i)
				mustAddPolicy(tb, e, role, obj, "GET")
				mustAddPolicy(tb, e, role, obj, "POST")
			}
		}
		mustAddPolicy(tb, e, "bench-role-wild", "*", "*")
		mustAddRoleForUser(tb, e, benchUser, "bench-admin")
		mustAddRoleForUser(tb, e, benchUser, "bench-role-wild")
	})
	e := m.currentSnapshot().permissions

	if allowed, err := m.CheckPermission(benchUser, benchObj, "GET"); err != nil || !allowed {
		tb.Fatalf("warmup CheckPermission: allowed=%v err=%v", allowed, err)
	}
	return m, e
}

func BenchmarkCheckPermission_AllowAssignedRole(b *testing.B) {
	m, _ := setupBenchPolicy(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		allowed, err := m.CheckPermission(benchUser, benchObj, "GET")
		if err != nil {
			b.Fatalf("err=%v", err)
		}
		if !allowed {
			b.Fatal("allowed=false, want true")
		}
	}
}

func BenchmarkCheckPermission_AllowAssignedRoleParallel(b *testing.B) {
	m, _ := setupBenchPolicy(b)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			allowed, err := m.CheckPermission(benchUser, benchObj, "GET")
			if err != nil {
				b.Errorf("err=%v", err)
				return
			}
			if !allowed {
				b.Errorf("allowed=false, want true")
				return
			}
		}
	})
}

func BenchmarkCheckPermission_DenyNoMatchingSubject(b *testing.B) {
	_, e := setupBenchPolicy(b)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if e.allows("bench-user-without-any-policy", benchObj, "GET") {
			b.Fatal("expected deny")
		}
	}
}
