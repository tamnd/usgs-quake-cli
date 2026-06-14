package usgsquake

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes the USGS Earthquake Hazards API as a kit Domain.
// Import it blank to enable the driver in a multi-domain host:
//
//	import _ "github.com/tamnd/usgs-quake-cli/usgs-quake"
func init() { kit.Register(Domain{}) }

// Domain is the usgs-quake driver.
type Domain struct{}

// Info describes the scheme and identity for this domain.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "usgsquake",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "usgs-quake",
			Short:  "A command line for USGS earthquake data.",
			Long: `A command line for the USGS Earthquake Hazards Program.

usgs-quake reads public earthquake data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools. No API
key, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/usgs-quake-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "feed",
		Group:   "read",
		List:    true,
		Summary: "List recent earthquakes filtered by magnitude and date",
	}, feedOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "count",
		Group:   "read",
		Single:  true,
		Summary: "Count earthquakes matching the given filters",
	}, countOp)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type feedInput struct {
	MinMag    float64 `kit:"flag" help:"minimum magnitude" default:"5.0"`
	StartTime string  `kit:"flag" help:"start date YYYY-MM-DD"`
	EndTime   string  `kit:"flag" help:"end date YYYY-MM-DD"`
	Limit     int     `kit:"flag,inherit" help:"max results" default:"20"`
	OrderBy   string  `kit:"flag" help:"sort order: time|magnitude" default:"time"`
	Client    *Client `kit:"inject"`
}

type countInput struct {
	MinMag    float64 `kit:"flag" help:"minimum magnitude" default:"5.0"`
	StartTime string  `kit:"flag" help:"start date YYYY-MM-DD" default:"2023-01-01"`
	EndTime   string  `kit:"flag" help:"end date YYYY-MM-DD" default:"2023-12-31"`
	Client    *Client `kit:"inject"`
}

// --- handlers ---

func feedOp(ctx context.Context, in feedInput, emit func(*Earthquake) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	u := fmt.Sprintf("%s/fdsnws/event/1/query?format=geojson&limit=%d&minmagnitude=%g&orderby=%s",
		BaseURL, limit, in.MinMag, in.OrderBy)
	if in.StartTime != "" {
		u += "&starttime=" + in.StartTime
	}
	if in.EndTime != "" {
		u += "&endtime=" + in.EndTime
	}

	body, err := in.Client.Get(ctx, u)
	if err != nil {
		return err
	}

	quakes, err := parseFeatureCollection(body)
	if err != nil {
		return err
	}
	for _, q := range quakes {
		if err := emit(q); err != nil {
			return err
		}
	}
	return nil
}

func countOp(ctx context.Context, in countInput, emit func(*Count) error) error {
	u := fmt.Sprintf("%s/fdsnws/event/1/count?minmagnitude=%g&starttime=%s&endtime=%s",
		BaseURL, in.MinMag, in.StartTime, in.EndTime)

	body, err := in.Client.Get(ctx, u)
	if err != nil {
		return err
	}

	n, err := strconv.Atoi(strings.TrimSpace(string(body)))
	if err != nil {
		return fmt.Errorf("parse count: %w", err)
	}
	return emit(&Count{Count: n})
}

// --- wire decoding ---

// featureCollection is the GeoJSON envelope returned by the USGS query endpoint.
type featureCollection struct {
	Features []struct {
		ID         string `json:"id"`
		Properties struct {
			Place   string  `json:"place"`
			Mag     float64 `json:"mag"`
			Time    int64   `json:"time"`
			Type    string  `json:"type"`
			Status  string  `json:"status"`
			Title   string  `json:"title"`
			Sig     int     `json:"sig"`
			MagType string  `json:"magType"`
			Net     string  `json:"net"`
		} `json:"properties"`
		Geometry struct {
			Coordinates []float64 `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

func parseFeatureCollection(body []byte) ([]*Earthquake, error) {
	var fc featureCollection
	if err := json.Unmarshal(body, &fc); err != nil {
		return nil, fmt.Errorf("parse feed: %w", err)
	}
	out := make([]*Earthquake, 0, len(fc.Features))
	for _, f := range fc.Features {
		q := &Earthquake{
			ID:        f.ID,
			Place:     f.Properties.Place,
			Magnitude: f.Properties.Mag,
			Time:      f.Properties.Time,
			Type:      f.Properties.Type,
			Status:    f.Properties.Status,
			Title:     f.Properties.Title,
			Sig:       f.Properties.Sig,
			MagType:   f.Properties.MagType,
			Net:       f.Properties.Net,
		}
		if len(f.Geometry.Coordinates) >= 3 {
			q.Longitude = f.Geometry.Coordinates[0]
			q.Latitude = f.Geometry.Coordinates[1]
			q.Depth = f.Geometry.Coordinates[2]
		}
		out = append(out, q)
	}
	return out, nil
}

// --- Resolver ---

// Classify turns an input string into a (type, id) pair.
// A YYYY-MM-DD date string maps to type "date"; everything else to "magnitude".
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("empty usgs-quake reference")
	}
	// date-like: matches YYYY-MM-DD
	if len(input) == 10 && input[4] == '-' && input[7] == '-' {
		return "date", input, nil
	}
	return "magnitude", input, nil
}

// Locate returns the live URL for a (type, id) pair.
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "date":
		return "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/all_day.geojson", nil
	case "magnitude":
		return fmt.Sprintf("%s/fdsnws/event/1/query?format=geojson&minmagnitude=%s&orderby=time", BaseURL, id), nil
	default:
		return "", errs.Usage("usgs-quake has no resource type %q", uriType)
	}
}
