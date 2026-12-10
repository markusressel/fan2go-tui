package ui

import (
	"context"
	"encoding/json"
	"fan2go-tui/internal/configuration"
	"fan2go-tui/internal/demo"
	"fan2go-tui/internal/testutil"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
	"github.com/rivo/tview"
)

// Regression: the poller kept polling the fan2go daemon until the process exited, e.g. after the UI of a test
// stopped. The daemon has no event stream, so the UI falls back to polling.
func TestCreateUi_StopsPollingWhenCancelled(t *testing.T) {
	var requests, streamRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == apiv1.StreamPath {
			streamRequests.Add(1)
			http.NotFound(w, r)
			return
		}
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(server.Close)
	host, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	config := configuration.CurrentConfig
	t.Cleanup(func() { configuration.CurrentConfig = config })
	configuration.CurrentConfig.Api.Host = host
	configuration.CurrentConfig.Api.Port, _ = strconv.Atoi(port)
	configuration.CurrentConfig.Ui.UpdateInterval = 20 * time.Millisecond

	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	app := CreateUi(ctx, false)
	app.SetScreen(screen)
	testutil.RunApplication(t, app)

	deadline := time.Now().Add(5 * time.Second)
	for requests.Load() < 6 { // fans, curves and sensors, twice
		if time.Now().After(deadline) {
			t.Fatalf("expected the daemon to be polled, got %d requests", requests.Load())
		}
		time.Sleep(10 * time.Millisecond)
	}

	if streamRequests.Load() != 1 {
		t.Errorf("expected one attempt to connect to the event stream, got %d", streamRequests.Load())
	}

	cancel()
	time.Sleep(50 * time.Millisecond) // a poll that was running when cancelled
	polled := requests.Load()
	time.Sleep(10 * configuration.CurrentConfig.Ui.UpdateInterval)
	if requests.Load() != polled {
		t.Errorf("expected no more polls after cancelling, got %d more", requests.Load()-polled)
	}
}

// Regression: after the application stopped, the poller waited forever for it to run its update.
func TestQueueUpdateDraw_StopsWaitingWhenCancelled(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	app := tview.NewApplication().SetScreen(screen).SetRoot(tview.NewBox(), true)
	stopApplication := testutil.RunApplication(t, app)

	ctx, cancel := context.WithCancel(t.Context())
	ran := false
	queueUpdateDraw(ctx, app, func() { ran = true })
	if !ran {
		t.Fatalf("expected the update to run while the application runs")
	}

	stopApplication()
	returned := make(chan struct{})
	go func() {
		queueUpdateDraw(ctx, app, func() {})
		close(returned)
	}()
	cancel()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatalf("expected queueUpdateDraw to return when cancelled")
	}
}

// The UI gets its data from the event stream of the daemon, and doesn't poll it.
func TestCreateUi_UsesTheEventStream(t *testing.T) {
	simulator := demo.NewSimulator()
	var restRequests, streamRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apiv1.StreamPath {
			restRequests.Add(1)
			http.NotFound(w, r)
			return
		}
		streamRequests.Add(1)
		snapshot, err := simulator.Snapshot("generation")
		if err != nil {
			t.Error(err)
			return
		}
		payload, _ := json.Marshal(snapshot)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", payload)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	host, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	config := configuration.CurrentConfig
	t.Cleanup(func() { configuration.CurrentConfig = config })
	configuration.CurrentConfig.Api.Host = host
	configuration.CurrentConfig.Api.Port, _ = strconv.Atoi(port)
	configuration.CurrentConfig.Ui.UpdateInterval = 20 * time.Millisecond

	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	app, mainPage := createUi(ctx, false)
	app.SetScreen(screen)
	testutil.RunApplication(t, app)

	testutil.WaitFor(t, app, "expected the fans of the snapshot", func() bool {
		return len(mainPage.store.GetFans()) == 4
	})
	if fanState := mainPage.store.GetFanState("case-exhaust"); fanState.Controller == nil || len(fanState.Warnings) != 1 {
		t.Errorf("expected the controller state and the warning of case-exhaust, got %+v", fanState)
	}
	if restRequests.Load() != 0 || streamRequests.Load() != 1 {
		t.Errorf("expected one connection to the stream and no polls, got %d, %d", streamRequests.Load(), restRequests.Load())
	}
}
