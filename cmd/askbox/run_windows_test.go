package main

import (
	"context"
	"errors"
	"golang.org/x/sys/windows/svc"
	"testing"
	"time"
)

func TestServiceControls(t *testing.T) {
	for _, command := range []svc.Cmd{svc.Stop, svc.Shutdown} {
		h := handler{start: func(ctx context.Context) error { <-ctx.Done(); return nil }}
		commands := make(chan svc.ChangeRequest, 2)
		states := make(chan svc.Status, 5)
		done := make(chan bool, 1)
		go func() { failed, code := h.Execute(nil, commands, states); done <- (!failed && code == 0) }()
		commands <- svc.ChangeRequest{Cmd: svc.Interrogate, CurrentStatus: svc.Status{State: svc.Running}}
		commands <- svc.ChangeRequest{Cmd: command}
		for _, expected := range []svc.State{svc.StartPending, svc.Running, svc.Running, svc.StopPending} {
			select {
			case actual := <-states:
				if actual.State != expected {
					t.Fatal(actual)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("missing service status")
			}
		}
		select {
		case ok := <-done:
			if !ok {
				t.Fatal(h.err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("service did not stop")
		}
	}
	h := handler{start: func(context.Context) error { return errors.New("startup failure") }}
	failed, code := h.Execute(nil, nil, make(chan svc.Status, 2))
	if !failed || code == 0 || h.err == nil {
		t.Fatal(failed, code)
	}
}
