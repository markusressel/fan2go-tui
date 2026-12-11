package client

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

func TestJoinHostPort(t *testing.T) {
	for _, test := range []struct {
		host     string
		expected string
	}{
		{"127.0.0.1", "127.0.0.1:9001"},
		{"localhost", "localhost:9001"},
		{"[::1]", "[::1]:9001"},
		{"::1", "[::1]:9001"},
		// link-local, with the zone index (the interface), like the API host in the fan2go config
		{"[fe80::18c2:b5ff:fec0:71b8%ens19]", "[fe80::18c2:b5ff:fec0:71b8%ens19]:9001"},
		{"fe80::18c2:b5ff:fec0:71b8%ens19", "[fe80::18c2:b5ff:fec0:71b8%ens19]:9001"},
	} {
		if actual := joinHostPort(test.host, 9001); actual != test.expected {
			t.Errorf("joinHostPort(%q) = %q, expected %q", test.host, actual, test.expected)
		}
	}
}

// Regression (https://github.com/markusressel/fan2go-tui/issues/120): the zone index of a link-local address was put
// into the URL as is ("%ens19"), which is an invalid escape. The request could not be built, and sending it panicked.
func TestEndpointUrl(t *testing.T) {
	client := NewApiClient("[fe80::18c2:b5ff:fec0:71b8%ens19]", 9001).(*Fan2goApiClientEcho)

	endpoint := client.endpointUrl("fan", "cpu fan")
	if expected := "http://[fe80::18c2:b5ff:fec0:71b8%25ens19]:9001/fan/cpu%20fan"; endpoint != expected {
		t.Errorf("endpointUrl = %q, expected %q", endpoint, expected)
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		t.Fatalf("the URL is invalid: %v", err)
	}
	if expected := "[fe80::18c2:b5ff:fec0:71b8%ens19]:9001"; parsed.Host != expected {
		t.Errorf("the host to connect to is %q, expected %q (with the zone index)", parsed.Host, expected)
	}
	if expected := "/fan/cpu fan"; parsed.Path != expected {
		t.Errorf("the path is %q, expected %q", parsed.Path, expected)
	}
}

// Regression (https://github.com/markusressel/fan2go-tui/issues/120): a request that could not be built was sent
// anyway, which panicked.
func TestDoGetWithAnInvalidUrl(t *testing.T) {
	var data map[string]*Fan
	result, err := doGet(&http.Client{}, "http://[fe80::1%ens19]:9001/fan", data)
	if err == nil || result != nil {
		t.Errorf("expected an error, got %v, %v", result, err)
	}
}

func TestGetFans(t *testing.T) {
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/fan" {
			http.NotFound(writer, request)
			return
		}
		_, _ = writer.Write([]byte(`{"cpu": {"label": "cpu", "pwm": 128, "rpm": 900}}`))
	})
	listen := func(t *testing.T, network string, address string) (*httptest.Server, int) {
		listener, err := net.Listen(network, address)
		if err != nil {
			t.Skipf("cannot listen on %s: %v", address, err)
		}
		server := httptest.NewUnstartedServer(handler)
		server.Listener = listener
		server.Start()
		t.Cleanup(server.Close)
		return server, listener.Addr().(*net.TCPAddr).Port
	}
	getFans := func(t *testing.T, host string, port int) {
		fans, err := NewApiClient(host, port).GetFans()
		if err != nil {
			t.Fatalf("GetFans: %v", err)
		}
		if fan := (*fans)["cpu"]; fan == nil || *fan.Rpm != 900 {
			t.Errorf("unexpected fans: %v", *fans)
		}
	}

	t.Run("IPv4", func(t *testing.T) {
		_, port := listen(t, "tcp4", "127.0.0.1:0")
		getFans(t, "127.0.0.1", port)
	})
	t.Run("IPv6 with a zone index", func(t *testing.T) {
		// the loopback interface as the zone, like the interface of a link-local address
		_, port := listen(t, "tcp6", "[::1]:0")
		loopback := loopbackInterface(t)
		getFans(t, "[::1%"+loopback+"]", port)
		getFans(t, "::1%"+loopback, port)
	})
}

// loopbackInterface returns the name of the loopback interface, or skips the test.
func loopbackInterface(t *testing.T) string {
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Skipf("cannot list the interfaces: %v", err)
	}
	for _, networkInterface := range interfaces {
		if networkInterface.Flags&net.FlagLoopback != 0 {
			return networkInterface.Name
		}
	}
	t.Skip("no loopback interface")
	return ""
}

func TestApiClient_EndpointsAndErrors(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/fan/cpu", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"config": {"id": "cpu"}, "pwm": 100, "rpm": 1200}`))
	})
	mux.HandleFunc("/curve", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"curve1": {"value": 50, "config": {"id": "curve1"}}}`))
	})
	mux.HandleFunc("/curve/curve1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"value": 50, "config": {"id": "curve1"}}`))
	})
	mux.HandleFunc("/sensor", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"sensor1": {"label": "s1", "movingAvg": 45000, "stale": true, "configuration": {"id": "sensor1"}}}`))
	})
	mux.HandleFunc("/sensor/sensor1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"label": "s1", "movingAvg": 45000, "configuration": {"id": "sensor1"}}`))
	})
	mux.HandleFunc("/error-500", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	server := httptest.NewServer(mux)
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("failed to parse test server url: %v", err)
	}
	host := u.Hostname()
	port, _ := strconv.Atoi(u.Port())
	api := NewApiClient(host, port)

	// GetFan
	fan, err := api.GetFan("cpu")
	if err != nil || fan == nil || *fan.Rpm != 1200 {
		t.Errorf("GetFan failed: %v, %v", fan, err)
	}

	// GetCurves
	curves, err := api.GetCurves()
	if err != nil || curves == nil || (*curves)["curve1"] == nil {
		t.Errorf("GetCurves failed: %v, %v", curves, err)
	}

	// GetCurve
	curve, err := api.GetCurve("curve1")
	if err != nil || curve == nil || curve.Config.ID != "curve1" {
		t.Errorf("GetCurve failed: %v, %v", curve, err)
	}

	// GetSensors
	sensors, err := api.GetSensors()
	if err != nil || sensors == nil || (*sensors)["sensor1"] == nil {
		t.Fatalf("GetSensors failed: %v, %v", sensors, err)
	}
	// the REST form of a sensor ("configuration", "movingAvg") is converted
	if s := (*sensors)["sensor1"]; s.Config.ID != "sensor1" || *s.Value != 45000 || !s.Stale {
		t.Errorf("GetSensors: unexpected sensor %+v", *s)
	}

	// GetSensor
	sensor, err := api.GetSensor("sensor1")
	if err != nil || sensor == nil || sensor.Label != "s1" || *sensor.Value != 45000 {
		t.Errorf("GetSensor failed: %v, %v", sensor, err)
	}

	// 404 error
	_, err = api.GetFan("non-existent-404")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected daemon 404 error, got %v", err)
	}

	// 500 error
	var dummy map[string]*Fan
	_, err = doGet(http.DefaultClient, server.URL+"/error-500", dummy)
	if err == nil || !strings.Contains(err.Error(), "Unexpected API status code") {
		t.Errorf("expected 500 status code error, got %v", err)
	}
}

func TestDoGetWithAnInvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"cpu": `))
	}))
	defer server.Close()

	var data map[string]*Fan
	result, err := doGet(http.DefaultClient, server.URL, data)
	if err == nil || result != nil {
		t.Errorf("expected an error, got %v, %v", result, err)
	}
}

func TestBaseUrl(t *testing.T) {
	if actual, expected := BaseUrl("fe80::1%eth0", 9001), "http://[fe80::1%25eth0]:9001"; actual != expected {
		t.Errorf("BaseUrl = %q, expected %q", actual, expected)
	}
}

// newTestApiClient returns an API client for a test server with the given handler.
func newTestApiClient(t *testing.T, handler http.Handler) Fan2goApiClient {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("failed to parse test server url: %v", err)
	}
	port, _ := strconv.Atoi(u.Port())
	return NewApiClient(u.Hostname(), port)
}

func TestApiClient_GetWarnings(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/warnings", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"kind": "fan", "id": "cpu", "code": "flatRpmCurve", "message": "RPM stays at ~750"}]`))
	})

	warnings, err := newTestApiClient(t, mux).GetWarnings()

	if err != nil {
		t.Fatalf("GetWarnings: %v", err)
	}
	expected := []apiv1.WarningEntry{{Kind: "fan", ID: "cpu", Code: "flatRpmCurve", Message: "RPM stays at ~750"}}
	if !reflect.DeepEqual(*warnings, expected) {
		t.Errorf("GetWarnings = %v, expected %v", *warnings, expected)
	}
}

// A daemon without the warnings API answers /warnings with 404.
func TestApiClient_GetWarningsOfAnOlderDaemon(t *testing.T) {
	warnings, err := newTestApiClient(t, http.NotFoundHandler()).GetWarnings()

	if !errors.Is(err, ErrNotFound) || warnings != nil {
		t.Errorf("expected ErrNotFound, got %v, %v", warnings, err)
	}
}

func TestApiClient_GetControllers(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/controller", func(w http.ResponseWriter, r *http.Request) {
		// "fanId" and snake_case states of a daemon before fan2go 1.0, "id" and camelCase of fan2go 1.0
		_, _ = w.Write([]byte(`{"cpu": {"id": "cpu", "state": "running", "since": "2026-12-11T01:00:00Z", "error": ""},
			"case": {"fanId": "case", "state": "stopped_pwm_write_failed", "since": "2026-12-11T01:00:00Z", "error": "stuck"},
			"gpu": {"id": "gpu", "state": "waitingForSensors", "since": null, "error": ""}}`))
	})

	controllers, err := newTestApiClient(t, mux).GetControllers()

	if err != nil {
		t.Fatalf("GetControllers: %v", err)
	}
	since := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	expected := map[string]apiv1.ControllerState{
		"cpu":  {State: "running", Since: &since},
		"case": {State: "stoppedPwmWriteFailed", Since: &since, Error: "stuck"},
		"gpu":  {State: "waitingForSensors"},
	}
	if !reflect.DeepEqual(*controllers, expected) {
		t.Errorf("GetControllers = %v, expected %v", *controllers, expected)
	}
}

// A daemon without the controller API answers /controller with 404.
func TestApiClient_GetControllersOfAnOlderDaemon(t *testing.T) {
	controllers, err := newTestApiClient(t, http.NotFoundHandler()).GetControllers()

	if !errors.Is(err, ErrNotFound) || controllers != nil {
		t.Errorf("expected ErrNotFound, got %v, %v", controllers, err)
	}
}
