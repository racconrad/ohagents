package hub

import "time"

const (
	replayMaxEvents = 2048
	replayMaxBytes  = 4 << 20
)

// replayBuffer keeps the most recent stream events so a reconnecting client can catch up.
// It is not synchronized; the broker's mutex guards it.
type replayBuffer struct {
	events    []StreamEvent
	bytes     int
	last      uint64
	maxEvents int
	maxBytes  int
}

func eventSize(ev StreamEvent) int { return len(ev.Text) + len(ev.TaskID) + len(ev.AgentID) + 64 }

// add stamps ev with the next id and stores it, evicting the oldest events past the limits.
func (r *replayBuffer) add(ev StreamEvent) StreamEvent {
	r.seed()
	r.last++
	ev.ID = r.last
	r.events = append(r.events, ev)
	r.bytes += eventSize(ev)
	maxEvents, maxBytes := r.maxEvents, r.maxBytes
	if maxEvents <= 0 {
		maxEvents = replayMaxEvents
	}
	if maxBytes <= 0 {
		maxBytes = replayMaxBytes
	}
	drop := 0
	for drop < len(r.events) && (len(r.events)-drop > maxEvents || r.bytes > maxBytes) {
		r.bytes -= eventSize(r.events[drop])
		r.events[drop] = StreamEvent{}
		drop++
	}
	r.events = r.events[drop:]
	return ev
}

// seed starts ids at the clock so ids from a previous hub process stay below every new id;
// a client resuming across a restart is then told to resync instead of being replayed wrongly.
func (r *replayBuffer) seed() {
	if r.last == 0 {
		r.last = uint64(time.Now().UnixMicro())
	}
}

// since returns the events after id and the newest id. ok is false when id is no longer
// covered by the buffer (evicted, or from another hub process), so the caller must resync.
func (r *replayBuffer) since(id uint64) (events []StreamEvent, latest uint64, ok bool) {
	r.seed()
	first := r.last + 1
	if len(r.events) > 0 {
		first = r.events[0].ID
	}
	if id > r.last || id+1 < first {
		return nil, r.last, false
	}
	return append([]StreamEvent(nil), r.events[id+1-first:]...), r.last, true
}
