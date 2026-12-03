package authz

import (
	"errors"
	"testing"

	"shadmin/domain"

	"github.com/mikespook/gorbac/v4"
)

func testManagerWithPermissions(tb testing.TB, configure func(*PermissionSet)) (*SnapshotManager, *PermissionSet) {
	tb.Helper()
	permissions := newPermissionSet()
	if configure != nil {
		configure(permissions)
	}
	manager := &SnapshotManager{
		snapshot: &authorizationSnapshot{permissions: permissions, generation: 0},
	}
	return manager, permissions
}

func replaceTestSnapshot(tb testing.TB, manager *SnapshotManager, generation int64, configure func(*PermissionSet)) {
	tb.Helper()
	permissions := newPermissionSet()
	if configure != nil {
		configure(permissions)
	}
	if err := manager.ReplaceSnapshot(permissions, generation); err != nil {
		tb.Fatalf("ReplaceSnapshot: %v", err)
	}
	if !manager.MarkSnapshotFresh(generation) {
		tb.Fatalf("MarkSnapshotFresh(%d) rejected the published snapshot", generation)
	}
}

func mustAddPolicy(tb testing.TB, permissions *PermissionSet, role, object, action string) {
	tb.Helper()
	grant, err := newRoutePermission(policyRule{obj: object, act: action})
	if err != nil {
		tb.Fatal(err)
	}
	r, _, err := permissions.roles.Get(role)
	if err != nil {
		r = gorbac.NewRole(role)
		if err := permissions.roles.Add(r); err != nil {
			tb.Fatal(err)
		}
	}
	if err := r.Assign(grant); err != nil {
		tb.Fatal(err)
	}
}

func mustAddRoleForUser(tb testing.TB, permissions *PermissionSet, userID, role string) {
	tb.Helper()
	permissions.userRoles[userID] = append(permissions.userRoles[userID], role)
}

func assertPermission(t *testing.T, manager Manager, userID, object, action string, want bool) {
	t.Helper()
	got, err := manager.CheckPermission(userID, object, action)
	if err != nil {
		t.Fatalf("CheckPermission(%q, %q, %q): %v", userID, object, action, err)
	}
	if got != want {
		t.Fatalf("CheckPermission(%q, %q, %q) = %v, want %v", userID, object, action, got, want)
	}
}

func TestNewSnapshotManagerStartsStale(t *testing.T) {
	manager := NewSnapshotManager()
	if allowed, err := manager.CheckPermission("user", "/api/test", "GET"); allowed || !errors.Is(err, domain.ErrAuthorizationUnavailable) {
		t.Fatalf("CheckPermission before first snapshot = (%v, %v), want (false, domain.ErrAuthorizationUnavailable)", allowed, err)
	}
}

func TestManagerStaleSnapshotFailsClosedAndCanRecover(t *testing.T) {
	manager, _ := testManagerWithPermissions(t, func(permissions *PermissionSet) {
		mustAddRoleForUser(t, permissions, "user", "role")
		mustAddPolicy(t, permissions, "role", "/api/test", "GET")
	})

	manager.MarkSnapshotStale()
	if allowed, err := manager.CheckPermission("user", "/api/test", "GET"); allowed || !errors.Is(err, domain.ErrAuthorizationUnavailable) {
		t.Fatalf("CheckPermission while stale = (%v, %v), want (false, domain.ErrAuthorizationUnavailable)", allowed, err)
	}
	if !manager.MarkSnapshotFresh(0) {
		t.Fatal("MarkSnapshotFresh rejected the current generation")
	}
	assertPermission(t, manager, "user", "/api/test", "GET", true)
}

func TestCheckPermission(t *testing.T) {
	const (
		roleExact  = "role-exact"
		roleFiles  = "role-files"
		roleWild   = "role-wild"
		userNormal = "user-normal"
		userWild   = "user-wild"
	)
	objExact := "/api/v1/res/allowed"
	objOther := "/api/v1/res/other"

	manager, _ := testManagerWithPermissions(t, func(permissions *PermissionSet) {
		mustAddPolicy(t, permissions, roleExact, objExact, "GET")
		mustAddPolicy(t, permissions, roleExact, "/api/v1/res/:id", "POST")
		mustAddPolicy(t, permissions, roleWild, "*", "*")
		mustAddPolicy(t, permissions, roleFiles, "/api/v1/files/*", "*")
		mustAddRoleForUser(t, permissions, userNormal, roleExact)
		mustAddRoleForUser(t, permissions, userNormal, roleFiles)
		mustAddRoleForUser(t, permissions, userWild, roleWild)
	})

	cases := []struct {
		name                   string
		userID, object, action string
		want                   bool
	}{
		{"exact path and method", userNormal, objExact, "GET", true},
		{"path parameter", userNormal, "/api/v1/res/42", "POST", true},
		{"path parameter stops at slash", userNormal, "/api/v1/res/42/extra", "POST", false},
		{"catch-all from second role", userNormal, "/api/v1/files/a/b", "DELETE", true},
		{"wrong method", userNormal, objExact, "DELETE", false},
		{"unrelated path", userNormal, objOther, "GET", false},
		{"wildcard role", userWild, objOther, "DELETE", true},
		{"user without roles", "user-nobody", objExact, "GET", false},
		{"empty user", "", objExact, "GET", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertPermission(t, manager, tc.userID, tc.object, tc.action, tc.want)
		})
	}
}

func TestCheckPermission_GrantTakesEffectAfterSnapshotPublication(t *testing.T) {
	const userID, roleID, object = "user", "role", "/api/v1/res"
	manager, _ := testManagerWithPermissions(t, func(permissions *PermissionSet) {
		mustAddRoleForUser(t, permissions, userID, roleID)
	})
	assertPermission(t, manager, userID, object, "GET", false)

	replaceTestSnapshot(t, manager, 1, func(permissions *PermissionSet) {
		mustAddRoleForUser(t, permissions, userID, roleID)
		mustAddPolicy(t, permissions, roleID, object, "GET")
	})
	assertPermission(t, manager, userID, object, "GET", true)
}

func TestCheckPermission_RevokeTakesEffectAfterSnapshotPublication(t *testing.T) {
	const userID, roleID, object = "user", "role", "/api/v1/res"
	manager, _ := testManagerWithPermissions(t, func(permissions *PermissionSet) {
		mustAddRoleForUser(t, permissions, userID, roleID)
		mustAddPolicy(t, permissions, roleID, object, "GET")
	})
	assertPermission(t, manager, userID, object, "GET", true)

	replaceTestSnapshot(t, manager, 1, func(permissions *PermissionSet) {
		mustAddRoleForUser(t, permissions, userID, roleID)
	})
	assertPermission(t, manager, userID, object, "GET", false)
}

func TestCheckPermission_RoleRemovalTakesEffectAfterSnapshotPublication(t *testing.T) {
	const userID, roleID, object = "user", "role", "/api/v1/res"
	manager, _ := testManagerWithPermissions(t, func(permissions *PermissionSet) {
		mustAddRoleForUser(t, permissions, userID, roleID)
		mustAddPolicy(t, permissions, roleID, object, "GET")
	})
	assertPermission(t, manager, userID, object, "GET", true)

	replaceTestSnapshot(t, manager, 1, func(permissions *PermissionSet) {
		mustAddPolicy(t, permissions, roleID, object, "GET")
	})
	assertPermission(t, manager, userID, object, "GET", false)
}

func TestCheckPermission_StableAcrossRepeatedCalls(t *testing.T) {
	const userID, roleID, object = "user", "role", "/api/v1/res"
	manager, _ := testManagerWithPermissions(t, func(permissions *PermissionSet) {
		mustAddRoleForUser(t, permissions, userID, roleID)
		mustAddPolicy(t, permissions, roleID, object, "GET")
	})

	for i := range 200 {
		allowed, err := manager.CheckPermission(userID, object, "GET")
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		if !allowed {
			t.Fatalf("call %d: got deny, want allow", i)
		}
	}
}
