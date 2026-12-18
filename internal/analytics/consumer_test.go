package analytics

import (
	"context"
	"errors"
	"testing"
)

type fakeProcessor struct {
	events []TelemetryEvent
	err    error
}

func (f *fakeProcessor) ProcessEvent(_ context.Context, event TelemetryEvent) error {
	if f.err != nil {
		return f.err
	}
	f.events = append(f.events, event)
	return nil
}

func TestProcessMessage_Valid(t *testing.T) {
	proc := &fakeProcessor{}
	c := &Consumer{svc: proc}

	err := c.ProcessMessage(context.Background(),
		[]byte(`{"hive_id":"h1","device_id":"d1","timestamp":"2026-12-18T10:00:00Z","temperature_c":34}`))
	if err != nil {
		t.Fatalf("ProcessMessage: %v", err)
	}
	if len(proc.events) != 1 || proc.events[0].HiveID != "h1" {
		t.Errorf("unexpected events: %+v", proc.events)
	}
}

func TestProcessMessage_BadJSON(t *testing.T) {
	proc := &fakeProcessor{}
	c := &Consumer{svc: proc}

	err := c.ProcessMessage(context.Background(), []byte(`{broken`))
	if !errors.Is(err, ErrInvalidEvent) {
		t.Errorf("got %v, want ErrInvalidEvent", err)
	}
}

func TestProcessMessage_ProcessorError(t *testing.T) {
	proc := &fakeProcessor{err: errors.New("db down")}
	c := &Consumer{svc: proc}

	err := c.ProcessMessage(context.Background(),
		[]byte(`{"hive_id":"h1","device_id":"d1","timestamp":"2026-12-18T10:00:00Z"}`))
	if err == nil || errors.Is(err, ErrInvalidEvent) {
		t.Errorf("got %v, want transient error", err)
	}
}
