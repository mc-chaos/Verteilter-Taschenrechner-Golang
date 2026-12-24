package backend

import (
	"context"
	"regexp"
)

// uuidPattern matches the canonical 8-4-4-4-12 UUID form the calculationId
// must have.
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// fakeStore records every Save call. It appends "save" to the shared event log
// before it can fail, so the ordering and side-effect assertions see the call.
type fakeStore struct {
	saveCalls int
	saved     []Calculation
	err       error
	events    *[]string
}

func (f *fakeStore) Save(_ context.Context, c Calculation) error {
	f.saveCalls++
	f.record("save")
	if f.err != nil {
		return f.err
	}
	f.saved = append(f.saved, c)
	return nil
}

func (f *fakeStore) record(event string) {
	if f.events != nil {
		*f.events = append(*f.events, event)
	}
}

// fakePublisher records every Publish call, including the id it received.
type fakePublisher struct {
	publishCalls int
	ids          []string
	payloads     [][]byte
	err          error
	events       *[]string
}

func (f *fakePublisher) Publish(_ context.Context, id string, payload []byte) error {
	f.publishCalls++
	if f.events != nil {
		*f.events = append(*f.events, "publish")
	}
	if f.err != nil {
		return f.err
	}
	f.ids = append(f.ids, id)
	f.payloads = append(f.payloads, payload)
	return nil
}
