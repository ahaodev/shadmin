package authz

import (
	"fmt"
	"sync"

	"shadmin/domain"
)

// Manager 发布只读快照；SyncService 独立构建替代快照。
type Manager interface {
	CheckPermission(userID, object, action string) (bool, error)
	ReplaceSnapshot(permissions *PermissionSet, generation int64) error
	CurrentGeneration() (int64, bool)
	SnapshotFresh() bool
	MarkSnapshotStale()
	MarkSnapshotFresh(generation int64) bool
}

type authorizationSnapshot struct {
	permissions *PermissionSet
	generation  int64
}

// SnapshotManager 的锁保护快照发布，gorbac 自行保护并发求值。
type SnapshotManager struct {
	mu       sync.RWMutex
	snapshot *authorizationSnapshot
	stale    bool
}

func NewSnapshotManager() Manager {
	return &SnapshotManager{stale: true}
}

func (m *SnapshotManager) currentSnapshot() *authorizationSnapshot {
	m.mu.RLock()
	snapshot := m.snapshot
	m.mu.RUnlock()
	return snapshot
}

func (m *SnapshotManager) ReplaceSnapshot(permissions *PermissionSet, generation int64) error {
	if permissions == nil {
		return fmt.Errorf("cannot publish a nil permission set")
	}
	m.mu.Lock()
	m.snapshot = &authorizationSnapshot{permissions: permissions, generation: generation}
	m.mu.Unlock()
	return nil
}

func (m *SnapshotManager) MarkSnapshotStale() {
	m.mu.Lock()
	m.stale = true
	m.mu.Unlock()
}

func (m *SnapshotManager) MarkSnapshotFresh(generation int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.snapshot == nil || m.snapshot.generation != generation {
		return false
	}
	m.stale = false
	return true
}

func (m *SnapshotManager) SnapshotFresh() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return !m.stale && m.snapshot != nil
}

func (m *SnapshotManager) CurrentGeneration() (int64, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	snapshot := m.snapshot
	if snapshot == nil {
		return 0, false
	}
	return snapshot.generation, true
}

func (m *SnapshotManager) CheckPermission(userID, object, action string) (bool, error) {
	m.mu.RLock()
	snapshot := m.snapshot
	stale := m.stale
	m.mu.RUnlock()
	if stale {
		return false, domain.ErrAuthorizationUnavailable
	}
	if snapshot == nil || snapshot.permissions == nil {
		return false, fmt.Errorf("authorization snapshot is not initialized")
	}
	return snapshot.permissions.allows(userID, object, action), nil
}
