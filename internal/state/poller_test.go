package state

import (
	"errors"
	"fan2go-tui/internal/client"
	"reflect"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

type mockApiClient struct {
	fansErr    error
	curvesErr  error
	sensorsErr error
	// warningsErr is returned by GetWarnings, e.g. client.ErrNotFound for a daemon without the warnings API
	warningsErr error
	// controllersErr is returned by GetControllers, e.g. client.ErrNotFound for a daemon without the controller API
	controllersErr error

	fans    map[string]*client.Fan
	curves  map[string]*client.Curve
	sensors map[string]*client.Sensor
	// warnings is nil for a daemon that answers /warnings with null
	warnings []apiv1.WarningEntry
	// controllers are the states of the controllers by the ID of their fan
	controllers map[string]apiv1.ControllerState
}

func (m *mockApiClient) GetFans() (*map[string]*client.Fan, error) {
	if m.fansErr != nil {
		return nil, m.fansErr
	}
	return &m.fans, nil
}

func (m *mockApiClient) GetFan(label string) (*client.Fan, error) {
	if m.fansErr != nil {
		return nil, m.fansErr
	}
	f, ok := m.fans[label]
	if !ok {
		return nil, errors.New("not found")
	}
	return f, nil
}

func (m *mockApiClient) GetCurves() (*map[string]*client.Curve, error) {
	if m.curvesErr != nil {
		return nil, m.curvesErr
	}
	return &m.curves, nil
}

func (m *mockApiClient) GetCurve(label string) (*client.Curve, error) {
	if m.curvesErr != nil {
		return nil, m.curvesErr
	}
	c, ok := m.curves[label]
	if !ok {
		return nil, errors.New("not found")
	}
	return c, nil
}

func (m *mockApiClient) GetSensors() (*map[string]*client.Sensor, error) {
	if m.sensorsErr != nil {
		return nil, m.sensorsErr
	}
	return &m.sensors, nil
}

func (m *mockApiClient) GetSensor(label string) (*client.Sensor, error) {
	if m.sensorsErr != nil {
		return nil, m.sensorsErr
	}
	s, ok := m.sensors[label]
	if !ok {
		return nil, errors.New("not found")
	}
	return s, nil
}

func (m *mockApiClient) GetWarnings() (*[]apiv1.WarningEntry, error) {
	if m.warningsErr != nil {
		return nil, m.warningsErr
	}
	return &m.warnings, nil
}

func (m *mockApiClient) GetControllers() (*map[string]apiv1.ControllerState, error) {
	if m.controllersErr != nil {
		return nil, m.controllersErr
	}
	return &m.controllers, nil
}

func TestPoller_FetchAndUpdate(t *testing.T) {
	store := NewStore()
	mockClient := &mockApiClient{
		fans: map[string]*client.Fan{
			"fan-1": {Config: client.FanConfig{ID: "fan-1"}, FanValues: apiv1.FanValues{Rpm: intPtr(1200)}},
		},
		curves: map[string]*client.Curve{
			"curve-1": {Config: client.CurveConfig{ID: "curve-1"}, CurveValues: apiv1.CurveValues{Value: floatPtr(100)}},
		},
		sensors: map[string]*client.Sensor{
			"sensor-1": {Config: client.SensorConfig{ID: "sensor-1"}, SensorValues: apiv1.SensorValues{Value: floatPtr(40000)}},
		},
	}

	updated := false
	var passedErr error
	onUpdate := func(err error) {
		updated = true
		passedErr = err
	}

	poller := NewPoller(mockClient, store, onUpdate)
	poller.FetchAndUpdate()

	if !updated {
		t.Fatalf("expected onUpdate to be called")
	}
	if passedErr != nil {
		t.Fatalf("expected no error, got: %v", passedErr)
	}

	fans := store.GetFans()
	if len(fans) != 1 || *fans["fan-1"].Rpm != 1200 {
		t.Fatalf("expected fan-1 with RPM 1200")
	}

	curves := store.GetCurves()
	if len(curves) != 1 || *curves["curve-1"].Value != 100 {
		t.Fatalf("expected curve-1 with Value 100")
	}

	sensors := store.GetSensors()
	if len(sensors) != 1 || *sensors["sensor-1"].Value != 40000 {
		t.Fatalf("expected sensor-1 with value 40000")
	}
}

func TestPoller_FetchAndUpdate_WithErrors(t *testing.T) {
	store := NewStore()
	expectedErr := errors.New("fan error")
	mockClient := &mockApiClient{
		fansErr: expectedErr,
	}

	updated := false
	var passedErr error
	onUpdate := func(err error) {
		updated = true
		passedErr = err
	}

	poller := NewPoller(mockClient, store, onUpdate)
	poller.FetchAndUpdate()

	if !updated {
		t.Fatalf("expected onUpdate to be called")
	}
	if passedErr != expectedErr {
		t.Fatalf("expected fan error, got: %v", passedErr)
	}
}

func TestPoller_FetchAndUpdate_Warnings(t *testing.T) {
	for _, test := range []struct {
		name              string
		client            *mockApiClient
		expectedCount     int
		expectedSupported bool
	}{
		{
			name: "warnings",
			client: &mockApiClient{warnings: []apiv1.WarningEntry{
				{Kind: "fan", ID: "fan-1", Code: "flatRpmCurve", Message: "flat"},
				{Kind: "sensor", ID: "sensor-1", Code: "test", Message: "test"},
			}},
			expectedCount:     2,
			expectedSupported: true,
		},
		{
			name:              "no warnings",
			client:            &mockApiClient{warnings: []apiv1.WarningEntry{}},
			expectedSupported: true,
		},
		{
			name:              "null",
			client:            &mockApiClient{},
			expectedSupported: true,
		},
		{
			name:   "daemon without the warnings API",
			client: &mockApiClient{warningsErr: client.ErrNotFound},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := NewStore()
			var passedErr error
			NewPoller(test.client, store, func(err error) { passedErr = err }).FetchAndUpdate()

			if passedErr != nil {
				t.Fatalf("expected no error, got: %v", passedErr)
			}
			count, supported := store.GetWarningCount()
			if count != test.expectedCount || supported != test.expectedSupported {
				t.Fatalf("expected %d warnings (supported: %v), got %d (supported: %v)",
					test.expectedCount, test.expectedSupported, count, supported)
			}
		})
	}
}

// Other errors of /warnings are not reported (the other endpoints report a daemon that cannot be reached), and keep
// the last warnings.
func TestPoller_FetchAndUpdate_WarningsError(t *testing.T) {
	store := NewStore()
	store.SetWarnings([]apiv1.WarningEntry{{Kind: "fan", ID: "fan-1", Code: "flatRpmCurve", Message: "flat"}})
	mockClient := &mockApiClient{warningsErr: errors.New("connection reset")}

	var passedErr error
	NewPoller(mockClient, store, func(err error) { passedErr = err }).FetchAndUpdate()

	if passedErr != nil {
		t.Fatalf("expected no error, got: %v", passedErr)
	}
	if count, supported := store.GetWarningCount(); count != 1 || !supported {
		t.Fatalf("expected the last warning, got %d (supported: %v)", count, supported)
	}
}

func TestPoller_FetchAndUpdate_Controllers(t *testing.T) {
	since := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	fans := map[string]*client.Fan{
		"fan-1": {Config: client.FanConfig{ID: "fan-1"}},
		"fan-2": {Config: client.FanConfig{ID: "fan-2"}},
	}
	for _, test := range []struct {
		name     string
		client   *mockApiClient
		expected map[string]*apiv1.ControllerState
	}{
		{
			name: "controllers",
			client: &mockApiClient{fans: fans, controllers: map[string]apiv1.ControllerState{
				"fan-1": {State: "running", Since: &since},
				"fan-2": {State: "failed", Since: &since, Error: "pwm not writable"},
			}},
			expected: map[string]*apiv1.ControllerState{
				"fan-1": {State: "running", Since: &since},
				"fan-2": {State: "failed", Since: &since, Error: "pwm not writable"},
			},
		},
		{
			name:     "daemon without the controller API",
			client:   &mockApiClient{fans: fans, controllersErr: client.ErrNotFound},
			expected: map[string]*apiv1.ControllerState{"fan-1": nil, "fan-2": nil},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := NewStore()
			var passedErr error
			NewPoller(test.client, store, func(err error) { passedErr = err }).FetchAndUpdate()

			if passedErr != nil {
				t.Fatalf("expected no error, got: %v", passedErr)
			}
			for id, expected := range test.expected {
				fan := store.GetFanState(id)
				if fan == nil {
					t.Fatalf("expected the fan %s", id)
				}
				if !reflect.DeepEqual(fan.Controller, expected) {
					t.Errorf("expected the controller state %+v of %s, got %+v", expected, id, fan.Controller)
				}
			}
		})
	}
}

// A daemon updated to one without the controller API (404) shows no controller states anymore. Other errors of
// /controller are not reported and keep the last states, like those of /warnings.
func TestPoller_FetchAndUpdate_ControllersError(t *testing.T) {
	fans := map[string]*client.Fan{"fan-1": {Config: client.FanConfig{ID: "fan-1"}}}
	for _, test := range []struct {
		name     string
		err      error
		expected *apiv1.ControllerState
	}{
		{name: "connection reset", err: errors.New("connection reset"), expected: &apiv1.ControllerState{State: "running"}},
		{name: "not found", err: client.ErrNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := NewStore()
			store.SetControllers(map[string]apiv1.ControllerState{"fan-1": {State: "running"}})
			mockClient := &mockApiClient{fans: fans, controllersErr: test.err}

			var passedErr error
			NewPoller(mockClient, store, func(err error) { passedErr = err }).FetchAndUpdate()

			if passedErr != nil {
				t.Fatalf("expected no error, got: %v", passedErr)
			}
			if fan := store.GetFanState("fan-1"); !reflect.DeepEqual(fan.Controller, test.expected) {
				t.Errorf("expected the controller state %+v, got %+v", test.expected, fan.Controller)
			}
		})
	}
}
