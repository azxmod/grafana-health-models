package azurehm

import (
	"strconv"
	"testing"
	"time"
)

func TestTTLCacheExpires(t *testing.T) {
	var c ttlCache[string]
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	if _, ok := c.get("k", now); ok {
		t.Fatal("empty cache has a value")
	}
	c.put("k", "v", now, time.Minute)
	if v, ok := c.get("k", now.Add(time.Minute)); !ok || v != "v" {
		t.Errorf("at the end of its time: %q %v", v, ok)
	}
	if _, ok := c.get("k", now.Add(time.Minute+time.Second)); ok {
		t.Error("still there after its ttl")
	}
}

func TestTTLCacheTTLPerValue(t *testing.T) {
	var c ttlCache[string]
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	c.put("answer", "a", now, time.Hour)
	c.put("failure", "f", now, time.Minute)
	later := now.Add(10 * time.Minute)
	if _, ok := c.get("failure", later); ok {
		t.Error("a failure is kept for less")
	}
	if _, ok := c.get("answer", later); !ok {
		t.Error("an answer is kept for an hour")
	}
}

func TestTTLCacheOwnMax(t *testing.T) {
	c := ttlCache[int]{max: 3}
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	for i := range 3 {
		c.put(strconv.Itoa(i), i, now, time.Hour)
	}
	c.put("new", 9, now, time.Hour)
	if len(c.entries) != 1 {
		t.Errorf("%d entries: a full cache of max 3 starts over", len(c.entries))
	}
	var d ttlCache[int]
	for i := range 3 {
		d.put(strconv.Itoa(i), i, now, time.Hour)
	}
	if len(d.entries) != 3 {
		t.Errorf("the zero value keeps up to ttlCacheMax, has %d", len(d.entries))
	}
}

func TestTTLCacheFullDropsExpiredFirst(t *testing.T) {
	var c ttlCache[int]
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	for i := range ttlCacheMax {
		ttl := time.Hour
		if i%2 == 0 {
			ttl = time.Second
		}
		c.put(strconv.Itoa(i), i, now, ttl)
	}
	later := now.Add(time.Minute)
	c.put("new", -1, later, time.Hour)
	if _, ok := c.get("1", later); !ok {
		t.Error("a fresh entry was dropped while expired ones were there")
	}
	if _, ok := c.get("0", later); ok {
		t.Error("an expired entry stayed")
	}
	// All fresh: it starts over rather than grow
	var f ttlCache[int]
	for i := range ttlCacheMax {
		f.put(strconv.Itoa(i), i, now, time.Hour)
	}
	f.put("new", -1, now, time.Hour)
	if _, ok := f.get("new", now); !ok || len(f.entries) != 1 {
		t.Errorf("%d entries after the cache started over", len(f.entries))
	}
}
