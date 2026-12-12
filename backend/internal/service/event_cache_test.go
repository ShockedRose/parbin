package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"parbin/backend/internal/cache"
	"parbin/backend/internal/store"
)

func TestListEventsCachesResults(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventRepository{events: []store.Event{{
		ID:        "event-1",
		Title:     "Cached event",
		StartsAt:  time.Date(2030, time.January, 2, 10, 0, 0, 0, time.UTC),
		EndsAt:    time.Date(2030, time.January, 2, 11, 0, 0, 0, time.UTC),
		CreatedAt: time.Date(2029, time.December, 1, 9, 0, 0, 0, time.UTC),
	}}}
	svc := newTestEventService(repo, &fakeSuggestionRepository{events: repo})

	first, err := svc.ListEvents(ctx)
	if err != nil {
		t.Fatalf("first list: %v", err)
	}
	second, err := svc.ListEvents(ctx)
	if err != nil {
		t.Fatalf("second list: %v", err)
	}

	if repo.listUpcomingCalls != 1 {
		t.Fatalf("expected one store read, got %d", repo.listUpcomingCalls)
	}
	if len(second) != 1 || second[0].ID != first[0].ID {
		t.Fatalf("unexpected cached events: %#v", second)
	}
	if !second[0].StartsAt.Equal(first[0].StartsAt) {
		t.Fatalf("cached start time changed: %v != %v", second[0].StartsAt, first[0].StartsAt)
	}
}

func TestListPastEventsCachesResults(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventRepository{events: []store.Event{{ID: "past-1"}}}
	svc := newTestEventService(repo, &fakeSuggestionRepository{events: repo})

	if _, err := svc.ListPastEvents(ctx); err != nil {
		t.Fatalf("first list: %v", err)
	}
	if _, err := svc.ListPastEvents(ctx); err != nil {
		t.Fatalf("second list: %v", err)
	}

	if repo.listPastCalls != 1 {
		t.Fatalf("expected one store read, got %d", repo.listPastCalls)
	}
}

func TestGetEventCachesResults(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventRepository{events: []store.Event{{ID: "event-1", Title: "Cached event"}}}
	svc := newTestEventService(repo, &fakeSuggestionRepository{events: repo})

	if _, err := svc.GetEvent(ctx, "event-1"); err != nil {
		t.Fatalf("first get: %v", err)
	}
	if _, err := svc.GetEvent(ctx, "event-1"); err != nil {
		t.Fatalf("second get: %v", err)
	}

	if repo.getCalls != 1 {
		t.Fatalf("expected one store read, got %d", repo.getCalls)
	}
}

func TestCreateEventInvalidatesCache(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventRepository{}
	svc := newTestEventService(repo, &fakeSuggestionRepository{events: repo})

	if _, err := svc.ListEvents(ctx); err != nil {
		t.Fatalf("prime cache: %v", err)
	}
	if _, err := svc.CreateEvent(ctx, testEventPayload()); err != nil {
		t.Fatalf("create event: %v", err)
	}
	if _, err := svc.ListEvents(ctx); err != nil {
		t.Fatalf("list after create: %v", err)
	}

	if repo.listUpcomingCalls != 2 {
		t.Fatalf("expected cache to be cleared, store reads = %d", repo.listUpcomingCalls)
	}
}

func TestUpdateEventInvalidatesCache(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventRepository{events: []store.Event{{ID: "event-1", Title: "Before"}}}
	svc := newTestEventService(repo, &fakeSuggestionRepository{events: repo})

	if _, err := svc.GetEvent(ctx, "event-1"); err != nil {
		t.Fatalf("prime cache: %v", err)
	}
	if _, err := svc.UpdateEvent(ctx, "event-1", testEventPayload()); err != nil {
		t.Fatalf("update event: %v", err)
	}
	if _, err := svc.GetEvent(ctx, "event-1"); err != nil {
		t.Fatalf("get after update: %v", err)
	}

	if repo.getCalls != 2 {
		t.Fatalf("expected cache to be cleared, store reads = %d", repo.getCalls)
	}
}

func TestApproveSuggestionInvalidatesCache(t *testing.T) {
	ctx := context.Background()
	repo := &fakeEventRepository{}
	suggestions := &fakeSuggestionRepository{events: repo}
	svc := newTestEventService(repo, suggestions)

	if _, err := svc.ListEvents(ctx); err != nil {
		t.Fatalf("prime cache: %v", err)
	}
	if _, _, err := svc.ApproveSuggestion(ctx, "suggestion-1", "admin-1"); err != nil {
		t.Fatalf("approve suggestion: %v", err)
	}
	if _, err := svc.ListEvents(ctx); err != nil {
		t.Fatalf("list after approval: %v", err)
	}

	if repo.listUpcomingCalls != 2 {
		t.Fatalf("expected cache to be cleared, store reads = %d", repo.listUpcomingCalls)
	}
}

func newTestEventService(events eventRepository, suggestions suggestionRepository) *EventService {
	return NewEventService(events, suggestions, nil, nil, cache.NewMemory(), time.UTC, "UTC")
}

func testEventPayload() EventPayload {
	return EventPayload{
		Title:   "New event",
		Date:    "2030-01-02T10:00",
		EndDate: "2030-01-02T11:00",
	}
}

type fakeEventRepository struct {
	events            []store.Event
	listUpcomingCalls int
	listPastCalls     int
	getCalls          int
	createCalls       int
	updateCalls       int
}

func (f *fakeEventRepository) ListUpcoming(_ context.Context, _ time.Time) ([]store.Event, error) {
	f.listUpcomingCalls++
	return f.events, nil
}

func (f *fakeEventRepository) ListPastRecent(_ context.Context, _ time.Time, _ int) ([]store.Event, error) {
	f.listPastCalls++
	return f.events, nil
}

func (f *fakeEventRepository) Get(_ context.Context, id string) (store.Event, error) {
	f.getCalls++
	for _, event := range f.events {
		if event.ID == id {
			return event, nil
		}
	}
	return store.Event{}, store.ErrNotFound
}

func (f *fakeEventRepository) Create(_ context.Context, input store.EventInput) (store.Event, error) {
	f.createCalls++
	event := store.Event{
		ID:       "created-event",
		Title:    input.Title,
		StartsAt: input.StartsAt,
		EndsAt:   input.EndsAt,
	}
	f.events = append(f.events, event)
	return event, nil
}

func (f *fakeEventRepository) Update(_ context.Context, id string, input store.EventInput) (store.Event, error) {
	f.updateCalls++
	for index, event := range f.events {
		if event.ID == id {
			event.Title = input.Title
			event.StartsAt = input.StartsAt
			event.EndsAt = input.EndsAt
			f.events[index] = event
			return event, nil
		}
	}
	return store.Event{}, store.ErrNotFound
}

type fakeSuggestionRepository struct {
	events *fakeEventRepository
}

func (f *fakeSuggestionRepository) Create(_ context.Context, _ store.EventInput) (store.EventSuggestion, error) {
	return store.EventSuggestion{}, nil
}

func (f *fakeSuggestionRepository) ListDistinctSourceEventPages(_ context.Context) ([]string, error) {
	return nil, nil
}

func (f *fakeSuggestionRepository) List(_ context.Context) ([]store.EventSuggestion, error) {
	return nil, nil
}

func (f *fakeSuggestionRepository) Approve(_ context.Context, suggestionID, _ string) (store.EventSuggestion, store.Event, error) {
	if f.events == nil {
		return store.EventSuggestion{}, store.Event{}, errors.New("missing event repository")
	}
	event := store.Event{ID: "approved-event", Title: suggestionID}
	f.events.events = append(f.events.events, event)
	return store.EventSuggestion{ID: suggestionID, Status: store.SuggestionStatusApproved}, event, nil
}

func (f *fakeSuggestionRepository) Reject(_ context.Context, suggestionID, _ string) (store.EventSuggestion, error) {
	return store.EventSuggestion{ID: suggestionID, Status: store.SuggestionStatusRejected}, nil
}
