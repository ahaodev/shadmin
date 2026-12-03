package authz

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mikespook/gorbac/v4"
)

// PermissionSet 是只读授权快照：角色策略与用户→角色绑定。
type PermissionSet struct {
	roles     *gorbac.RBAC[string]
	userRoles map[string][]string
}

func newPermissionSet() *PermissionSet {
	return &PermissionSet{
		roles:     gorbac.New[string](),
		userRoles: make(map[string][]string),
	}
}

func (s *PermissionSet) allows(userID, path, method string) bool {
	request := routePermission{rule: policyRule{obj: path, act: method}}
	for _, roleID := range s.userRoles[userID] {
		if s.roles.IsGranted(roleID, request, nil) {
			return true
		}
	}
	return false
}

var pathParameter = regexp.MustCompile(`:[^/]+`)

type routePermission struct {
	rule    policyRule
	pattern *regexp.Regexp
}

func newRoutePermission(rule policyRule) (routePermission, error) {
	p := routePermission{rule: rule}
	if rule.obj == "*" {
		return p, nil
	}
	// Retain the previous KeyMatch2 semantics for stored route patterns.
	pattern := strings.ReplaceAll(rule.obj, "/*", "/.*")
	pattern = pathParameter.ReplaceAllString(pattern, "[^/]+")
	compiled, err := regexp.Compile("^" + pattern + "$")
	if err != nil {
		return p, fmt.Errorf("compile route pattern %q: %w", rule.obj, err)
	}
	p.pattern = compiled
	return p, nil
}

func (p routePermission) ID() string {
	return p.rule.act + ":" + p.rule.obj
}

func (p routePermission) Match(other gorbac.Permission[string]) bool {
	request, ok := other.(routePermission)
	return ok && (p.rule.act == "*" || p.rule.act == request.rule.act) &&
		(p.rule.obj == "*" || p.rule.obj == request.rule.obj || p.pattern.MatchString(request.rule.obj))
}
