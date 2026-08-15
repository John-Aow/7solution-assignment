package ports

import (
	"context"

	"usermanagement/internal/domain"
)

// UserStore contains the user-management operations used by UserService.
type UserStore interface {
	Create(ctx context.Context, user domain.User) (domain.User, error)
	FindByID(ctx context.Context, id string) (domain.User, error)
	List(ctx context.Context) ([]domain.User, error)
	Update(ctx context.Context, id string, input domain.UpdateUserInput) (domain.User, error)
	Delete(ctx context.Context, id string) error
}

// UserCredentials is the authentication persistence boundary.
type UserCredentials interface {
	FindByEmail(ctx context.Context, email string) (domain.User, error)
}

// AdminBootstrapStore supports creating or promoting the configured default admin.
type AdminBootstrapStore interface {
	Create(ctx context.Context, user domain.User) (domain.User, error)
	FindByEmail(ctx context.Context, email string) (domain.User, error)
	UpdateRole(ctx context.Context, id string, role domain.Role) (domain.User, error)
}

// UserCounter is the smallest dependency required by the background worker.
type UserCounter interface {
	Count(ctx context.Context) (int64, error)
}
