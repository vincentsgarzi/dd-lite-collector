// Package metrics defines the series payload accepted by the intake endpoint.
package metrics

import (
	"errors"
	"fmt"
)

// Point is a [unix_timestamp, value] pair.
type Point [2]float64

type Series struct {
	Metric string   `json:"metric"`
	Type   string   `json:"type,omitempty"`
	Host   string   `json:"host,omitempty"`
	Tags   []string `json:"tags,omitempty"`
	Points []Point  `json:"points"`
}

type Payload struct {
	Series []Series `json:"series"`
}

var validTypes = map[string]bool{"": true, "gauge": true, "count": true, "rate": true}

// Validate reports the first problem in p.
func (p Payload) Validate() error {
	if len(p.Series) == 0 {
		return errors.New("payload has no series")
	}
	for i, s := range p.Series {
		if s.Metric == "" {
			return fmt.Errorf("series[%d]: metric name is required", i)
		}
		if !validTypes[s.Type] {
			return fmt.Errorf("series[%d]: unknown type %q", i, s.Type)
		}
		if len(s.Points) == 0 {
			return fmt.Errorf("series[%d]: at least one point is required", i)
		}
	}
	return nil
}
