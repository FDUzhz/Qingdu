package main

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestStartupFallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		if waitForPaint(make(chan struct{}), func() bool { return true }) {
			t.Fatal("a blank window was reported as ready")
		}
		if elapsed := time.Since(start); elapsed != 15*time.Second {
			t.Fatalf("fallback after %v, want 15s", elapsed)
		}
	})
}

func TestStartupRestore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		visible := func() bool {
			elapsed := time.Since(start)
			return elapsed < 12*time.Second || elapsed >= time.Minute
		}
		if waitForPaint(make(chan struct{}), visible) {
			t.Fatal("restoring the window alone should not indicate a paint")
		}
		if elapsed := time.Since(start); elapsed != 75*time.Second {
			t.Fatalf("fallback after %v, want a full 15s after restore", elapsed)
		}
	})
}

func TestStartupPaintAcknowledged(t *testing.T) {
	for _, paintAt := range []time.Duration{time.Second, 20 * time.Second, 62 * time.Second} {
		t.Run(paintAt.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				ready := make(chan struct{})
				time.AfterFunc(paintAt, func() { close(ready) })
				if !waitForPaint(ready, func() bool { return time.Since(start) >= time.Minute }) {
					t.Fatal("startup ignored a paint acknowledgement")
				}
				if elapsed := time.Since(start); elapsed != paintAt {
					t.Fatalf("ready after %v, want %v", elapsed, paintAt)
				}
			})
		})
	}
}

func TestStartupPaintAtTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		ready := make(chan struct{})
		if !waitForPaint(ready, func() bool {
			if time.Since(start) == 15*time.Second {
				close(ready)
			}
			return true
		}) {
			t.Fatal("a paint received during the final visibility check should prevent fallback")
		}
	})
}

func TestCompatibilityDPI(t *testing.T) {
	for _, tc := range []struct{ dpi, width, font, button uintptr }{
		{96, 376, 16, 166},
		{120, 470, 20, 208},
		{144, 564, 24, 249},
		{192, 752, 32, 332},
	} {
		if dpiPixels(376, tc.dpi) != tc.width || dpiPixels(16, tc.dpi) != tc.font || dpiPixels(166, tc.dpi) != tc.button {
			t.Errorf("incorrect compatibility window scaling at %d DPI", tc.dpi)
		}
	}
}
