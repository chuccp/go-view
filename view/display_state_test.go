package view

import "testing"

func TestDisplayStateAppliesOnlyLatestValueOnPaint(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 40, nil)
	target := NewView(ctx)
	host.SetContentView(target)
	var values []int
	state := NewDisplayState(target, func(value int) {
		values = append(values, value)
	})
	state.Store(1)
	state.Store(2)
	state.Store(3)
	host.Paint(&fakeCanvas{})
	if len(values) != 1 || values[0] != 3 {
		t.Fatalf("applied values = %v, want [3]", values)
	}
}

func TestDisplayStateDoesNotApplyInitialZeroBeforeStore(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 40, nil)
	target := NewView(ctx)
	host.SetContentView(target)
	calls := 0
	state := NewDisplayState(target, func(int) {
		calls++
	})

	host.Paint(&fakeCanvas{})
	if calls != 0 {
		t.Fatalf("initial DisplayState value applied %d times, want 0", calls)
	}

	state.Store(7)
	host.Paint(&fakeCanvas{})
	if calls != 1 {
		t.Fatalf("stored DisplayState value applied %d times, want 1", calls)
	}
}

func TestDisplayStateCommitSchedulesNextFrame(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 40, nil)
	target := NewView(ctx)
	host.SetContentView(target)
	var (
		values []int
		state  *DisplayState[int]
	)
	state = NewDisplayState(target, func(value int) {
		values = append(values, value)
		if value < 3 {
			state.Store(value + 1)
		}
	})
	state.Store(1)

	for len(values) < 3 {
		host.Paint(&fakeCanvas{})
		if host.PendingRefresh() != (len(values) < 3) {
			t.Fatalf("pending=%v after applying %v", host.PendingRefresh(), values)
		}
	}
	if !slicesEqual(values, []int{1, 2, 3}) {
		t.Fatalf("applied values = %v", values)
	}
}

func slicesEqual(left, right []int) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
