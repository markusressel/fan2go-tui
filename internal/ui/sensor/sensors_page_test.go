package sensor

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/demo"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/testutil"
	"testing"

	"github.com/gdamore/tcell/v2"
	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
	"github.com/rivo/tview"
)

func TestSensorsPage_RefreshAndSelection(t *testing.T) {
	simScreen := tcell.NewSimulationScreen("UTF-8")
	if err := simScreen.Init(); err != nil {
		t.Fatalf("failed to init simScreen: %v", err)
	}
	simScreen.SetSize(120, 40)

	app := tview.NewApplication()
	app.SetScreen(simScreen)

	store := state.NewStore()
	sim := demo.NewSimulator()
	store.UpdateSensors(sim.GetSensors())

	sensorsPage := NewSensorsPage(app, store, nil)
	pages := tview.NewPages().AddPage("sensors", sensorsPage.GetLayout(), true, true)
	app.SetRoot(pages, true)
	testutil.RunApplication(t, app)

	var initialID string
	testutil.OnUiThread(t, app, func() {
		_ = sensorsPage.Refresh()
		sensorsPage.ScrollToItem()
		if initial := sensorsPage.GetSelectedItem(); initial != nil {
			initialID = initial.SensorState.Sensor.Config.ID
		}
	})
	if initialID == "" {
		t.Fatalf("expected initial sensor selected, got nil")
	}

	// KeyDown to select next
	simScreen.InjectKey(tcell.KeyDown, 0, tcell.ModNone)
	testutil.WaitFor(t, app, "another sensor selected after KeyDown", func() bool {
		selected := sensorsPage.GetSelectedItem()
		return selected != nil && selected.SensorState.Sensor.Config.ID != initialID
	})

	testutil.OnUiThread(t, app, func() {
		// SelectSensorByID
		if !sensorsPage.SelectSensorByID(initialID) {
			t.Errorf("expected SelectSensorByID(%s) to succeed", initialID)
		}
		if sensorsPage.GetSelectedItem().SensorState.Sensor.Config.ID != initialID {
			t.Errorf("expected %s selected after SelectSensorByID", initialID)
		}

		// SelectSensorByID with unknown ID
		if sensorsPage.SelectSensorByID("non-existent-sensor") {
			t.Errorf("expected SelectSensorByID with non-existent ID to return false")
		}
	})

	// Refresh preserves selection
	sim.Tick(0.25)
	store.UpdateSensors(sim.GetSensors())
	testutil.OnUiThread(t, app, func() {
		_ = sensorsPage.Refresh()
	})
	testutil.OnUiThread(t, app, func() {
		if sensorsPage.GetSelectedItem().SensorState.Sensor.Config.ID != initialID {
			t.Errorf("expected selection preserved across refresh")
		}
	})
}

func TestSensorsPage_ShortcutMap(t *testing.T) {
	app := tview.NewApplication()
	store := state.NewStore()
	sensorsPage := NewSensorsPage(app, store, nil)
	shortcuts := sensorsPage.GetShortcutMap()
	if len(shortcuts) == 0 {
		t.Fatalf("expected non-empty shortcut map")
	}
}

func TestSensorListItemComponent_ScrollAndSetSensor(t *testing.T) {
	app := tview.NewApplication()
	sensor := &client.Sensor{
		Label:        "CPU Temp",
		SensorValues: apiv1.SensorValues{Value: floatPtr(45000)},
		Config: client.SensorConfig{
			ID: "cpu-temp",
			HwMon: &client.HwMonSensorConfig{
				Platform: "k10temp",
			},
		},
	}
	sensorState := &state.SensorState{Sensor: sensor}

	item := NewSensorListItemComponent(app, sensorState, nil)
	if item.GetLayout() == nil {
		t.Fatalf("expected non-nil layout")
	}

	// Test ScrollHorizontal does not panic
	item.ScrollHorizontal(4)
	item.ScrollHorizontal(-4)

	// Test SetSensor update
	sensor2 := &client.Sensor{
		Label:        "CPU Temp Updated",
		SensorValues: apiv1.SensorValues{Value: floatPtr(50000)},
		Config: client.SensorConfig{
			ID: "cpu-temp",
			HwMon: &client.HwMonSensorConfig{
				Platform: "k10temp",
			},
		},
	}
	item.SetSensor(&state.SensorState{Sensor: sensor2}, nil)
}
