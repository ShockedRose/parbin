package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"parbin/backend/internal/cache"
	"parbin/backend/internal/store"
)

type EventPayload struct {
	Title           string
	Description     string
	Date            string
	EndDate         string
	Location        string
	Image           string
	Tags            []string
	SourceEventPage string
}

type eventRepository interface {
	ListUpcoming(ctx context.Context, from time.Time) ([]store.Event, error)
	ListPastRecent(ctx context.Context, before time.Time, limit int) ([]store.Event, error)
	Get(ctx context.Context, id string) (store.Event, error)
	Create(ctx context.Context, input store.EventInput) (store.Event, error)
	Update(ctx context.Context, id string, input store.EventInput) (store.Event, error)
}

type suggestionRepository interface {
	Create(ctx context.Context, input store.EventInput) (store.EventSuggestion, error)
	ListDistinctSourceEventPages(ctx context.Context) ([]string, error)
	List(ctx context.Context) ([]store.EventSuggestion, error)
	Approve(ctx context.Context, suggestionID, adminID string) (store.EventSuggestion, store.Event, error)
	Reject(ctx context.Context, suggestionID, adminID string) (store.EventSuggestion, error)
}

type EventService struct {
	events      eventRepository
	suggestions suggestionRepository
	dashboard   *store.DashboardStore
	tags        *store.TagStore
	eventCache  eventCache
	location    *time.Location
	timezone    string
}

func NewEventService(
	events eventRepository,
	suggestions suggestionRepository,
	dashboard *store.DashboardStore,
	tags *store.TagStore,
	eventCache cache.Cache,
	location *time.Location,
	timezone string,
) *EventService {
	return &EventService{
		events:      events,
		suggestions: suggestions,
		dashboard:   dashboard,
		tags:        tags,
		eventCache:  newEventCache(eventCache),
		location:    location,
		timezone:    timezone,
	}
}

func startOfTodayInAppTimezone(loc *time.Location) time.Time {
	now := time.Now().In(loc)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
}

// eventCacheTTL keeps cached lists valid for the rest of the current day.
// Upcoming and past feeds move at local midnight, so the entries expire then.
func (s *EventService) eventCacheTTL() time.Duration {
	loc := s.location
	now := time.Now().In(loc)
	nextMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, loc)
	ttl := nextMidnight.Sub(now)
	if ttl <= 0 {
		return time.Minute
	}
	return ttl
}

func (s *EventService) ListTags(ctx context.Context) ([]store.Tag, error) {
	return s.tags.List(ctx)
}

func (s *EventService) ListEvents(ctx context.Context) ([]store.Event, error) {
	from := startOfTodayInAppTimezone(s.location)
	return s.eventCache.list(ctx, eventCacheUpcomingKey, s.eventCacheTTL(), func() ([]store.Event, error) {
		return s.events.ListUpcoming(ctx, from)
	})
}

func (s *EventService) ListPastEvents(ctx context.Context) ([]store.Event, error) {
	before := startOfTodayInAppTimezone(s.location)
	return s.eventCache.list(ctx, eventCachePastKey, s.eventCacheTTL(), func() ([]store.Event, error) {
		return s.events.ListPastRecent(ctx, before, 10)
	})
}

func (s *EventService) GetEvent(ctx context.Context, id string) (store.Event, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return store.Event{}, fmt.Errorf("%w: event id is required", ErrValidation)
	}

	return s.eventCache.event(ctx, id, s.eventCacheTTL(), func() (store.Event, error) {
		return s.events.Get(ctx, id)
	})
}

func (s *EventService) UpdateEvent(ctx context.Context, id string, payload EventPayload) (store.Event, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return store.Event{}, fmt.Errorf("%w: event id is required", ErrValidation)
	}

	input, err := buildEventInput(payload, s.location)
	if err != nil {
		return store.Event{}, err
	}

	event, err := s.events.Update(ctx, id, input)
	if err != nil {
		return store.Event{}, err
	}

	s.eventCache.invalidate(ctx)
	return event, nil
}

func (s *EventService) CreateEvent(ctx context.Context, payload EventPayload) (store.Event, error) {
	input, err := buildEventInput(payload, s.location)
	if err != nil {
		return store.Event{}, err
	}

	event, err := s.events.Create(ctx, input)
	if err != nil {
		return store.Event{}, err
	}

	s.eventCache.invalidate(ctx)
	return event, nil
}

func (s *EventService) CreateSuggestion(ctx context.Context, payload EventPayload) (store.EventSuggestion, error) {
	input, err := buildEventInput(payload, s.location)
	if err != nil {
		return store.EventSuggestion{}, err
	}

	return s.suggestions.Create(ctx, input)
}

func (s *EventService) ListDistinctSourceEventPages(ctx context.Context) ([]string, error) {
	return s.suggestions.ListDistinctSourceEventPages(ctx)
}

func (s *EventService) ListSuggestions(ctx context.Context) ([]store.EventSuggestion, error) {
	return s.suggestions.List(ctx)
}

func (s *EventService) ApproveSuggestion(ctx context.Context, suggestionID, adminID string) (store.EventSuggestion, store.Event, error) {
	suggestionID = strings.TrimSpace(suggestionID)
	if suggestionID == "" {
		return store.EventSuggestion{}, store.Event{}, fmt.Errorf("%w: suggestion id is required", ErrValidation)
	}

	suggestion, event, err := s.suggestions.Approve(ctx, suggestionID, adminID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.EventSuggestion{}, store.Event{}, store.ErrNotFound
		}
		if errors.Is(err, store.ErrConflict) {
			return store.EventSuggestion{}, store.Event{}, store.ErrConflict
		}
		return store.EventSuggestion{}, store.Event{}, err
	}

	s.eventCache.invalidate(ctx)
	return suggestion, event, nil
}

func (s *EventService) RejectSuggestion(ctx context.Context, suggestionID, adminID string) (store.EventSuggestion, error) {
	suggestionID = strings.TrimSpace(suggestionID)
	if suggestionID == "" {
		return store.EventSuggestion{}, fmt.Errorf("%w: suggestion id is required", ErrValidation)
	}

	suggestion, err := s.suggestions.Reject(ctx, suggestionID, adminID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.EventSuggestion{}, store.ErrNotFound
		}
		if errors.Is(err, store.ErrConflict) {
			return store.EventSuggestion{}, store.ErrConflict
		}
		return store.EventSuggestion{}, err
	}

	return suggestion, nil
}

func buildEventInput(payload EventPayload, location *time.Location) (store.EventInput, error) {
	title := strings.TrimSpace(payload.Title)
	date := strings.TrimSpace(payload.Date)
	endDate := strings.TrimSpace(payload.EndDate)
	if title == "" || date == "" || endDate == "" {
		return store.EventInput{}, fmt.Errorf("%w: title, date and endDate are required", ErrValidation)
	}

	startsAt, err := parseDateTime(date, location)
	if err != nil {
		return store.EventInput{}, fmt.Errorf("%w: invalid date", ErrValidation)
	}

	endsAt, err := parseDateTime(endDate, location)
	if err != nil {
		return store.EventInput{}, fmt.Errorf("%w: invalid endDate", ErrValidation)
	}

	if endsAt.Before(startsAt) {
		return store.EventInput{}, fmt.Errorf("%w: endDate must be after date", ErrValidation)
	}

	tags, err := cleanTags(payload.Tags)
	if err != nil {
		return store.EventInput{}, err
	}

	return store.EventInput{
		Title:           title,
		Description:     strings.TrimSpace(payload.Description),
		StartsAt:        startsAt,
		EndsAt:          endsAt,
		Location:        strings.TrimSpace(payload.Location),
		ImageURL:        strings.TrimSpace(payload.Image),
		Tags:            tags,
		SourceEventPage: strings.TrimSpace(payload.SourceEventPage),
	}, nil
}

func parseDateTime(value string, location *time.Location) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed, nil
	}

	layouts := []string{"2006-01-02T15:04", "2006-01-02T15:04:05"}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, fmt.Errorf("unsupported datetime format")
}

const maxEventTags = 6

func cleanTags(tags []string) ([]string, error) {
	cleaned := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))

	for _, tag := range tags {
		normalized := strings.TrimSpace(tag)
		if normalized == "" {
			continue
		}
		// Dedup only within this payload. Existing catalog rows keep their
		// exact names, including case and spelling variants.
		key := strings.ToLower(normalized)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		cleaned = append(cleaned, normalized)
	}

	if len(cleaned) > maxEventTags {
		return nil, fmt.Errorf("%w: at most %d tags are allowed", ErrValidation, maxEventTags)
	}

	return cleaned, nil
}
