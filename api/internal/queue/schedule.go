package queue

import (
	"context"
	"sync"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/event"
)

const scheduleTTL = 5 * time.Second

type cachedSchedule struct {
	event   event.Event
	expires time.Time
}

type scheduleCache struct {
	events  Events
	mu      sync.Mutex
	entries map[string]cachedSchedule
}

func newScheduleCache(events Events) *scheduleCache {
	return &scheduleCache{events: events, entries: make(map[string]cachedSchedule)}
}

func (c *scheduleCache) Schedule(ctx context.Context, id string) (event.Event, error) {
	c.mu.Lock()
	cached, ok := c.entries[id]
	c.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return cached.event, nil
	}
	e, err := c.events.Schedule(ctx, id)
	if err != nil {
		return event.Event{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[e.ID] = cachedSchedule{event: e, expires: time.Now().Add(scheduleTTL)}
	return e, nil
}
