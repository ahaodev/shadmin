package bootstrap

import (
	"context"
	"fmt"
	"time"

	"shadmin/domain"
	"shadmin/internal/authz"
)

type AuthorizationInitializer struct {
	syncService *authz.SyncService
	manager     authz.Manager
}

func NewAuthorizationInitializer(source domain.AuthorizationSource, manager authz.Manager) *AuthorizationInitializer {
	return &AuthorizationInitializer{
		syncService: authz.NewSyncService(source, manager),
		manager:     manager,
	}
}

func (ci *AuthorizationInitializer) InitializeAuthorization(ctx context.Context) error {
	if ci.manager == nil {
		return fmt.Errorf("authorization manager is not initialized")
	}
	return ci.syncService.SyncFromDatabase(ctx)
}

func (ci *AuthorizationInitializer) GetSyncService() *authz.SyncService {
	return ci.syncService
}

// InitAuthorization 在服务启动前构建快照，再启用提交触发与轮询同步。
func InitAuthorization(app *Application) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	if err := app.AuthorizationInitializer.InitializeAuthorization(ctx); err != nil {
		return fmt.Errorf("initial authorization snapshot failed: %w", err)
	}
	if app.AuthorizationScheduler != nil {
		app.AuthorizationScheduler.Start(context.Background())
	}
	return nil
}
