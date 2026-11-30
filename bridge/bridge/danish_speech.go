package main

import (
	"fmt"
	"strings"
	"time"
)

// v0.9.6: language-aware versions of NOVA's factual answers. English keeps the
// original functions unchanged; Danish is produced here.

var daWeekdays = []string{"søndag", "mandag", "tirsdag", "onsdag", "torsdag", "fredag", "lørdag"}
var daMonths = []string{"januar", "februar", "marts", "april", "maj", "juni", "juli", "august", "september", "oktober", "november", "december"}

const daNoHardware = "Hardwaremålingerne er ikke tilgængelige lige nu."

func localTimeReplyLang(key string, now time.Time, lang string) string {
	if lang != "da" {
		return localTimeReply(key, now)
	}
	switch key {
	case "time":
		return fmt.Sprintf("Klokken er %s.", now.Format("15:04"))
	case "date":
		return fmt.Sprintf("I dag er det %s den %d. %s %d.", daWeekdays[now.Weekday()], now.Day(), daMonths[now.Month()-1], now.Year())
	}
	return ""
}

func hardwareSpeechLang(s hardwareVoiceSample, now time.Time, lang string) string {
	if lang != "da" {
		return hardwareSpeech(s, now)
	}
	if s.at.IsZero() || now.Sub(s.at) > 15*time.Second {
		return daNoHardware
	}
	parts := []string{}
	if s.cpu >= 0 {
		parts = append(parts, fmt.Sprintf("CPU %d grader", s.cpu))
	}
	if s.gpu >= 0 {
		parts = append(parts, fmt.Sprintf("GPU %d grader", s.gpu))
	}
	if s.ram >= 0 {
		parts = append(parts, fmt.Sprintf("RAM %d procent", s.ram))
	}
	if s.fps >= 0 {
		parts = append(parts, fmt.Sprintf("%d FPS", s.fps))
	}
	if len(parts) == 0 {
		return daNoHardware
	}
	return strings.Join(parts, ". ") + "."
}

func codexSpeechLang(five, week int, lang string) string {
	if lang != "da" {
		return codexSpeech(five, week)
	}
	parts := []string{}
	if five >= 0 {
		parts = append(parts, fmt.Sprintf("%d procent for fem timer", five))
	}
	if week >= 0 {
		parts = append(parts, fmt.Sprintf("%d procent denne uge", week))
	}
	if len(parts) == 0 {
		return "Codex-forbruget er ikke tilgængeligt lige nu."
	}
	return "Codex tilbage: " + strings.Join(parts, " og ") + "."
}

func voiceMetricLang(intent string, s hardwareVoiceSample, now time.Time, lang string) string {
	if lang != "da" {
		return voiceMetric(intent, s, now)
	}
	if s.at.IsZero() || now.Sub(s.at) > 15*time.Second {
		return daNoHardware
	}
	switch intent {
	case "cpu":
		if s.cpu >= 0 {
			return fmt.Sprintf("Din CPU-temperatur er %d grader.", s.cpu)
		}
	case "gpu":
		if s.gpu >= 0 {
			return fmt.Sprintf("Din GPU-temperatur er %d grader.", s.gpu)
		}
	case "fps":
		if s.fps >= 0 {
			return fmt.Sprintf("Din billedrate er %d FPS.", s.fps)
		}
		return "Der er ingen aktuel billedrate fra et spil."
	case "ram":
		if s.ram >= 0 {
			return fmt.Sprintf("Du bruger %d procent af din RAM.", s.ram)
		}
	}
	return "Den måling er ikke tilgængelig lige nu."
}

func minutesTextDA(seconds int64) string {
	if seconds <= 0 {
		return "nul minutter"
	}
	if seconds < 60 {
		return "under et minut"
	}
	if seconds < 3600 {
		return fmt.Sprintf("%d minutter", seconds/60)
	}
	return fmt.Sprintf("%d timer og %d minutter", seconds/3600, (seconds%3600)/60)
}

func (m *memoryStore) familiarGreetingLang(lang string) string {
	if lang != "da" {
		return m.familiarGreeting()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.data.Enabled || m.data.Conversations < 5 {
		return ""
	}
	return fmt.Sprintf("Velkommen tilbage, chef. Vi har haft %d samtaler!", m.data.Conversations)
}

func (m *memoryStore) answerLang(intent string, now time.Time, lang string) string {
	if lang != "da" {
		return m.answer(intent, now)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.data
	if !d.Enabled {
		return "Den lokale hukommelse er slået fra, chef."
	}
	switch intent {
	case "memory_yesterday", "memory_today":
		day := now
		if intent == "memory_yesterday" {
			day = day.AddDate(0, 0, -1)
		}
		if v := d.Days[day.Format("2006-01-02")]; v != nil {
			if name, seconds := topGame(v.Games); name != "" {
				return fmt.Sprintf("Mest spillet: %s, cirka %s.", name, minutesTextDA(seconds))
			}
		}
		return "Jeg har ingen spilletid registreret den dag."
	case "memory_last":
		if d.LastGame != "" {
			return "Det sidste spil, jeg så, var " + d.LastGame + "."
		}
		return "Jeg har ikke set et understøttet spil endnu."
	case "memory_favorite":
		if d.Favorite != "" {
			return "Dit gemte yndlingsspil er " + d.Favorite + "."
		}
		return "Du har ikke valgt et yndlingsspil i indstillingerne."
	case "memory_stats":
		return fmt.Sprintf("Jeg har modtaget %d kommandoer og %d samtaler.", d.Commands, d.Conversations)
	case "memory_coding":
		if v := d.Days[now.Format("2006-01-02")]; v != nil {
			return "Registreret kodetid i dag: " + minutesTextDA(v.Coding) + "."
		}
		return "Ingen kodetid registreret i dag."
	case "memory_time":
		if v := d.Days[now.Format("2006-01-02")]; v != nil {
			return "Vi har været forbundet i cirka " + minutesTextDA(v.Connected) + " i dag."
		}
		return "Ingen forbindelsestid registreret i dag."
	}
	return "Det har jeg ikke noget svar på i hukommelsen."
}
