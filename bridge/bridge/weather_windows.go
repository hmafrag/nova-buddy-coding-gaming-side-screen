//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var weatherPath = filepath.Join(root, "weather.json")

var (
	weatherMu     sync.Mutex
	weatherLatest string // "kind,temp,high,low" or ""
	weatherInfo   = "Weather off (set a city in weather.json)"
)

func currentWeather() string {
	weatherMu.Lock()
	defer weatherMu.Unlock()
	return weatherLatest
}
func setWeather(packed, info string) {
	weatherMu.Lock()
	if packed != "" {
		weatherLatest = packed
	}
	weatherInfo = info
	weatherMu.Unlock()
	modeLog("WEATHER " + info)
}

func weatherGet(c *http.Client, u string) ([]byte, error) {
	req, e := http.NewRequest("GET", u, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "NOVA-Bridge") // generic client name, no personal data
	resp, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 65536))
}

// weatherWorker refreshes the weather every 30 minutes while it is enabled.
func weatherWorker() {
	defer wg.Done()
	client := &http.Client{Timeout: 12 * time.Second}
	for {
		next := 30 * time.Minute
		b, e := os.ReadFile(weatherPath)
		if os.IsNotExist(e) {
			cfg, _ := json.MarshalIndent(weatherConfig{}, "", "  ")
			_ = os.WriteFile(weatherPath, cfg, 0600)
		}
		cfg, ce := parseWeatherConfig(b)
		switch {
		case e != nil || ce != nil || !cfg.Enabled || (cfg.City == "" && !cfg.located()):
			next = time.Minute // re-check the settings file
		default:
			if !cfg.located() {
				gb, ge := weatherGet(client, "https://geocoding-api.open-meteo.com/v1/search?count=1&language=da&format=json&name="+url.QueryEscape(cfg.City))
				lat, lon, name, ge2 := 0.0, 0.0, "", ge
				if ge == nil {
					lat, lon, name, ge2 = geocodeResult(gb)
				}
				if ge2 != nil {
					setWeather("", "city lookup failed: "+ge2.Error())
					next = 10 * time.Minute
					break
				}
				cfg.Latitude, cfg.Longitude, cfg.City = lat, lon, name
				if out, je := json.MarshalIndent(cfg, "", "  "); je == nil {
					_ = os.WriteFile(weatherPath, out, 0600) // look the city up only once
				}
			}
			q := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%.3f&longitude=%.3f&current=temperature_2m,weather_code&daily=temperature_2m_max,temperature_2m_min&timezone=auto&forecast_days=1", cfg.Latitude, cfg.Longitude)
			wb, we := weatherGet(client, q)
			packed := ""
			if we == nil {
				packed, we = weatherPacked(wb)
			}
			if we != nil {
				setWeather("", "update failed: "+we.Error())
				next = 5 * time.Minute
			} else {
				setWeather(packed, "OK "+cfg.City+" "+packed)
			}
		}
		if !wait(next) {
			return
		}
	}
}
