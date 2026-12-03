package authz

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"shadmin/domain"
	"shadmin/ent"
	"shadmin/ent/role"
	"shadmin/ent/user"
	"shadmin/repository"

	_ "github.com/mattn/go-sqlite3"
)

func newSnapshotTestService(t *testing.T) (*ent.Client, *SnapshotManager, *SyncService) {
	t.Helper()

	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	client, err := ent.Open("sqlite3", fmt.Sprintf("file:%s?mode=memory&cache=shared&_fk=1", name))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	ctx := context.Background()
	if err := client.Schema.Create(ctx); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	if err := client.AuthzState.Create().SetID("global").Exec(ctx); err != nil {
		t.Fatalf("create authz state: %v", err)
	}

	manager := &SnapshotManager{stale: true}
	return client, manager, NewSyncService(repository.NewAuthorizationRepository(client), manager)
}

func addSnapshotTestData(t *testing.T, client *ent.Client) string {
	t.Helper()
	ctx := context.Background()

	protected, err := client.ApiResource.Create().
		SetID("GET:/api/v1/report").
		SetMethod("GET").
		SetPath("/api/v1/report").
		SetHandler("reportHandler").
		Save(ctx)
	if err != nil {
		t.Fatalf("create protected API resource: %v", err)
	}
	public, err := client.ApiResource.Create().
		SetID("GET:/api/v1/health").
		SetMethod("GET").
		SetPath("/api/v1/health").
		SetHandler("healthHandler").
		SetIsPublic(true).
		Save(ctx)
	if err != nil {
		t.Fatalf("create public API resource: %v", err)
	}

	menu, err := client.Menu.Create().
		SetName("Reports").
		SetStatus("active").
		AddAPIResources(protected, public).
		Save(ctx)
	if err != nil {
		t.Fatalf("create menu: %v", err)
	}
	role, err := client.Role.Create().
		SetName("operator").
		SetStatus("active").
		AddMenus(menu).
		Save(ctx)
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	userEntity, err := client.User.Create().
		SetUsername("alice").
		SetStatus(user.StatusActive).
		AddRoles(role).
		Save(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return userEntity.ID
}

func TestSyncFromDatabaseBuildsSnapshotFromEntRelations(t *testing.T) {
	client, manager, service := newSnapshotTestService(t)
	userID := addSnapshotTestData(t, client)

	if err := service.SyncFromDatabase(context.Background()); err != nil {
		t.Fatalf("SyncFromDatabase: %v", err)
	}
	if allowed, err := manager.CheckPermission(userID, "/api/v1/report", "GET"); err != nil || !allowed {
		t.Fatalf("protected permission = %v, err = %v; want allow", allowed, err)
	}
	if allowed, err := manager.CheckPermission(userID, "/api/v1/report", "POST"); err != nil || allowed {
		t.Fatalf("wrong method permission = %v, err = %v; want deny", allowed, err)
	}
	if allowed, err := manager.CheckPermission(userID, "/api/v1/health", "GET"); err != nil || allowed {
		t.Fatalf("public resource policy = %v, err = %v; want no Authorization grant", allowed, err)
	}

	generation, ok := manager.CurrentGeneration()
	if !ok || generation != 0 {
		t.Fatalf("snapshot generation = %d, loaded = %v; want generation 0", generation, ok)
	}
}

func TestSyncIfChangedPublishesEmptySnapshotAfterUserDeactivation(t *testing.T) {
	client, manager, service := newSnapshotTestService(t)
	userID := addSnapshotTestData(t, client)
	ctx := context.Background()

	if err := service.SyncFromDatabase(ctx); err != nil {
		t.Fatalf("initial SyncFromDatabase: %v", err)
	}
	if allowed, err := manager.CheckPermission(userID, "/api/v1/report", "GET"); err != nil || !allowed {
		t.Fatalf("initial permission = %v, err = %v; want allow", allowed, err)
	}

	tx, err := client.Tx(ctx)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	if err := tx.User.UpdateOneID(userID).SetStatus(user.StatusInactive).Exec(ctx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("deactivate user: %v", err)
	}
	if err := tx.Role.Update().SetStatus("inactive").Exec(ctx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("deactivate role: %v", err)
	}
	if err := tx.AuthzState.UpdateOneID("global").AddGeneration(1).Exec(ctx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("bump generation: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit transaction: %v", err)
	}

	if err := service.SyncIfChanged(ctx); err != nil {
		t.Fatalf("SyncIfChanged: %v", err)
	}
	if allowed, err := manager.CheckPermission(userID, "/api/v1/report", "GET"); err != nil || allowed {
		t.Fatalf("permission after deactivation = %v, err = %v; want deny", allowed, err)
	}
	if generation, ok := manager.CurrentGeneration(); !ok || generation != 1 {
		t.Fatalf("snapshot generation = %d, loaded = %v; want generation 1", generation, ok)
	}
}

func TestSyncFromDatabasePublishesEmptySnapshot(t *testing.T) {
	client, manager, service := newSnapshotTestService(t)
	userID := addSnapshotTestData(t, client)
	ctx := context.Background()

	if err := service.SyncFromDatabase(ctx); err != nil {
		t.Fatalf("initial SyncFromDatabase: %v", err)
	}
	if allowed, err := manager.CheckPermission(userID, "/api/v1/report", "GET"); err != nil || !allowed {
		t.Fatalf("initial permission = %v, err = %v; want allow", allowed, err)
	}

	tx, err := client.Tx(ctx)
	if err != nil {
		t.Fatalf("begin delete transaction: %v", err)
	}
	if err := tx.User.DeleteOneID(userID).Exec(ctx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("delete user: %v", err)
	}
	if err := tx.Role.Update().SetStatus("inactive").Exec(ctx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("deactivate role: %v", err)
	}
	if err := tx.AuthzState.UpdateOneID("global").AddGeneration(1).Exec(ctx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("bump generation: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit generation: %v", err)
	}

	if err := service.SyncIfChanged(ctx); err != nil {
		t.Fatalf("SyncIfChanged: %v", err)
	}
	if allowed, err := manager.CheckPermission(userID, "/api/v1/report", "GET"); err != nil || allowed {
		t.Fatalf("permission after deleting the last user = %v, err = %v; want deny", allowed, err)
	}
	if generation, ok := manager.CurrentGeneration(); !ok || generation != 1 {
		t.Fatalf("snapshot generation = %d, loaded = %v; want generation 1", generation, ok)
	}
}

func TestInstancesIndependentlyApplySharedGeneration(t *testing.T) {
	client, firstManager, firstService := newSnapshotTestService(t)
	_ = addSnapshotTestData(t, client)
	ctx := context.Background()
	if err := firstService.SyncFromDatabase(ctx); err != nil {
		t.Fatalf("initial first sync: %v", err)
	}

	secondManager := &SnapshotManager{stale: true}
	secondService := NewSyncService(repository.NewAuthorizationRepository(client), secondManager)
	if err := secondService.SyncFromDatabase(ctx); err != nil {
		t.Fatalf("initial second sync: %v", err)
	}

	tx, err := client.Tx(ctx)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	role, err := tx.Role.Query().Where(role.NameEQ("operator")).Only(ctx)
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("load role: %v", err)
	}
	bob, err := tx.User.Create().SetUsername("bob").SetStatus(user.StatusActive).AddRoles(role).Save(ctx)
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("create second user: %v", err)
	}
	if err := tx.AuthzState.UpdateOneID("global").AddGeneration(1).Exec(ctx); err != nil {
		_ = tx.Rollback()
		t.Fatalf("bump generation: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit transaction: %v", err)
	}

	if err := firstService.SyncIfChanged(ctx); err != nil {
		t.Fatalf("sync first instance: %v", err)
	}
	if err := secondService.SyncIfChanged(ctx); err != nil {
		t.Fatalf("sync second instance: %v", err)
	}
	for name, manager := range map[string]*SnapshotManager{"first": firstManager, "second": secondManager} {
		if allowed, err := manager.CheckPermission(bob.ID, "/api/v1/report", "GET"); err != nil || !allowed {
			t.Fatalf("%s instance permission = %v, err = %v; want allow", name, allowed, err)
		}
		if generation, ok := manager.CurrentGeneration(); !ok || generation != 1 {
			t.Fatalf("%s generation = %d, loaded = %v; want 1", name, generation, ok)
		}
	}
}

func TestSyncIfChangedSkipsCurrentGeneration(t *testing.T) {
	client, manager, service := newSnapshotTestService(t)
	_ = addSnapshotTestData(t, client)
	ctx := context.Background()

	if err := service.SyncFromDatabase(ctx); err != nil {
		t.Fatalf("SyncFromDatabase: %v", err)
	}
	before, loaded := manager.CurrentGeneration()
	if !loaded {
		t.Fatal("snapshot not marked as loaded")
	}
	if err := service.SyncIfChanged(ctx); err != nil {
		t.Fatalf("SyncIfChanged: %v", err)
	}
	after, loaded := manager.CurrentGeneration()
	if !loaded || after != before {
		t.Fatalf("generation after no-op sync = %d, loaded = %v; want %d", after, loaded, before)
	}
}

func TestSyncIfChangedFailsClosedWhenGenerationCannotBeRead(t *testing.T) {
	client, manager, service := newSnapshotTestService(t)
	userID := addSnapshotTestData(t, client)
	ctx := context.Background()
	if err := service.SyncFromDatabase(ctx); err != nil {
		t.Fatalf("initial SyncFromDatabase: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("close database client: %v", err)
	}

	if err := service.SyncIfChanged(ctx); err == nil {
		t.Fatal("SyncIfChanged succeeded after the database client was closed")
	}
	if allowed, err := manager.CheckPermission(userID, "/api/v1/report", "GET"); allowed || !errors.Is(err, domain.ErrAuthorizationUnavailable) {
		t.Fatalf("CheckPermission after generation read failure = (%v, %v), want (false, domain.ErrAuthorizationUnavailable)", allowed, err)
	}
}

func TestPermissionCheckObservesRemoteRevocation(t *testing.T) {
	client, firstManager, firstService := newSnapshotTestService(t)
	userID := addSnapshotTestData(t, client)
	ctx := context.Background()
	secondManager := &SnapshotManager{stale: true}
	secondService := NewSyncService(repository.NewAuthorizationRepository(client), secondManager)
	for _, service := range []*SyncService{firstService, secondService} {
		if err := service.SyncFromDatabase(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := repository.WithAuthorizationTx(ctx, client, func(txCtx context.Context, tx *ent.Tx) error {
		return tx.Role.Update().SetStatus("inactive").Exec(txCtx)
	}); err != nil {
		t.Fatal(err)
	}
	// Neither instance received a trigger or background poll.
	for _, service := range []*SyncService{firstService, secondService} {
		allowed, err := service.CheckPermission(ctx, userID, "/api/v1/report", "GET")
		if allowed || err != nil {
			t.Fatalf("revoked permission = %v, err = %v", allowed, err)
		}
	}
	for _, manager := range []*SnapshotManager{firstManager, secondManager} {
		if generation, ok := manager.CurrentGeneration(); !ok || generation != 1 {
			t.Fatalf("generation = %d, loaded = %v", generation, ok)
		}
	}
}

func TestPermissionCheckFailsClosedOnDatabaseFailure(t *testing.T) {
	client, _, service := newSnapshotTestService(t)
	userID := addSnapshotTestData(t, client)
	if err := service.SyncFromDatabase(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	allowed, err := service.CheckPermission(context.Background(), userID, "/api/v1/report", "GET")
	if allowed || !errors.Is(err, domain.ErrAuthorizationUnavailable) {
		t.Fatalf("permission = %v, err = %v; want stale denial", allowed, err)
	}
}

type fakeAuthorizationSource struct {
	bindings []domain.UserRoleBinding
	roles    []domain.AuthorizedRole
}

func (s fakeAuthorizationSource) Generation(context.Context) (int64, error) { return 0, nil }

func (s fakeAuthorizationSource) ActiveUserRoles(context.Context) ([]domain.UserRoleBinding, error) {
	return s.bindings, nil
}

func (s fakeAuthorizationSource) ActiveRoles(context.Context) ([]domain.AuthorizedRole, error) {
	return s.roles, nil
}

func TestSyncFromDatabaseAccumulatesRoleBindingsPerUser(t *testing.T) {
	source := fakeAuthorizationSource{
		bindings: []domain.UserRoleBinding{
			{UserID: "alice", RoleIDs: []string{"r-first"}},
			{UserID: "alice", RoleIDs: []string{"r-second"}},
		},
		roles: []domain.AuthorizedRole{
			{ID: "r-first", Name: "first", Resources: []domain.AuthorizedResource{{Method: "GET", Path: "/api/v1/first"}}},
			{ID: "r-second", Name: "second", Resources: []domain.AuthorizedResource{{Method: "GET", Path: "/api/v1/second"}}},
		},
	}
	manager := &SnapshotManager{stale: true}
	service := NewSyncService(source, manager)

	if err := service.SyncFromDatabase(context.Background()); err != nil {
		t.Fatalf("SyncFromDatabase: %v", err)
	}
	// Both bindings must contribute: only the second one grants /api/v1/second.
	assertPermission(t, manager, "alice", "/api/v1/first", "GET", true)
	assertPermission(t, manager, "alice", "/api/v1/second", "GET", true)
}

func TestSyncFromDatabaseGrantsAdminWildcardByRoleName(t *testing.T) {
	source := fakeAuthorizationSource{
		bindings: []domain.UserRoleBinding{{UserID: "root", RoleIDs: []string{"r-1"}}},
		roles:    []domain.AuthorizedRole{{ID: "r-1", Name: "admin"}},
	}
	manager := &SnapshotManager{stale: true}
	service := NewSyncService(source, manager)

	if err := service.SyncFromDatabase(context.Background()); err != nil {
		t.Fatalf("SyncFromDatabase: %v", err)
	}
	assertPermission(t, manager, "root", "/api/v1/system/anything", "DELETE", true)
}

// changingGenerationSource 每次读取都返回新的代数，模拟并发提交下的持续变化。
type changingGenerationSource struct {
	fakeAuthorizationSource
	reads int64
}

func (s *changingGenerationSource) Generation(context.Context) (int64, error) {
	s.reads++
	return s.reads, nil
}

func TestSyncFromDatabaseFailsClosedWhenGenerationKeepsChanging(t *testing.T) {
	manager := &SnapshotManager{stale: true}
	service := NewSyncService(&changingGenerationSource{}, manager)

	if err := service.SyncFromDatabase(context.Background()); !errors.Is(err, errAuthorizationChanged) {
		t.Fatalf("SyncFromDatabase error = %v, want errAuthorizationChanged", err)
	}
	if _, ok := manager.CurrentGeneration(); ok {
		t.Fatal("snapshot was published despite the failed sync")
	}
	if manager.SnapshotFresh() {
		t.Fatal("snapshot reported fresh despite the failed sync")
	}
	allowed, err := service.CheckPermission(context.Background(), "alice", "/api/v1/first", "GET")
	if allowed || !errors.Is(err, domain.ErrAuthorizationUnavailable) {
		t.Fatalf("CheckPermission = (%v, %v), want (false, domain.ErrAuthorizationUnavailable)", allowed, err)
	}
}
