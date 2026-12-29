package client

import (
	"encoding/json"
	"errors"
	"fan2go-tui/internal/logging"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

// Fan is a fan as the UI shows it: apiv1.Fan with its config decoded. Its JSON form is the one of GET /fan/<id> of
// the REST API (UnmarshalJSON also accepts the one of older daemons). Values the fan doesn't have are nil.
type Fan struct {
	Label  string    `json:"label"`
	Config FanConfig `json:"config"`

	// MinPwm, StartPwm and MaxPwm are the PWM limits (target values, before the pwmMap), nil while unknown.
	MinPwm   *int `json:"minPwm"`
	StartPwm *int `json:"startPwm"`
	MaxPwm   *int `json:"maxPwm"`
	// FanCurveData maps PWM values to the RPM measured at them, empty if the fan was not analyzed.
	FanCurveData map[int]float64 `json:"fanCurveData"`

	apiv1.FanValues
}

type FanConfig struct {
	ID                     string                   `json:"id"`
	NeverStop              bool                     `json:"neverStop"`
	MinPwm                 *int                     `json:"minPwm,omitempty"`
	StartPwm               *int                     `json:"startPwm,omitempty"`
	PwmMap                 *PwmMapConfig            `json:"pwmMap,omitempty"`
	MaxPwm                 *int                     `json:"maxPwm,omitempty"`
	SetPwmToGetPwmMap      *SetPwmToGetPwmMapConfig `json:"setPwmToGetPwmMap,omitempty"`
	ControlMode            *ControlModeConfig       `json:"controlMode,omitempty"`
	Curve                  string                   `json:"curve"`
	UseUnscaledCurveValues bool                     `json:"useUnscaledCurveValues"`
	PwmSetDelay            *time.Duration           `json:"pwmSetDelay,omitempty"`
	ControlAlgorithm       *ControlAlgorithmConfig  `json:"controlAlgorithm,omitempty"`
	SanityCheck            *SanityCheckConfig       `json:"sanityCheck,omitempty"`
	HwMon                  *HwMonFanConfig          `json:"hwMon,omitempty"`
	Nvidia                 *NvidiaFanConfig         `json:"nvidia,omitempty"`
	File                   *FileFanConfig           `json:"file,omitempty"`
	Cmd                    *CmdFanConfig            `json:"cmd,omitempty"`
	Acpi                   *AcpiFanConfig           `json:"acpi,omitempty"`
	ControlLoop            *ControlLoopConfig       `json:"controlLoop,omitempty"`
	SimulatedMaxRpm        int                      `json:"simulatedMaxRpm,omitempty"`
}

type PwmMapConfig struct {
	Autodetect *PwmMapAutodetectConfig `json:"autodetect,omitempty"`
	Identity   *PwmMapIdentityConfig   `json:"identity,omitempty"`
	Linear     *PwmMapLinearConfig     `json:"linear,omitempty"`
	Values     *PwmMapValuesConfig     `json:"values,omitempty"`
}

type PwmMapAutodetectConfig struct{}
type PwmMapIdentityConfig struct{}
type PwmMapLinearConfig map[int]int
type PwmMapValuesConfig map[int]int

type SetPwmToGetPwmMapConfig struct {
	Autodetect *SetPwmToGetPwmMapAutodetectConfig `json:"autodetect,omitempty"`
	Identity   *SetPwmToGetPwmMapIdentityConfig   `json:"identity,omitempty"`
	Linear     *SetPwmToGetPwmMapLinearConfig     `json:"linear,omitempty"`
	Values     *SetPwmToGetPwmMapValuesConfig     `json:"values,omitempty"`
}

type SetPwmToGetPwmMapAutodetectConfig struct{}
type SetPwmToGetPwmMapIdentityConfig struct{}
type SetPwmToGetPwmMapLinearConfig map[int]int
type SetPwmToGetPwmMapValuesConfig map[int]int

type ControlModeConfig struct {
	Active *ControlModeValue `json:"active,omitempty"`
	OnExit *OnExitConfig     `json:"onExit,omitempty"`
}

type ControlModeValue string

type OnExitConfig struct {
	Restore     *OnExitRestoreConfig `json:"restore,omitempty"`
	None        *OnExitNoneConfig    `json:"none,omitempty"`
	ControlMode *ControlModeValue    `json:"mode,omitempty"`
	Speed       *int                 `json:"speed,omitempty"`
}

type OnExitRestoreConfig struct{}
type OnExitNoneConfig struct{}

type ControlAlgorithmConfig struct {
	Direct *DirectControlAlgorithmConfig `json:"direct,omitempty"`
	Pid    *PidControlAlgorithmConfig    `json:"pid,omitempty"`
}

type DirectControlAlgorithmConfig struct {
	MaxPwmChangePerCycle *int `json:"maxPwmChangePerCycle,omitempty"`
}

type PidControlAlgorithmConfig struct {
	P float64 `json:"p"`
	I float64 `json:"i"`
	D float64 `json:"d"`
}

type DefaultTrueBool bool

type SanityCheckConfig struct {
	PwmValueChangedByThirdParty PwmValueChangedByThirdPartyConfig `json:"pwmValueChangedByThirdParty,omitempty"`
	FanModeChangedByThirdParty  FanModeChangedByThirdPartyConfig  `json:"fanModeChangedByThirdParty,omitempty"`
}

type PwmValueChangedByThirdPartyConfig struct {
	Enabled DefaultTrueBool `json:"enabled,omitempty"`
}

type FanModeChangedByThirdPartyConfig struct {
	Enabled          DefaultTrueBool `json:"enabled,omitempty"`
	ThrottleDuration time.Duration   `json:"throttleDuration,omitempty"`
}

type HwMonFanConfig struct {
	Platform      string `json:"platform"`
	Index         int    `json:"index"`
	RpmChannel    int    `json:"rpmChannel"`
	PwmChannel    int    `json:"pwmChannel"`
	SysfsPath     string
	RpmInputPath  string
	PwmPath       string
	PwmEnablePath string
}

type NvidiaFanConfig struct {
	Device string `json:"device"`
	Index  int    `json:"index"`
}

type FileFanConfig struct {
	Path    string `json:"path"`
	RpmPath string `json:"rpmPath"`
}

type CmdFanConfig struct {
	SetPwm *ExecConfig `json:"setPwm,omitempty"`
	GetPwm *ExecConfig `json:"getPwm,omitempty"`
	GetRpm *ExecConfig `json:"getRpm,omitempty"`
}

type ExecConfig struct {
	Exec string   `json:"exec"`
	Args []string `json:"args"`
}

type ControlLoopConfig struct {
	P float64 `json:"p"`
	I float64 `json:"i"`
	D float64 `json:"d"`
}

type AcpiFanConversion string

const (
	AcpiFanConversionPwm        AcpiFanConversion = "pwm"
	AcpiFanConversionPercentage AcpiFanConversion = "percentage"
)

type AcpiFanCallConfig struct {
	Method     string            `json:"method"`
	Args       string            `json:"args,omitempty"`
	Conversion AcpiFanConversion `json:"conversion,omitempty"`
}

type AcpiFanConfig struct {
	SetPwm *AcpiFanCallConfig `json:"setPwm"`
	GetPwm *AcpiFanCallConfig `json:"getPwm,omitempty"`
	GetRpm *AcpiFanCallConfig `json:"getRpm,omitempty"`
}

// Curve is a curve as the UI shows it: apiv1.Curve with its config decoded. Its JSON form is the one of
// GET /curve/<id> of the REST API.
type Curve struct {
	Config CurveConfig `json:"config"`

	apiv1.CurveValues
}

type CurveConfig struct {
	ID       string               `json:"id"`
	Linear   *LinearCurveConfig   `json:"linear,omitempty"`
	PID      *PidCurveConfig      `json:"pid,omitempty"`
	Function *FunctionCurveConfig `json:"function,omitempty"`
}

type LinearCurveConfig struct {
	Sensor string          `json:"sensor"`
	Min    int             `json:"min"`
	Max    int             `json:"max"`
	Steps  map[int]float64 `json:"steps,omitempty"`
}

type PidCurveConfig struct {
	Sensor   string  `json:"sensor"`
	SetPoint float64 `json:"setPoint"`
	P        float64 `json:"p"`
	I        float64 `json:"i"`
	D        float64 `json:"d"`
}

const (
	// FunctionSum computes the sum of all referenced curves
	FunctionSum = "sum"
	// FunctionDifference computes the difference of all referenced curves
	FunctionDifference = "difference"
	// FunctionAverage computes the average value of all referenced
	// curves using the arithmetic mean
	FunctionAverage = "average"
	// FunctionDelta computes the difference between the biggest and the smallest
	// value of all referenced curves
	FunctionDelta = "delta"
	// FunctionMinimum computes the smallest value of all referenced curves
	FunctionMinimum = "minimum"
	// FunctionMaximum computes the biggest value of all referenced curves
	FunctionMaximum = "maximum"
)

type FunctionCurveConfig struct {
	Type   string   `json:"type"`
	Curves []string `json:"curves"`
}

// Sensor is a sensor as the UI shows it: apiv1.Sensor with its config decoded. Its value is in the raw unit of the
// sensor (millidegrees Celsius for temperatures), nil before its first reading. Its JSON form is the one of
// GET /sensor/<id> of the REST API (UnmarshalJSON also accepts the one of older daemons).
type Sensor struct {
	Label  string       `json:"label,omitempty"`
	Config SensorConfig `json:"config"`

	apiv1.SensorValues
}

type SensorConfig struct {
	ID     string              `json:"id"`
	HwMon  *HwMonSensorConfig  `json:"hwMon,omitempty"`
	Nvidia *NvidiaSensorConfig `json:"nvidia,omitempty"`
	File   *FileSensorConfig   `json:"file,omitempty"`
	Cmd    *CmdSensorConfig    `json:"cmd,omitempty"`
	Disk   *DiskSensorConfig   `json:"disk,omitempty"`
	Acpi   *AcpiSensorConfig   `json:"acpi,omitempty"`
}

type HwMonSensorConfig struct {
	Platform  string `json:"platform"`
	Index     int    `json:"index"`
	Channel   int    `json:"channel"`
	TempInput string `json:"tempInput"`
}

type NvidiaSensorConfig struct {
	Device string `json:"device"`
	Index  int    `json:"index"`
}

type FileSensorConfig struct {
	Path string `json:"path"`
}

type CmdSensorConfig struct {
	Exec string   `json:"exec"`
	Args []string `json:"args"`
}

type DiskSensorConfig struct {
	Device string `json:"device"`
}

type AcpiSensorConversion string

const (
	AcpiSensorConversionCelsius      AcpiSensorConversion = "celsius"
	AcpiSensorConversionMillicelsius AcpiSensorConversion = "millicelsius"
	AcpiSensorConversionRaw          AcpiSensorConversion = "raw"
)

type AcpiSensorConfig struct {
	Method     string               `json:"method"`
	Args       string               `json:"args,omitempty"`
	Conversion AcpiSensorConversion `json:"conversion,omitempty"`
}

type Fan2goApiClient interface {
	GetFans() (*map[string]*Fan, error)
	GetFan(label string) (*Fan, error)

	GetCurves() (*map[string]*Curve, error)
	GetCurve(label string) (*Curve, error)

	GetSensors() (*map[string]*Sensor, error)
	GetSensor(label string) (*Sensor, error)

	// GetWarnings returns the current warnings of all fans, sensors and curves. ErrNotFound if the daemon has no
	// warnings API (before fan2go added it).
	GetWarnings() (*[]apiv1.WarningEntry, error)

	// GetControllers returns the state of the controller of each fan, by the ID of the fan. ErrNotFound if the daemon
	// has no controller API (before fan2go added it).
	GetControllers() (*map[string]apiv1.ControllerState, error)
}

const (
	// RequestTimeout is the time a request of the REST API may take, including reading the response.
	RequestTimeout = 5 * time.Second
	// ConnectTimeout is the time connecting to the daemon may take.
	ConnectTimeout = 5 * time.Second
	// ResponseHeaderTimeout is the time the daemon may take to answer the request of the event stream. The stream
	// itself has no overall timeout.
	ResponseHeaderTimeout = 10 * time.Second
)

// ErrNotFound is returned for a 404 response: the API is not enabled, or (for a single item or a newer endpoint)
// the daemon does not know it. The UI shows it with a capitalized hint, see util.ErrorMessage in internal/ui/util.
var ErrNotFound = errors.New("fan2go API not found (is it enabled?)")

type Fan2goApiClientEcho struct {
	// hostPort is the host and port of the fan2go API, see joinHostPort
	hostPort  string
	webclient *http.Client
}

func NewApiClient(host string, port int) Fan2goApiClient {
	return &Fan2goApiClientEcho{
		hostPort:  joinHostPort(host, port),
		webclient: createWebclient(),
	}
}

// NewStreamClient creates a client of the push API (the event stream) of the fan2go daemon. Its HTTP client has no
// overall timeout, as the stream doesn't end on its own, only timeouts for connecting and for the response header.
func NewStreamClient(host string, port int) *apiv1.Client {
	return &apiv1.Client{
		BaseURL:    BaseUrl(host, port),
		HTTPClient: &http.Client{Transport: newTransport()},
	}
}

// BaseUrl returns the URL of the REST API of the fan2go daemon, e.g. "http://127.0.0.1:9001", see endpointUrl.
func BaseUrl(host string, port int) string {
	base := url.URL{Scheme: "http", Host: joinHostPort(host, port)}
	return base.String()
}

// JoinHostPort joins the host and the port of the fan2go API, e.g. "127.0.0.1:9001". IPv6 addresses may be
// configured with or without brackets, and with the zone index needed for link-local addresses, e.g.
// "[fe80::1%eth0]" (like the API host in the fan2go config).
func JoinHostPort(host string, port int) string {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func joinHostPort(host string, port int) string {
	return JoinHostPort(host, port)
}

// endpointUrl returns the URL of an API endpoint. Built as a url.URL rather than formatted, so the zone index of a
// link-local IPv6 address is encoded as URLs require ("%25eth0", a plain "%eth0" is an invalid escape), and labels
// are escaped.
func (client *Fan2goApiClientEcho) endpointUrl(segments ...string) string {
	endpoint := url.URL{Scheme: "http", Host: client.hostPort, Path: "/" + strings.Join(segments, "/")}
	return endpoint.String()
}

func newTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: ConnectTimeout, KeepAlive: 30 * time.Second}).DialContext
	transport.ResponseHeaderTimeout = ResponseHeaderTimeout
	return transport
}

func createWebclient() *http.Client {
	return &http.Client{Transport: newTransport(), Timeout: RequestTimeout}
}

func (client *Fan2goApiClientEcho) GetFans() (*map[string]*Fan, error) {
	var data map[string]*Fan
	return doGet(client.webclient, client.endpointUrl("fan"), data)
}

func (client *Fan2goApiClientEcho) GetFan(label string) (*Fan, error) {
	var data *Fan
	result, err := doGet(client.webclient, client.endpointUrl("fan", label), data)
	if err != nil {
		return nil, err
	}
	return *result, nil
}

func (client *Fan2goApiClientEcho) GetCurves() (*map[string]*Curve, error) {
	var data map[string]*Curve
	return doGet(client.webclient, client.endpointUrl("curve"), data)
}

func (client *Fan2goApiClientEcho) GetCurve(label string) (*Curve, error) {
	var data *Curve
	result, err := doGet(client.webclient, client.endpointUrl("curve", label), data)
	if err != nil {
		return nil, err
	}
	return *result, nil
}

func (client *Fan2goApiClientEcho) GetSensors() (*map[string]*Sensor, error) {
	var data map[string]*Sensor
	return doGet(client.webclient, client.endpointUrl("sensor"), data)
}

func (client *Fan2goApiClientEcho) GetSensor(label string) (*Sensor, error) {
	var data *Sensor
	result, err := doGet(client.webclient, client.endpointUrl("sensor", label), data)
	if err != nil {
		return nil, err
	}
	return *result, nil
}

func (client *Fan2goApiClientEcho) GetWarnings() (*[]apiv1.WarningEntry, error) {
	url := client.endpointUrl("warnings")

	var data []apiv1.WarningEntry
	return doGet(client.webclient, url, data)
}

func (client *Fan2goApiClientEcho) GetControllers() (*map[string]apiv1.ControllerState, error) {
	url := client.endpointUrl("controller")

	// the entries also have the ID of their fan ("id", "fanId" before fan2go 1.0), which is the key already
	var data map[string]apiv1.ControllerState
	result, err := doGet(client.webclient, url, data)
	if err != nil {
		return nil, err
	}
	NormalizeControllerStates(*result)
	return result, nil
}

func doGet[T any](client *http.Client, url string, data T) (*T, error) {

	// Build the request
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		// e.g. an invalid host in the config: without a request, sending it would panic
		logging.Warning("Error in req: %v", err)
		return nil, err
	}

	// Send it
	resp, err := client.Do(req)
	if err != nil {
		logging.Warning("error in send req: %v", err)
		return nil, err
	}

	// Defer the closing of the body
	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
			logging.Warning("error in close resp: %v", err)
		}
	}(resp.Body)

	// Check the status code
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	} else if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Unexpected API status code: %s", resp.Status)
	}

	// Use json.Decode for reading streams of JSON data
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		logging.Warning("invalid response of %s: %v", url, err)
		return nil, fmt.Errorf("invalid response of the fan2go API: %w", err)
	}

	return &data, nil
}
