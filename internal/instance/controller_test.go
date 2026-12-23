package instance

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"cloud-manager/internal/calendar"
)

type fakeCalendar bool

func (c fakeCalendar) IsWorkingTimeFor(string, time.Time) bool { return bool(c) }

type fakeProvider struct {
	states  map[string]Server
	actions []string
}

func TestControllerReconcilesDifferentSchedulesInTheSameCycle(t *testing.T) {
	cal, err := calendar.NewCalendar("Europe/Moscow", nil, nil, &calendar.WorkHours{Start: "07:30", End: "18:30"},
		map[string]calendar.WorkHours{"late": {Start: "10:00", End: "22:00"}})
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeProvider{states: map[string]Server{
		"default": {ID: "default", Status: StatusActive},
		"late":    {ID: "late", Status: StatusShutoff},
	}}
	controller := NewController(provider, cal, []string{"default", "late"}, false, slog.New(slog.NewTextHandler(io.Discard, nil))).(*controller)
	now := time.Date(2026, 12, 22, 15, 30, 0, 0, time.UTC)
	if err := controller.runAt(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if want := []string{"stop:default", "start:late"}; !reflect.DeepEqual(provider.actions, want) {
		t.Fatalf("got %v, want %v", provider.actions, want)
	}
}

func (f *fakeProvider) Get(_ context.Context, id string) (Server, error) {
	server, ok := f.states[id]
	if !ok {
		return Server{}, errors.New("not found")
	}
	return server, nil
}
func (f *fakeProvider) Start(_ context.Context, id string) error {
	f.actions = append(f.actions, "start:"+id)
	return nil
}
func (f *fakeProvider) Stop(_ context.Context, id string) error {
	f.actions = append(f.actions, "stop:"+id)
	return nil
}

func TestController(t *testing.T) {
	for _, tc := range []struct {
		name             string
		workingTime, dry bool
		expected         []string
	}{
		{"during working time", true, false, []string{"start:off"}},
		{"outside working time", false, false, []string{"stop:on"}},
		{"dry-run", false, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &fakeProvider{states: map[string]Server{
				"off": {ID: "off", Status: StatusShutoff}, "on": {ID: "on", Status: StatusActive},
				"busy": {ID: "busy", Status: StatusActive, TaskState: "powering-off"}, "error": {ID: "error", Status: "ERROR"},
				"protected": {ID: "protected", Status: StatusActive},
			}}
			c := NewController(provider, fakeCalendar(tc.workingTime), []string{"off", "missing", "on", "busy", "error"}, tc.dry, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err := c.Run(context.Background()); err == nil {
				t.Fatal("expected error for missing server")
			}
			if !reflect.DeepEqual(provider.actions, tc.expected) {
				t.Fatalf("got %v, want %v", provider.actions, tc.expected)
			}
		})
	}
}
