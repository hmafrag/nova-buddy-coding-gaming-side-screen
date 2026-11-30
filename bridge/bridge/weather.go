package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

// v1.0 idle clock and weather. Weather comes from Open-Meteo (free, no account, no
// API key). Only the configured city or its coordinates are sent; nothing else.

type weatherConfig struct {
	Enabled   bool    `json:"enabled"`
	City      string  `json:"city"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (c weatherConfig) located() bool {
	return c.Latitude != 0 || c.Longitude != 0
}

func parseWeatherConfig(b []byte) (weatherConfig, error) {
	var c weatherConfig
	if e := json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &c); e != nil {
		return weatherConfig{}, e
	}
	if len(c.City) > 80 || strings.ContainsAny(c.City, "\x00\r\n") || math.Abs(c.Latitude) > 90 || math.Abs(c.Longitude) > 180 {
		return weatherConfig{}, fmt.Errorf("invalid weather settings")
	}
	return c, nil
}

// wmoKind maps WMO weather codes to NOVA's icon kinds (nova_clock.h NW_*).
func wmoKind(code int) int {
	switch {
	case code == 0:
		return 1 // clear
	case code == 1 || code == 2:
		return 2 // partly cloudy
	case code == 3:
		return 3 // cloudy
	case code == 45 || code == 48:
		return 4 // fog
	case code >= 51 && code <= 67, code >= 80 && code <= 82:
		return 5 // drizzle / rain / showers
	case code >= 71 && code <= 77, code == 85 || code == 86:
		return 6 // snow
	case code >= 95 && code <= 99:
		return 7 // thunder
	}
	return 3
}

// weatherPacked turns an Open-Meteo forecast response into "kind,temp,high,low".
func weatherPacked(b []byte) (string, error) {
	var r struct {
		Current struct {
			Temperature *float64 `json:"temperature_2m"`
			Code        *int     `json:"weather_code"`
		} `json:"current"`
		Daily struct {
			Max []float64 `json:"temperature_2m_max"`
			Min []float64 `json:"temperature_2m_min"`
		} `json:"daily"`
	}
	if e := json.Unmarshal(b, &r); e != nil {
		return "", e
	}
	if r.Current.Temperature == nil || r.Current.Code == nil || len(r.Daily.Max) == 0 || len(r.Daily.Min) == 0 {
		return "", fmt.Errorf("weather response incomplete")
	}
	clamp := func(v float64) int { return int(math.Max(-60, math.Min(60, math.Round(v)))) }
	t, hi, lo := clamp(*r.Current.Temperature), clamp(r.Daily.Max[0]), clamp(r.Daily.Min[0])
	if lo > hi {
		lo, hi = hi, lo
	}
	return fmt.Sprintf("%d,%d,%d,%d", wmoKind(*r.Current.Code), t, hi, lo), nil
}

// geocodeResult picks the first match of an Open-Meteo geocoding response.
func geocodeResult(b []byte) (float64, float64, string, error) {
	var r struct {
		Results []struct {
			Name      string  `json:"name"`
			Country   string  `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if e := json.Unmarshal(b, &r); e != nil {
		return 0, 0, "", e
	}
	if len(r.Results) == 0 {
		return 0, 0, "", fmt.Errorf("city not found")
	}
	x := r.Results[0]
	return x.Latitude, x.Longitude, strings.TrimSpace(x.Name + ", " + x.Country), nil
}

// clockPacked is "unix,utc_offset_minutes,lang" for "home visual clock" (lang 1 = Danish).
func clockPacked(now time.Time, lang string) string {
	_, off := now.Zone()
	l := 0
	if lang == "da" {
		l = 1
	}
	return fmt.Sprintf("%d,%d,%d", now.Unix(), off/60, l)
}
