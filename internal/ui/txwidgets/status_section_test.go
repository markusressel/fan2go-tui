package txwidgets

import (
	"fan2go-tui/internal/client"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

func TestStatusSections(t *testing.T) {
	if sections := StatusSections(nil, nil); len(sections) != 0 {
		t.Errorf("expected no section without a status, got %v", sections)
	}

	sections := StatusSections(
		&apiv1.ControllerState{State: "stopped", Since: time.Now(), Error: "boom"},
		[]apiv1.WarningEntry{{Kind: "fan", ID: "fan", Code: "flatRpmCurve", Message: "flat"}, {Code: "noMessage"}},
	)
	if len(sections) != 1 {
		t.Fatalf("expected one section, got %v", sections)
	}
	var lines []string
	for _, field := range sections[0].Fields {
		lines = append(lines, field.Label+"="+field.Value)
	}
	text := strings.Join(lines, ",")
	for _, expected := range []string{"Controller=stopped", "Error=boom", "Warning=flat", "Warning=noMessage", "Since="} {
		if !strings.Contains(text, expected) {
			t.Errorf("expected %q in %q", expected, text)
		}
	}
}

func TestStatusSectionIsShownAfterGeneral(t *testing.T) {
	component := NewConfigInfoComponent()
	sections := append(FanConfigSections(client.FanConfig{ID: "fan", HwMon: &client.HwMonFanConfig{Platform: "nct6798"}}), StatusSections(&apiv1.ControllerState{State: "running"}, nil)...)
	component.SetSections(sections)
	text := component.layout.GetText(true)
	general, status, source := strings.Index(text, "[General]"), strings.Index(text, "[Status]"), strings.Index(text, "nct6798")
	if general < 0 || status < 0 || source < 0 || !(general < status && status < source) {
		t.Errorf("expected General, then Status, then the source, got:\n%s", text)
	}
}
