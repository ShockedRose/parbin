package service

import (
	"bytes"
	"context"
	"encoding/gob"
	"log"
	"time"

	"parbin/backend/internal/cache"
	"parbin/backend/internal/store"
)

const (
	eventCachePrefix         = "events:"
	eventCacheUpcomingKey    = eventCachePrefix + "upcoming"
	eventCachePastKey        = eventCachePrefix + "past"
	eventCacheEventKeyPrefix = eventCachePrefix + "event:"
)

// eventCache is the cache-aside layer for event reads. It owns the cache keys
// and payload encoding; the service only asks it for events, so the storage
// provider stays behind cache.Cache.
type eventCache struct {
	store cache.Cache
}

func newEventCache(store cache.Cache) eventCache {
	return eventCache{store: store}
}

func (c eventCache) list(
	ctx context.Context,
	key string,
	ttl time.Duration,
	load func() ([]store.Event, error),
) ([]store.Event, error) {
	if data, found, err := c.store.Get(ctx, key); err != nil {
		log.Printf("event cache get %q: %v", key, err)
	} else if found {
		var events []store.Event
		if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&events); err != nil {
			log.Printf("event cache decode %q: %v", key, err)
		} else {
			return events, nil
		}
	}

	events, err := load()
	if err != nil {
		return nil, err
	}

	c.set(ctx, key, events, ttl)
	return events, nil
}

func (c eventCache) event(
	ctx context.Context,
	id string,
	ttl time.Duration,
	load func() (store.Event, error),
) (store.Event, error) {
	key := eventCacheEventKeyPrefix + id
	if data, found, err := c.store.Get(ctx, key); err != nil {
		log.Printf("event cache get %q: %v", key, err)
	} else if found {
		var event store.Event
		if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&event); err != nil {
			log.Printf("event cache decode %q: %v", key, err)
		} else {
			return event, nil
		}
	}

	event, err := load()
	if err != nil {
		return store.Event{}, err
	}

	c.set(ctx, key, event, ttl)
	return event, nil
}

func (c eventCache) set(ctx context.Context, key string, value any, ttl time.Duration) {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(value); err != nil {
		log.Printf("event cache encode %q: %v", key, err)
		return
	}

	if err := c.store.Set(ctx, key, buf.Bytes(), ttl); err != nil {
		log.Printf("event cache set %q: %v", key, err)
	}
}

// invalidate drops every cached event read. It runs after mutations so the
// next request loads fresh rows from Postgres.
func (c eventCache) invalidate(ctx context.Context) {
	if err := c.store.DeletePrefix(ctx, eventCachePrefix); err != nil {
		log.Printf("event cache invalidate: %v", err)
	}
}
