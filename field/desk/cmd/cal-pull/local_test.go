//go:build !js && !windows

package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

// CAL_TEST_BIN is opt-in. No default home, calx connection settings or credentials
// from the parent process are inherited by the temporary Rust instance.
func TestLocalCal(t *testing.T) {
	bin := os.Getenv("CAL_TEST_BIN")
	if bin == "" {
		t.Skip("set CAL_TEST_BIN to a calx binary for the isolated integration test")
	}
	bin, err := filepath.Abs(bin)
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	run := func(args ...string) *exec.Cmd {
		flags := []string{"--profiles-dir", temp, "--profile", "test"}
		cmd := exec.CommandContext(ctx, bin, append(flags, args...)...)
		cmd.Dir = temp
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + temp, "AUMN_CAL_LOCAL_DEV=1", "RUST_LOG=error"}
		return cmd
	}
	execute := func(args ...string) []byte {
		t.Helper()
		buf, err := run(args...).Output()
		if err != nil {
			t.Fatalf("%s: %v", args[0], err)
		}
		return buf
	}
	add := func(args ...string) string {
		t.Helper()
		var r struct{ ID string }
		if json.Unmarshal(execute(append(args, "--json")...), &r) != nil || r.ID == "" {
			t.Fatalf("missing ID for %s", args[0])
		}
		return r.ID
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host := probe.Addr().String()
	probe.Close()
	execute("init", "--listen", host)
	p := run("serve")
	if err = p.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = p.Wait() }()
	url := "http://" + host
	ready := false
	for range 100 {
		probe := &http.Client{Timeout: 150 * time.Millisecond}
		if response, err := probe.Get(url + "/healthz"); err == nil {
			_ = response.Body.Close()
			if response.StatusCode == 200 {
				ready = true
				break
			}
		}
		time.Sleep(45 * time.Millisecond)
	}
	if !ready {
		t.Fatal("temporary calx did not start")
	}
	goal := add("add-goal", "--title", "TEST-Goal")
	track := add("add-tracking", "--title", "TEST-Track", "--goal-id", goal, "--state", "state 1")
	execute("track-update", track, "--state", "state 2", "--json")
	const rule = "FREQ=WEEKLY;COUNT=4"
	event := add("add-event", "--title", "TEST-Event", "--start", "2026-12-26 13:30", "--end", "2026-12-26 14:30",
		"--location", "TEST-Room", "--rrule", rule, "--remind-mins", "30", "--remind-mins", "10")
	todo := add("add-todo", "--title", "TEST-Todo", "--tracked-item-id", track, "--goal-id", goal,
		"--due", "2026-12-26 14:30", "--scheduled-event-id", event)
	call := func(since int64) calfeed.Page {
		t.Helper()
		a, err := pull(ctx, options{endpoint: url, source: "local", since: since}, "")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "test.json")
		if err = publish(path, a); err != nil {
			t.Fatal(err)
		}
		onDisk, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		a, bare, err := calfeed.Parse(onDisk)
		if err != nil || bare {
			t.Fatal("reading the published archive", err)
		}
		if len(a.Pages) != 1 {
			t.Fatalf("unexpected batches %d", len(a.Pages))
		}
		return a.Pages[0]
	}
	first := call(0)
	if len(first.Goals) != 1 || len(first.Tracks) != 1 || len(first.Todos) != 1 || len(first.Events) != 1 || len(first.Activities) < 2 {
		t.Fatalf("missing rows %+v", first)
	}
	if first.Tracks[0].Goal != goal || first.Todos[0].Track != track || first.Activities[0].Item != track {
		t.Fatal("foreign keys not preserved")
	}
	ev := first.Events[0]
	_, overrides := first.Exceptions[event]
	if ev.UID == "" || ev.EventKind != "span" || ev.Zone != "Asia/Shanghai" || ev.Rule != rule || !overrides ||
		ev.Location != "TEST-Room" || !slices.Equal(ev.Reminders, []int{10, 30}) || ev.Start == nil || ev.End == nil || *ev.End-*ev.Start != 3600000 {
		t.Fatalf("lost recurrence, wall time, alarms, or location in exported event %+v", ev)
	}
	if first.Todos[0].DueMs == nil || *first.Todos[0].DueMs != *ev.End || first.Todos[0].Scheduled != event {
		t.Fatal("lost precise due time or scheduled event after writing a calx archive")
	}
	second := call(*first.Cursor)
	if *second.Cursor != *first.Cursor || len(second.Goals)+len(second.Todos)+len(second.Events)+len(second.Tracks)+len(second.Activities) != 0 {
		t.Fatal("idempotent pull was not empty")
	}
	execute("complete", todo, "--version", "1", "--json")
	third := call(*second.Cursor)
	if *third.Cursor <= *second.Cursor || len(third.Todos) != 1 || third.Todos[0].Status != "done" || third.Todos[0].Completed == nil || len(third.Goals) != 1 || third.Goals[0].Stats.Computed == 0 {
		t.Fatalf("delta or goal recomputation was lost %+v", third)
	}
	execute("cancel", event, "--kind", "event", "--version", "1", "--json")
	fourth := call(*third.Cursor)
	if len(fourth.Events) != 1 || fourth.Events[0].Status != "cancelled" || fourth.Events[0].ID != event {
		t.Fatal("missing cancelled event in the next incremental pull")
	}
	t.Log("isolated calx returned a timed series, alarms, precise deadline, activity links, empty replay, completion, goal progress and cancellation")
}
