package mesh

import (
	"sync"
	"testing"
	"time"
)

func awaitDesktopSetupSlot163(t *testing.T, slot chan struct{}) {
	t.Helper()
	select {
	case slot <- struct{}{}:
		<-slot
	case <-time.After(5 * time.Second):
		t.Fatal("native setup slot remained busy after initialization completed")
	}
}

func TestRelayDesktopSetupSlot163(t *testing.T) {
	slot := make(chan struct{}, 1)
	first := new(desktopDuplication)
	allowOpen := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(allowOpen) })
	t.Cleanup(unblock)
	dispose := func(*desktopDuplication) {}
	start := enqueueDesktopSetup(display{}, slot, func(display) *desktopDuplication {
		<-allowOpen
		return first
	}, dispose)
	if start == nil {
		t.Fatal("first setup could not start")
	}
	t.Cleanup(start.cancel)
	openSecond := func(display) *desktopDuplication { return nil }
	if enqueueDesktopSetup(display{}, slot, openSecond, dispose) != nil {
		t.Fatal("second setup started while the native call was still blocked")
	}
	unblock()
	awaitDesktopSetupSlot163(t, slot)
	second := enqueueDesktopSetup(display{}, slot, openSecond, dispose)
	if second == nil {
		t.Fatal("unconsumed first result blocked the second setup")
	}
	t.Cleanup(second.cancel)
	awaitDesktopSetupSlot163(t, slot)
	select {
	case got := <-second.ready:
		if got != nil {
			t.Fatal("failed initialization should still signal a nil result")
		}
	default:
		t.Fatal("failed initialization did not signal completion")
	}
	select {
	case got := <-start.ready:
		if got != first {
			t.Fatal("first result ownership was lost")
		}
	default:
		t.Fatal("first result was not retained for its capture loop")
	}
}

func TestRelayDesktopSetupCancel163(t *testing.T) {
	for _, after := range []bool{false, true} {
		label := "during native setup"
		if after {
			label = "after completion"
		}
		t.Run(label, func(t *testing.T) {
			slot := make(chan struct{}, 1)
			disposed := make(chan *desktopDuplication, 2)
			want := new(desktopDuplication)
			allowOpen := make(chan struct{})
			unblock := sync.OnceFunc(func() { close(allowOpen) })
			t.Cleanup(unblock)
			start := enqueueDesktopSetup(display{}, slot, func(display) *desktopDuplication {
				<-allowOpen
				return want
			}, func(dup *desktopDuplication) { disposed <- dup })
			if start == nil {
				t.Fatal("setup could not start")
			}
			if after {
				unblock()
				awaitDesktopSetupSlot163(t, slot)
			}
			start.cancel()
			start.cancel()
			unblock()
			awaitDesktopSetupSlot163(t, slot)
			select {
			case got := <-disposed:
				if got != want {
					t.Fatal("wrong native handle released")
				}
			default:
				t.Fatal("canceled setup did not release its native handle")
			}
			if len(disposed) != 0 || len(start.ready) != 0 {
				t.Fatal("canceled handle was released twice or left buffered")
			}
		})
	}
}
