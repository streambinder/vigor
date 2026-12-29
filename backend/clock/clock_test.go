package clock

import (
	"sync"
	"testing"
	"time"
)

func TestNowDefaultsToRealTime(t *testing.T) {
	before := time.Now()
	got := Now()
	after := time.Now()
	if got.Before(before) || got.After(after) {
		t.Fatalf("Now() = %v, want between %v and %v", got, before, after)
	}
}

func TestInstallAndRestore(t *testing.T) {
	fixed := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	restore := Install(func() time.Time { return fixed })
	if got := Now(); !got.Equal(fixed) {
		t.Fatalf("Now() with installed source = %v, want %v", got, fixed)
	}
	restore()
	before := time.Now()
	got := Now()
	after := time.Now()
	if got.Before(before) || got.After(after) {
		t.Fatalf("Now() after restore = %v, want real time between %v and %v", got, before, after)
	}
	// A second restore must not clobber a source installed after it.
	second := time.Date(2028, 6, 7, 8, 9, 10, 0, time.UTC)
	restoreSecond := Install(func() time.Time { return second })
	defer restoreSecond()
	restore()
	if got := Now(); !got.Equal(second) {
		t.Fatalf("Now() after stale restore = %v, want %v", got, second)
	}
}

func TestInstallNilRestoresRealTime(t *testing.T) {
	fixed := time.Date(2027, 3, 4, 5, 6, 7, 0, time.UTC)
	restoreFake := Install(func() time.Time { return fixed })
	defer restoreFake()

	restoreNil := Install(nil)
	before := time.Now()
	got := Now()
	after := time.Now()
	if got.Before(before) || got.After(after) {
		t.Fatalf("Now() with nil source = %v, want real time between %v and %v", got, before, after)
	}
	restoreNil()
	if got := Now(); !got.Equal(fixed) {
		t.Fatalf("Now() after restoring nil install = %v, want %v", got, fixed)
	}
}

func TestNestedInstallRestoresPrevious(t *testing.T) {
	outer := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	inner := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	restoreOuter := Install(func() time.Time { return outer })
	defer restoreOuter()
	restoreInner := Install(func() time.Time { return inner })
	if got := Now(); !got.Equal(inner) {
		t.Fatalf("Now() = %v, want inner %v", got, inner)
	}
	restoreInner()
	if got := Now(); !got.Equal(outer) {
		t.Fatalf("Now() after inner restore = %v, want outer %v", got, outer)
	}
}

func TestFakeSetAndAdvance(t *testing.T) {
	start := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	fake := NewFake(start)
	if got := fake.Now(); !got.Equal(start) {
		t.Fatalf("fake.Now() = %v, want %v", got, start)
	}

	restore := Install(fake.Now)
	defer restore()
	if got := Now(); !got.Equal(start) {
		t.Fatalf("Now() driven by fake = %v, want %v", got, start)
	}

	fake.Advance(48 * time.Hour)
	if got, want := Now(), start.Add(48*time.Hour); !got.Equal(want) {
		t.Fatalf("Now() after Advance(48h) = %v, want %v", got, want)
	}

	fake.Advance(-time.Hour)
	if got, want := fake.Now(), start.Add(47*time.Hour); !got.Equal(want) {
		t.Fatalf("fake.Now() after Advance(-1h) = %v, want %v", got, want)
	}

	set := time.Date(2030, 12, 31, 23, 59, 59, 0, time.UTC)
	fake.Set(set)
	if got := Now(); !got.Equal(set) {
		t.Fatalf("Now() after Set = %v, want %v", got, set)
	}
}

func TestConcurrentUse(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := NewFake(start)
	restore := Install(fake.Now)
	defer restore()

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				_ = Now()
				_ = fake.Now()
				fake.Advance(time.Minute)
			}
		}()
	}
	// Concurrent install/restore of the same source must not race Now.
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				Install(fake.Now)()
			}
		}()
	}
	wg.Wait()

	// The eight advancing goroutines each added 100 minutes; the
	// install/restore churn ends back on the fake.
	restore()
	if got, want := fake.Now(), start.Add(800*time.Minute); !got.Equal(want) {
		t.Fatalf("fake.Now() = %v, want %v", got, want)
	}
}
