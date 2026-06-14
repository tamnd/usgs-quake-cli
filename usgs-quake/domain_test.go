package usgsquake

import (
	"testing"
)

// These tests are offline: they exercise the URI driver's pure string functions,
// which need no network.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "usgsquake" {
		t.Errorf("Scheme = %q, want usgsquake", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "usgs-quake" {
		t.Errorf("Identity.Binary = %q, want usgs-quake", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in, typ, id string
	}{
		{"2023-01-01", "date", "2023-01-01"},
		{"2024-06-14", "date", "2024-06-14"},
		{"6.0", "magnitude", "6.0"},
		{"5.5", "magnitude", "5.5"},
		{"M7", "magnitude", "M7"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") should return error")
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("date", "2023-01-01")
	if err != nil {
		t.Fatalf("Locate date: %v", err)
	}
	want := "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/all_day.geojson"
	if got != want {
		t.Errorf("Locate date = %q, want %q", got, want)
	}

	got2, err := Domain{}.Locate("magnitude", "6.0")
	if err != nil {
		t.Fatalf("Locate magnitude: %v", err)
	}
	if got2 == "" {
		t.Error("Locate magnitude returned empty URL")
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "foo")
	if err == nil {
		t.Error("Locate unknown type should return error")
	}
}

func TestParseFeatureCollection(t *testing.T) {
	body := []byte(`{
		"type":"FeatureCollection",
		"metadata":{"generated":1721786732000,"count":1},
		"features":[{
			"type":"Feature",
			"id":"us7000n4y0",
			"properties":{
				"place":"Auckland Islands",
				"mag":6.0,
				"time":1721786732000,
				"updated":1721786800000,
				"type":"earthquake",
				"title":"M 6.0 - Auckland Islands",
				"status":"reviewed",
				"tsunami":0,
				"sig":628,
				"nst":45,
				"dmin":0.12,
				"rms":0.98,
				"gap":32,
				"magType":"mww",
				"net":"us",
				"code":"7000n4y0"
			},
			"geometry":{
				"type":"Point",
				"coordinates":[183.4,-50.2,10]
			}
		}]
	}`)

	quakes, err := parseFeatureCollection(body)
	if err != nil {
		t.Fatalf("parseFeatureCollection: %v", err)
	}
	if len(quakes) != 1 {
		t.Fatalf("got %d quakes, want 1", len(quakes))
	}
	q := quakes[0]
	if q.ID != "us7000n4y0" {
		t.Errorf("ID = %q, want us7000n4y0", q.ID)
	}
	if q.Place != "Auckland Islands" {
		t.Errorf("Place = %q, want Auckland Islands", q.Place)
	}
	if q.Magnitude != 6.0 {
		t.Errorf("Magnitude = %v, want 6.0", q.Magnitude)
	}
	if q.Time != 1721786732000 {
		t.Errorf("Time = %d, want 1721786732000", q.Time)
	}
	if q.Longitude != 183.4 {
		t.Errorf("Longitude = %v, want 183.4", q.Longitude)
	}
	if q.Latitude != -50.2 {
		t.Errorf("Latitude = %v, want -50.2", q.Latitude)
	}
	if q.Depth != 10 {
		t.Errorf("Depth = %v, want 10", q.Depth)
	}
	if q.MagType != "mww" {
		t.Errorf("MagType = %q, want mww", q.MagType)
	}
	if q.Net != "us" {
		t.Errorf("Net = %q, want us", q.Net)
	}
	if q.Sig != 628 {
		t.Errorf("Sig = %d, want 628", q.Sig)
	}
}
