package ui

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/fan"
	"testing"

	"github.com/rivo/tview"
)

func TestMainPage_PageNavigation(t *testing.T) {
	mainPage := NewMainPage(tview.NewApplication(), state.NewStore())

	pages := []Page{FansPage, CurvesPage, SensorsPage}
	for i, want := range pages {
		if got := mainPage.GetPageAtIndex(i); got != want {
			t.Fatalf("GetPageAtIndex(%d) = %q, want %q", i, got, want)
		}
	}

	if mainPage.page != FansPage {
		t.Fatalf("expected initial page %q, got %q", FansPage, mainPage.page)
	}
	for _, want := range []Page{CurvesPage, SensorsPage, FansPage} {
		mainPage.NextPage()
		if mainPage.page != want {
			t.Fatalf("NextPage: expected %q, got %q", want, mainPage.page)
		}
	}
	for _, want := range []Page{SensorsPage, CurvesPage, FansPage} {
		mainPage.PreviousPage()
		if mainPage.page != want {
			t.Fatalf("PreviousPage: expected %q, got %q", want, mainPage.page)
		}
	}
}

// OpenFanByID shows the fans page with the fan selected, the target of the links in the Used by section of a curve.
func TestMainPage_OpenFanByID(t *testing.T) {
	store := state.NewStore()
	store.UpdateFans(map[string]*client.Fan{
		"case-fan": {Config: client.FanConfig{ID: "case-fan"}},
		"cpu-fan":  {Config: client.FanConfig{ID: "cpu-fan"}},
	})
	mainPage := NewMainPage(tview.NewApplication(), store)
	mainPage.SetPage(SensorsPage)

	mainPage.OpenFanByID("cpu-fan")

	if mainPage.page != FansPage {
		t.Fatalf("expected page %q, got %q", FansPage, mainPage.page)
	}
	pagesPage, _ := mainPage.pagesMap.Get(FansPage)
	selected := pagesPage.(*fan.FansPage).GetSelectedItem()
	if selected == nil || selected.FanState.Fan.Config.ID != "cpu-fan" {
		t.Errorf("expected cpu-fan to be selected, got %v", selected)
	}
}
