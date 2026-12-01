package healthmodels

import (
	"context"
	"sort"
	"sync"
	"time"
)

// MemorySettled is a SettledStore in memory, for tests and for tools that read a source without the app's database.
// Windows are never expired.
type MemorySettled struct {
	mu   sync.Mutex
	rows map[SettledKey]map[int64]SettledWindow
	// Fail, when set, is returned by every call (a store that can't be reached).
	Fail error
	// Gets and Puts count the calls.
	Gets, Puts int
}

var _ SettledStore = (*MemorySettled)(nil)

func (m *MemorySettled) Settled(_ context.Context, key SettledKey, from, to time.Time) ([]SettledWindow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Gets++
	if m.Fail != nil {
		return nil, m.Fail
	}
	var out []SettledWindow
	for us, w := range m.rows[key] {
		if t := time.UnixMicro(us); !t.Before(from) && t.Before(to) {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

func (m *MemorySettled) Settle(_ context.Context, key SettledKey, ws []SettledWindow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Puts++
	if m.Fail != nil {
		return m.Fail
	}
	if m.rows == nil {
		m.rows = map[SettledKey]map[int64]SettledWindow{}
	}
	if m.rows[key] == nil {
		m.rows[key] = map[int64]SettledWindow{}
	}
	for _, w := range ws {
		if _, ok := m.rows[key][w.Start.UnixMicro()]; !ok {
			m.rows[key][w.Start.UnixMicro()] = w
		}
	}
	return nil
}

// Windows is how many windows are stored for the key.
func (m *MemorySettled) Windows(key SettledKey) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rows[key])
}

// Total is how many windows are stored, whatever the series.
func (m *MemorySettled) Total() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, w := range m.rows {
		n += len(w)
	}
	return n
}
