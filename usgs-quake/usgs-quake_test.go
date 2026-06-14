package usgsquake_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	usgsquake "github.com/tamnd/usgs-quake-cli/usgs-quake"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := usgsquake.NewClient()
	c.Rate = 0 // no pacing in the test

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := usgsquake.NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestGetReturns404Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := usgsquake.NewClient()
	c.Rate = 0

	_, err := c.Get(context.Background(), srv.URL)
	if err == nil {
		t.Error("expected error for 404, got nil")
	}
}

func TestGetContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte("slow"))
	}))
	defer srv.Close()

	c := usgsquake.NewClient()
	c.Rate = 0

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := c.Get(ctx, srv.URL)
	if err == nil {
		t.Error("expected context cancellation error")
	}
}

func TestFeedMockServer(t *testing.T) {
	geojson := `{
		"type":"FeatureCollection",
		"metadata":{"generated":1721786732000,"count":2},
		"features":[
			{
				"type":"Feature",
				"id":"us7000n4y0",
				"properties":{
					"place":"Auckland Islands",
					"mag":6.0,
					"time":1721786732000,
					"type":"earthquake",
					"title":"M 6.0 - Auckland Islands",
					"status":"reviewed",
					"sig":628,
					"magType":"mww",
					"net":"us"
				},
				"geometry":{"type":"Point","coordinates":[183.4,-50.2,10]}
			},
			{
				"type":"Feature",
				"id":"us7000abc1",
				"properties":{
					"place":"Japan",
					"mag":7.2,
					"time":1721700000000,
					"type":"earthquake",
					"title":"M 7.2 - Japan",
					"status":"reviewed",
					"sig":800,
					"magType":"mww",
					"net":"us"
				},
				"geometry":{"type":"Point","coordinates":[140.1,38.5,35]}
			}
		]
	}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, geojson)
	}))
	defer srv.Close()

	c := usgsquake.NewClient()
	c.Rate = 0
	// Override BaseURL via direct get for mock testing
	body, err := c.Get(context.Background(), srv.URL+"/fdsnws/event/1/query?format=geojson&limit=20&minmagnitude=5&orderby=time")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(body) == 0 {
		t.Error("empty body from mock server")
	}
}

func TestCountMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "19")
	}))
	defer srv.Close()

	c := usgsquake.NewClient()
	c.Rate = 0

	body, err := c.Get(context.Background(), srv.URL+"/fdsnws/event/1/count")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(body) != "19" {
		t.Errorf("count body = %q, want 19", string(body))
	}
}

func TestNewClientDefaults(t *testing.T) {
	c := usgsquake.NewClient()
	if c.Rate != 500*time.Millisecond {
		t.Errorf("Rate = %v, want 500ms", c.Rate)
	}
	if c.Retries != 5 {
		t.Errorf("Retries = %d, want 5", c.Retries)
	}
	if c.UserAgent == "" {
		t.Error("UserAgent should not be empty")
	}
}
