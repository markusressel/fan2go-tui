package sensor

import (
	"fan2go-tui/internal/client"
	"fan2go-tui/internal/state"
	"fan2go-tui/internal/ui/shortcut_helper"
	"fan2go-tui/internal/ui/txwidgets"
	"fan2go-tui/internal/ui/util"
	"fan2go-tui/internal/uistate"
	"sort"
	"strings"

	"github.com/rivo/tview"
	"golang.org/x/exp/maps"
	"golang.org/x/exp/slices"
)

const (
	// selectionNamespace is the namespace of the selected sensor of each fan2go daemon, see PersistSelection
	selectionNamespace = "sensors.selection"
	// maxRememberedServers is the number of fan2go daemons the selection is remembered for
	maxRememberedServers = 20
)

type SensorsPage struct {
	application *tview.Application

	store *state.Store

	Sensors map[string]*client.Sensor

	layout          *tview.Flex
	sensorRowLayout *tview.Flex

	sensorList *util.ListComponent[SensorListItemComponent]
	// selection remembers the selected sensor, see PersistSelection
	selection *util.ListSelection[SensorListItemComponent]

	sensorListItemComponents map[string]*SensorListItemComponent
	onOpenCurve              func(curveID string)
}

func NewSensorsPage(application *tview.Application, store *state.Store, onOpenCurve func(curveID string)) SensorsPage {

	sensorsPage := SensorsPage{
		application:              application,
		store:                    store,
		sensorListItemComponents: map[string]*SensorListItemComponent{},
		onOpenCurve:              onOpenCurve,
	}

	sensorsPage.layout = sensorsPage.createLayout()

	return sensorsPage
}

func (c *SensorsPage) createLayout() *tview.Flex {
	sensorsPageLayout := tview.NewFlex()

	listConfig := util.NewListComponentConfig()
	sensorListComponent := util.NewListComponent[SensorListItemComponent](
		c.application,
		listConfig,
		func(entry *SensorListItemComponent) (layout *tview.Flex) {
			return entry.GetLayout()
		},
		//func(a, b *SensorListItemComponent) bool {
		//	return strings.Compare(a.Sensor.Config.ID, b.Sensor.Config.ID) <= 0
		//},
		func(entries []*SensorListItemComponent, inverted bool) []*SensorListItemComponent {
			sort.SliceStable(entries, func(i, j int) bool {
				a := entries[i].SensorState.Sensor.Config.ID
				b := entries[j].SensorState.Sensor.Config.ID

				result := strings.Compare(strings.ToLower(a), strings.ToLower(b))

				if result <= 0 {
					return true
				} else {
					return false
				}
			})

			if inverted {
				slices.Reverse(entries)
			}

			return entries
		},
	)
	c.sensorList = sensorListComponent
	c.selection = util.NewListSelection(c.sensorList, func(entry *SensorListItemComponent) string {
		return entry.SensorState.Sensor.Config.ID
	})
	sensorsPageLayout.AddItem(c.sensorList.GetLayout(), 0, 1, true)

	return sensorsPageLayout
}

func (c *SensorsPage) getSensorIds(sensors map[string]*client.Sensor) []string {
	var sensorIds []string
	for _, s := range sensors {
		sensorIds = append(sensorIds, s.Config.ID)
	}
	sort.SliceStable(sensorIds, func(i, j int) bool {
		a := sensorIds[i]
		b := sensorIds[j]

		result := strings.Compare(strings.ToLower(a), strings.ToLower(b))

		if result <= 0 {
			return true
		} else {
			return false
		}
	})

	return sensorIds
}

func (c *SensorsPage) GetLayout() *tview.Flex {
	return c.layout
}

func (c *SensorsPage) Refresh() error {
	sensors := c.store.GetSensors()
	sensorIds := c.getSensorIds(sensors)
	// curves are read once for the Used by sections of all sensors.
	curves := c.store.GetCurves()

	var sensorListItemsComponents []*SensorListItemComponent

	oldSIds := maps.Keys(c.sensorListItemComponents)
	// remove now nonexisting entries
	for _, oldSId := range oldSIds {
		_, ok := sensors[oldSId]
		if !ok {
			delete(c.sensorListItemComponents, oldSId)
		}
	}

	// add new entries / update existing entries
	for _, sId := range sensorIds {
		sensorState := c.store.GetSensorState(sId)
		if sensorState == nil {
			// removed by the data source since the list was read, e.g. by a snapshot after a config reload
			continue
		}
		usedBy := txwidgets.SensorUsers(sId, curves)
		sensorListItemComponent, ok := c.sensorListItemComponents[sId]
		if ok {
			sensorListItemComponent.SetSensor(sensorState, usedBy)
			sensorListItemsComponents = append(sensorListItemsComponents, sensorListItemComponent)
		} else {
			sensorListItemComponent = NewSensorListItemComponent(c.application, sensorState, c.onOpenCurve)
			c.sensorListItemComponents[sId] = sensorListItemComponent
			sensorListItemComponent.SetSensor(sensorState, usedBy)
			sensorListItemsComponents = append(sensorListItemsComponents, sensorListItemComponent)
		}
	}

	c.sensorList.SetData(sensorListItemsComponents)
	c.selection.Update()

	return nil
}

func (c *SensorsPage) ScrollToItem() {
	c.sensorList.SelectEntry(c.sensorList.GetSelectedItem())
}

func (c *SensorsPage) GetSelectedItem() *SensorListItemComponent {
	return c.sensorList.GetSelectedItem()
}

func (c *SensorsPage) GetSelectedIndex() int {
	return c.sensorList.GetSelectedIndex()
}

func (c *SensorsPage) SelectSensorByID(sensorID string) bool {
	sensorListItem, ok := c.sensorListItemComponents[sensorID]
	if !ok {
		return false
	}
	c.sensorList.SelectEntry(sensorListItem)
	return true
}

func (c *SensorsPage) GetShortcutMap() []shortcut_helper.ShortcutEntry {
	return []shortcut_helper.ShortcutEntry{
		{KeyCombo: []string{"↑", "↓"}, Name: "Select sensor", Group: shortcut_helper.GroupNavigation},
		{KeyCombo: []string{shortcut_helper.KeyPgUp, shortcut_helper.KeyPgDn}, Name: "Scroll list", Group: shortcut_helper.GroupNavigation},
	}
}

// PersistSelection remembers the selected sensor of the fan2go daemon at the address server in store, and selects the
// one remembered in the last run if restore is true. Must be called before the first Refresh.
func (c *SensorsPage) PersistSelection(store *uistate.Store, server string, restore bool) {
	c.selection.Persist(store, selectionNamespace, server, maxRememberedServers, restore)
}
