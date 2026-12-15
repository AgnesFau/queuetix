package booking

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"

	"github.com/AgnesFau/queuetix/api/scripts/lua"
)

type Stock struct {
	rdb *redis.Client
}

func NewStock(rdb *redis.Client) *Stock {
	return &Stock{rdb: rdb}
}

func stockKey(eventID, categoryID string) string {
	return "stock:" + eventID + ":" + categoryID
}

func (s *Stock) Load(ctx context.Context, eventID string, available map[string]int) error {
	keys := make([]string, 0, len(available))
	args := make([]any, 0, len(available))
	for categoryID, n := range available {
		keys = append(keys, stockKey(eventID, categoryID))
		args = append(args, n)
	}
	if err := lua.Load.Run(ctx, s.rdb, keys, args...).Err(); err != nil {
		return fmt.Errorf("load stock: %w", err)
	}
	return nil
}
