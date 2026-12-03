package authz

import (
	"strings"
	"testing"

	"shadmin/domain"
)

func TestDesiredRolePolicies(t *testing.T) {
	resources := []domain.AuthorizedResource{
		{Path: "/api/v1/system/user", Method: "GET"},
		{Path: "/api/v1/system/user", Method: "GET"},
		{Path: "/api/v1/health", Method: "GET", IsPublic: true},
	}

	got := desiredRolePolicies("dev", resources)
	want := []policyRule{{obj: "/api/v1/system/user", act: "GET"}}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("desiredRolePolicies = %v, want %v", got, want)
	}
}

func TestDesiredRolePolicies_DevRoleForAhao(t *testing.T) {
	const (
		userID = "ahao"
		roleID = "dev"
	)
	resources := []domain.AuthorizedResource{
		{Path: "/api/v1/system/user", Method: "GET"},
		{Path: "/api/v1/system/user", Method: "POST"},
		{Path: "/api/v1/system/user/:id", Method: "GET"},
		{Path: "/api/v1/system/role", Method: "GET"},
		{Path: "/api/v1/system/role/:id", Method: "PUT"},
	}

	permissions := newPermissionSet()
	mustAddRoleForUser(t, permissions, userID, roleID)
	for _, rule := range desiredRolePolicies(roleID, resources) {
		mustAddPolicy(t, permissions, roleID, rule.obj, rule.act)
	}

	manager := &SnapshotManager{
		snapshot: &authorizationSnapshot{permissions: permissions, generation: 0},
	}
	assertPermission(t, manager, userID, "/api/v1/system/user", "GET", true)
	assertPermission(t, manager, userID, "/api/v1/system/user", "POST", true)
	assertPermission(t, manager, userID, "/api/v1/system/user/42", "GET", true)
	assertPermission(t, manager, userID, "/api/v1/system/role", "GET", true)
	assertPermission(t, manager, userID, "/api/v1/system/role/42", "PUT", true)

	assertPermission(t, manager, userID, "/api/v1/system/user/42", "DELETE", false)
	assertPermission(t, manager, userID, "/api/v1/system/role/42", "DELETE", false)
	assertPermission(t, manager, userID, "/api/v1/system/menu", "GET", false)
}

func TestDesiredRolePolicies_AdminWildcard(t *testing.T) {
	got := desiredRolePolicies("admin", nil)
	want := []policyRule{{obj: "*", act: "*"}}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("desiredRolePolicies(admin) = %v, want %v", got, want)
	}
}

func TestNewRoutePermission(t *testing.T) {
	cases := []struct {
		name        string
		rule        policyRule
		wantErr     string
		wantPattern bool
		matchObj    string
	}{
		{"invalid route pattern", policyRule{obj: "/api/v1/x(", act: "GET"}, "compile route pattern", false, ""},
		{"wildcard needs no pattern", policyRule{obj: "*", act: "*"}, "", false, ""},
		{"parameterised route matches concrete path", policyRule{obj: "/api/v1/user/:id", act: "GET"}, "", true, "/api/v1/user/42"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			permission, err := newRoutePermission(tc.rule)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("newRoutePermission(%v) returned no error", tc.rule)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, tc.wantErr)
				}
				if permission.pattern != nil {
					t.Fatalf("pattern = %v, want nil on error", permission.pattern)
				}
				return
			}
			if err != nil {
				t.Fatalf("newRoutePermission(%v): %v", tc.rule, err)
			}
			if tc.wantPattern != (permission.pattern != nil) {
				t.Fatalf("pattern = %v, want non-nil = %v", permission.pattern, tc.wantPattern)
			}
			if tc.matchObj != "" {
				if !permission.Match(routePermission{rule: policyRule{obj: tc.matchObj, act: tc.rule.act}}) {
					t.Fatalf("Match(%q, %q) = false, want true", tc.matchObj, tc.rule.act)
				}
			}
		})
	}
}
