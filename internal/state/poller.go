package state

import (
	"errors"
	"fan2go-tui/internal/client"
	"sync"

	apiv1 "github.com/markusressel/fan2go/pkg/api/v1"
)

type Poller struct {
	apiClient client.Fan2goApiClient
	store     *Store
	onUpdate  func(error)
}

func NewPoller(apiClient client.Fan2goApiClient, store *Store, onUpdate func(error)) *Poller {
	return &Poller{
		apiClient: apiClient,
		store:     store,
		onUpdate:  onUpdate,
	}
}

func (p *Poller) FetchAndUpdate() {
	var wg sync.WaitGroup
	wg.Add(4)

	var fanErr, curveErr, sensorErr error

	go func() {
		defer wg.Done()
		fans, err := p.apiClient.GetFans()
		if err == nil && fans != nil {
			p.store.UpdateFans(*fans)
		} else if err != nil {
			fanErr = err
		}
	}()

	go func() {
		defer wg.Done()
		curves, err := p.apiClient.GetCurves()
		if err == nil && curves != nil {
			p.store.UpdateCurves(*curves)
		} else if err != nil {
			curveErr = err
		}
	}()

	go func() {
		defer wg.Done()
		sensors, err := p.apiClient.GetSensors()
		if err == nil && sensors != nil {
			p.store.UpdateSensors(*sensors)
		} else if err != nil {
			sensorErr = err
		}
	}()

	go func() {
		defer wg.Done()
		p.fetchWarnings()
	}()

	wg.Wait()
	if p.onUpdate != nil {
		var combinedErr error
		if fanErr != nil {
			combinedErr = fanErr
		} else if curveErr != nil {
			combinedErr = curveErr
		} else if sensorErr != nil {
			combinedErr = sensorErr
		}
		p.onUpdate(combinedErr)
	}
}

// fetchWarnings updates the warnings in the store. Its errors are not reported: a daemon without the warnings API
// (404) is not an error, and the other endpoints report a daemon that cannot be reached.
func (p *Poller) fetchWarnings() {
	warnings, err := p.apiClient.GetWarnings()
	switch {
	case errors.Is(err, client.ErrNotFound):
		p.store.SetWarnings(nil)
	case err == nil && warnings != nil:
		if *warnings == nil {
			// "null" or an empty body: the API exists, there are no warnings
			p.store.SetWarnings([]apiv1.WarningEntry{})
		} else {
			p.store.SetWarnings(*warnings)
		}
	}
}
