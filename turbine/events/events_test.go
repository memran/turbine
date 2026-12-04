package events

import "testing"

func TestDispatcherRemove(t *testing.T) {
	d := New(nil) // nil logger: Dispatch must not nil-deref
	calls := 0
	l1 := func(Event) error { calls++; return nil }
	l2 := func(Event) error { calls += 2; return nil }

	d.Listen("evt", l1)
	d.Listen("evt", l2)
	d.Remove("evt", l1)
	d.Dispatch(Event{Name: "evt"})

	if calls != 2 {
		t.Fatalf("expected only the remaining listener to run, calls = %d", calls)
	}
}

func TestDispatcherRecoversPanicsWithoutLogger(t *testing.T) {
	d := New(nil)
	d.Listen("boom", func(Event) error { panic("boom") })
	d.Dispatch(Event{Name: "boom"}) // must not panic
}
