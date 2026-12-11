package txwidgets

import (
	"testing"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
	"github.com/rivo/tview"
)

func TestSetWindowWarnings(t *testing.T) {
	window := tview.NewBox()

	SetWindowWarnings(window, "cpu", []apiv1.WarningEntry{{Code: "flatRpmCurve", Message: "flat"}})
	if title := window.GetTitle(); title != " ⚠ cpu " {
		t.Errorf("expected the marked title, got %q", title)
	}

	// the warning is gone
	SetWindowWarnings(window, "cpu", nil)
	if title := window.GetTitle(); title != " cpu " {
		t.Errorf("expected the plain title, got %q", title)
	}
}

func TestWarningsComponent(t *testing.T) {
	c := NewWarningsComponent()
	if c.HasWarnings() || c.GetText() != "" {
		t.Fatalf("expected no warnings initially, got %q", c.GetText())
	}

	c.SetWarnings([]apiv1.WarningEntry{
		{Code: "flatRpmCurve", Message: "RPM stays at ~750 [not a color tag]"},
		{Code: "other", Message: "second"},
		{Code: "noMessage"},
	})
	if !c.HasWarnings() {
		t.Fatalf("expected warnings")
	}
	// the messages from the daemon are escaped, a warning without a message shows its code
	if expected := "⚠ RPM stays at ~750 [not a color tag]\n⚠ second\n⚠ noMessage"; c.GetText() != expected {
		t.Errorf("expected %q, got %q", expected, c.GetText())
	}

	c.SetWarnings([]apiv1.WarningEntry{})
	if c.HasWarnings() || c.GetText() != "" {
		t.Errorf("expected no warnings after they are gone, got %q", c.GetText())
	}
}
