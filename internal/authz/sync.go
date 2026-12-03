package authz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"shadmin/domain"

	"github.com/mikespook/gorbac/v4"
)

const snapshotBuildAttempts = 3

var errAuthorizationChanged = errors.New("authorization data changed while building authorization snapshot")

type SyncService struct {
	source  domain.AuthorizationSource
	manager Manager
	rebuild chan struct{}
}

func NewSyncService(source domain.AuthorizationSource, manager Manager) *SyncService {
	return &SyncService{source: source, manager: manager, rebuild: make(chan struct{}, 1)}
}

// CheckPermission 每次请求检查共享代数，及时感知远端提交。
func (s *SyncService) CheckPermission(ctx context.Context, userID, object, action string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.SyncIfChanged(ctx); err != nil {
		return false, fmt.Errorf("%w: %w", domain.ErrAuthorizationUnavailable, err)
	}
	return s.manager.CheckPermission(userID, object, action)
}

func (s *SyncService) SyncFromDatabase(ctx context.Context) error {
	if err := s.lock(ctx); err != nil {
		return err
	}
	defer s.unlock()
	return s.rebuildLocked(ctx)
}

func (s *SyncService) SyncIfChanged(ctx context.Context) error {
	generation, err := s.currentGeneration(ctx)
	if err != nil {
		s.manager.MarkSnapshotStale()
		return err
	}
	if applied, ok := s.manager.CurrentGeneration(); ok && applied == generation && s.manager.SnapshotFresh() {
		return nil
	}
	if err := s.lock(ctx); err != nil {
		return err
	}
	defer s.unlock()
	// Another request may have rebuilt while we waited. Re-read after taking the gate.
	generation, err = s.currentGeneration(ctx)
	if err != nil {
		return err
	}
	if applied, ok := s.manager.CurrentGeneration(); ok && applied == generation && s.manager.SnapshotFresh() {
		return nil
	}
	return s.rebuildLocked(ctx)
}

func (s *SyncService) lock(ctx context.Context) error {
	select {
	case s.rebuild <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *SyncService) unlock() { <-s.rebuild }

func (s *SyncService) rebuildLocked(ctx context.Context) error {
	s.manager.MarkSnapshotStale()
	started := time.Now()
	for range snapshotBuildAttempts {
		generation, err := s.currentGeneration(ctx)
		if err != nil {
			return err
		}

		permissions, counts, err := s.buildPermissions(ctx)
		if err != nil {
			return err
		}

		currentGeneration, err := s.currentGeneration(ctx)
		if err != nil {
			return err
		}
		if currentGeneration != generation {
			continue
		}

		if err := s.manager.ReplaceSnapshot(permissions, generation); err != nil {
			return fmt.Errorf("publish authorization snapshot: %w", err)
		}
		publishedGeneration, err := s.currentGeneration(ctx)
		if err != nil {
			return err
		}
		if publishedGeneration != generation {
			continue
		}
		if !s.manager.MarkSnapshotFresh(generation) {
			return fmt.Errorf("authorization snapshot generation changed before publication completed")
		}
		slog.Info("Authorization snapshot published", "generation", generation, "users", counts.users,
			"roles", counts.roles, "policies", counts.policies, "elapsed", time.Since(started))
		return nil
	}
	return errAuthorizationChanged
}

func (s *SyncService) currentGeneration(ctx context.Context) (int64, error) {
	return s.source.Generation(ctx)
}

type snapshotCounts struct {
	users    int
	roles    int
	policies int
}

func (s *SyncService) buildPermissions(ctx context.Context) (*PermissionSet, snapshotCounts, error) {
	permissions := newPermissionSet()
	bindings, err := s.source.ActiveUserRoles(ctx)
	if err != nil {
		return nil, snapshotCounts{}, err
	}
	for _, binding := range bindings {
		permissions.userRoles[binding.UserID] = append(permissions.userRoles[binding.UserID], binding.RoleIDs...)
	}

	roles, err := s.source.ActiveRoles(ctx)
	if err != nil {
		return nil, snapshotCounts{}, err
	}

	policyCount := 0
	for _, r := range roles {
		role := gorbac.NewRole(r.ID)
		for _, rule := range desiredRolePolicies(r.Name, r.Resources) {
			permission, err := newRoutePermission(rule)
			if err != nil {
				return nil, snapshotCounts{}, fmt.Errorf("build permission for role %s: %w", r.ID, err)
			}
			// gorbac 的 Role.Assign 不会失败，它只写入内部 map。
			_ = role.Assign(permission)
			policyCount++
		}
		if err := permissions.roles.Add(role); err != nil {
			return nil, snapshotCounts{}, fmt.Errorf("add role %s: %w", r.ID, err)
		}
	}

	return permissions, snapshotCounts{users: len(bindings), roles: len(roles), policies: policyCount}, nil
}

type policyRule struct {
	obj string
	act string
}

// desiredRolePolicies 为 admin 授予通配权限，并排除公开 API。
func desiredRolePolicies(roleName string, resources []domain.AuthorizedResource) []policyRule {
	if roleName == domain.RoleNameAdmin {
		return []policyRule{{obj: "*", act: "*"}}
	}

	rules := make([]policyRule, 0)
	seen := make(map[policyRule]struct{})
	for _, res := range resources {
		if res.IsPublic {
			continue
		}
		rule := policyRule{obj: res.Path, act: res.Method}
		if _, ok := seen[rule]; ok {
			continue
		}
		seen[rule] = struct{}{}
		rules = append(rules, rule)
	}
	return rules
}
