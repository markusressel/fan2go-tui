package txwidgets

import (
	"fan2go-tui/internal/client"
	"strings"
	"testing"

	"github.com/rivo/tview"
)

// Collapsed, the source section of a sensor shows only its header; the General section stays.
func TestToggleSectionCollapse(t *testing.T) {
	t.Cleanup(func() { sectionsCollapsed = false })
	InitSectionCollapse()
	sections := SensorConfigSections(client.SensorConfig{ID: "cpu", HwMon: &client.HwMonSensorConfig{Platform: "nct6798"}})
	c := NewConfigInfoComponent()
	text := func() string {
		c.SetSections(sections)
		return c.GetPrimitive().(*tview.TextView).GetText(true)
	}

	if shown := text(); !strings.Contains(shown, "nct6798") {
		t.Fatalf("expected the HwMon fields by default, got %q", shown)
	}

	ToggleSectionCollapse()
	shown := text()
	if strings.Contains(shown, "nct6798") || !strings.Contains(shown, "[HwMon] …") || !strings.Contains(shown, "ID cpu") {
		t.Errorf("expected the HwMon section collapsed and General shown, got %q", shown)
	}

	ToggleSectionCollapse()
	if shown := text(); !strings.Contains(shown, "nct6798") {
		t.Errorf("expected the HwMon fields again, got %q", shown)
	}
}
