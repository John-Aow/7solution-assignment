package worker

import (
	"context"
	"log/slog"
	"time"

	"usermanagement/internal/ports"
)

func LogUserCount(ctx context.Context, repository ports.UserCounter, logger *slog.Logger, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			count, err := repository.Count(ctx)
			if err != nil {
				logger.Error("count users", "error", err)
				continue
			}
			logger.Info("total users", "count", count)
		}
	}
}
