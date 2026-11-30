package main

import (
	"testing"
	"time"
)

func TestWeatherPacked(t *testing.T) {
	b := []byte(`{"current":{"temperature_2m":6.6,"weather_code":61},"daily":{"temperature_2m_max":[8.9],"temperature_2m_min":[2.4]}}`)
	if s, e := weatherPacked(b); e != nil || s != "5,7,9,2" {
		t.Fatal(s, e)
	}
	if s, _ := weatherPacked([]byte(`{"current":{"temperature_2m":-12.4,"weather_code":73},"daily":{"temperature_2m_max":[-15],"temperature_2m_min":[-4]}}`)); s != "6,-12,-4,-15" {
		t.Fatal("frost/swapped range:", s)
	}
	for _, bad := range []string{`{}`, `{"current":{"temperature_2m":5},"daily":{"temperature_2m_max":[6],"temperature_2m_min":[1]}}`, `not json`} {
		if _, e := weatherPacked([]byte(bad)); e == nil {
			t.Error("accepted", bad)
		}
	}
	for code, kind := range map[int]int{0: 1, 2: 2, 3: 3, 45: 4, 53: 5, 81: 5, 75: 6, 86: 6, 95: 7, 999: 3} {
		if wmoKind(code) != kind {
			t.Errorf("wmo %d -> %d", code, wmoKind(code))
		}
	}
}

func TestGeocodeAndConfig(t *testing.T) {
	lat, lon, name, e := geocodeResult([]byte(`{"results":[{"name":"Aarhus","country":"Danmark","latitude":56.15674,"longitude":10.21076}]}`))
	if e != nil || lat < 56 || lon < 10 || name != "Aarhus, Danmark" {
		t.Fatal(lat, lon, name, e)
	}
	if _, _, _, e := geocodeResult([]byte(`{}`)); e == nil {
		t.Fatal("empty result accepted")
	}
	if c, e := parseWeatherConfig([]byte("\ufeff{\"enabled\":true,\"city\":\"Odense\"}")); e != nil || !c.Enabled || c.City != "Odense" || c.located() {
		t.Fatal(c, e)
	}
	if _, e := parseWeatherConfig([]byte(`{"latitude":120}`)); e == nil {
		t.Fatal("bad latitude accepted")
	}
}

func TestClockPacked(t *testing.T) {
	loc := time.FixedZone("CET", 3600)
	now := time.Date(2026, 11, 29, 22, 31, 0, 0, loc)
	if s := clockPacked(now, "da"); s != "1795987860,60,1" {
		t.Fatal(s)
	}
	if s := clockPacked(now.In(time.FixedZone("CEST", 7200)), "en"); s != "1795987860,120,0" {
		t.Fatal(s)
	}
}
