package ui

import (
	"context"
	"fan2go-tui/internal/testutil"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// countingScreen counts the frames drawn, see Show.
type countingScreen struct {
	tcell.SimulationScreen
	frames atomic.Int64
}

func (s *countingScreen) Show() {
	s.frames.Add(1)
	s.SimulationScreen.Show()
}

// Regression: a refresh drew up to 8 frames, as the list, its scrollbar, the header and MainPage.Refresh each forced a
// draw of the half updated screen. The update that runs the refresh draws once after it, see queueUpdateDraw.
func TestMainPage_RefreshDoesNotDraw(t *testing.T) {
	startDemoServer(t)
	simulation := tcell.NewSimulationScreen("UTF-8")
	if err := simulation.Init(); err != nil {
		t.Fatalf("failed to init screen: %v", err)
	}
	screen := &countingScreen{SimulationScreen: simulation}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	app, mainPage := createUi(ctx, true)
	app.SetScreen(screen)
	simulation.SetSize(120, 40)
	testutil.RunApplication(t, app)
	testutil.WaitFor(t, app, "data of the demo", func() bool {
		return mainPage.store.HasData()
	})

	for _, page := range []Page{FansPage, CurvesPage, SensorsPage} {
		var frames int64
		testutil.OnUiThread(t, app, func() {
			mainPage.SetPage(page)
			before := screen.frames.Load()
			mainPage.Refresh()
			frames = screen.frames.Load() - before
		})
		if frames != 0 {
			t.Errorf("%s: expected Refresh to leave the drawing to its caller, it drew %d frames", page, frames)
		}
	}
}
