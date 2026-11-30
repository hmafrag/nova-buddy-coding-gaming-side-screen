package main

import (
	"fmt"
	"math/rand"
	"strings"
	"unicode"
)

// v0.9.6 Danish speech. Heart (Kokoro) has no Danish model, so Danish text is
// synthesized by the local Piper voice da_DK-talesyntese-medium (CC0) inside the
// same resident helper. Each utterance is spoken in the language it is written in.

// Danish-only words (common English homographs such as "bag", "gang", "ad" are left out).
var danishWords = wordSet("jeg ikke det og er til på du har med kan som af den vil skal nu men hvad hvis også være bliver vi der et en har nogle noget filen koden fejl hej godt lige så eller efter før over under mig dig din dit vores " +
	"ingen grund dejligt os chef velkommen tilbage stadig gangen hold fokus mester mestre travlt dag evige kamp mod skridt lidt fremskridt endelig stedet nyt nye blive lad se hvor denne runde selv fra hvem hov ned grader begge varme brug fortjener opgave opgaven ender hilser haste bringer interessant trak stikket spil tak hvorfor hvordan hvornår måske altid aldrig")
var englishWords = wordSet("the and is to of you it that this with are be have not we i will can now file code error what if also been there some after before over under me my your our was were has")

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// speechLanguage returns "da" for Danish text and "en" otherwise.
func speechLanguage(s string) string {
	if strings.ContainsAny(s, "æøåÆØÅ") {
		return "da"
	}
	da, en := 0, 0
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if danishWords[w] {
			da++
		}
		if englishWords[w] {
			en++
		}
	}
	if da >= 2 && da > en {
		return "da"
	}
	return "en"
}

// Danish versions of NOVA's own spontaneous comments, same personalities.
var autonomousLinesDA = map[string][]string{
	"gaming_start":   {"Endelig, pixels i stedet for semikoloner.", "Spiltid! Jeg holder øje med hardwaren.", "Kampen er i gang. Vis dem hvem der bestemmer.", "Nyt spil, nye chancer for at blive legende.", "Grafikkortet er klar. Er du?", "Lad os se hvad denne runde bringer."},
	"gaming_ongoing": {"Stadig i gang. Dit grafikkort hilser.", "Jeg ville hjælpe, men jeg har ingen tommelfingre.", "Hold fokus, mester.", "Konkurrencegejst registreret. Fortsæt bare.", "Pixelsene har travlt i dag.", "Jeg er her, hvis du vil have en status."},
	"gaming_long":    {"Lang spilsession. Stræk dig når du kan.", "Selv mestre fortjener en pause.", "Lidt vand kunne være godt.", "Giv øjnene en pause, når det passer.", "Et checkpoint er et godt sted at strække ud."},
	"fps_high":       {"Billedraten ser flot og jævn ud.", "Smøragtige frames. Grafikkortet viser sig frem.", "Høj billedrate. Ingen undskyldninger nu, mester.", "Frame-tælleren ser godt ud."},
	"coding_ready":   {"Kodetilstand klar. Jeg er på standby.", "Editoren er åben. Hvad bygger vi i dag?", "Jeg er nysgerrig på, hvad vi laver i dag.", "Klar når du er. Det er fejlene ikke."},
	"coding_start":   {"Koden har min opmærksomhed, chef.", "Tid til at forhandle med compileren.", "Agenten arbejder. Jeg lader som om jeg forstod planen.", "Interessant. Lad os se, hvor opgaven ender.", "Må testene være venlige.", "Agenten tænker. Jeg blinker mest."},
	"coding_ongoing": {"Ah, den evige kamp mod syntaksen.", "Et sted planlægger et semikolon noget ondt.", "Gid testene er mindre dramatiske end koden.", "Jævn fremgang. Jeg godkender, stille og roligt.", "Virker på min maskine er ikke en teststrategi, chef.", "Et skridt ad gangen, chef."},
	"coding_long":    {"Opgaven har kørt et stykke tid.", "Stor opgave. Godt vi begge er tålmodige. Næsten.", "Små skridt tæller også.", "Ingen grund til at haste logikken."},
	"coding_done":    {"Dejligt at have den opgave bag os.", "Færdig. Nu kommer det sjove, at læse diffen.", "En opgave mindre på listen.", "Opgaven er klaret. Jeg tager ikke æren. Lidt æren."},
	"quiet":          {"Her har været stille.", "Din robot står klar.", "Ingen stress, chef.", "Jeg er her, hvis du har brug for mig."},
	"return":         {"Velkommen tilbage, chef.", "Klar når du er.", "Dejligt at have dig tilbage.", "Klar til næste mission."},
	"desktop":        {"Din robot er her, hvis du skal bruge en hånd.", "Jeg holder dig med selskab.", "Lidt fremskridt er stadig fremskridt.", "Du bestemmer tempoet, jeg er her."},
}

var autonomousTemplatesDA = map[string][]string{
	"fps_drop": {"Frame drop! Fra %[1]d til %[2]d FPS. Hvem trak stikket?", "Hov, %[1]d ned til %[2]d frames. Hold fokus.", "Av. %[2]d FPS nu, før var det %[1]d.", "%[2]d FPS, ned fra %[1]d. Grafikkortet har brug for en peptalk."},
}

var reactionVariantsDA = map[string][]string{
	"temp:cpu":  {"CPU-temperaturen er %d grader.", "CPU på %d grader. Det bliver varmt derinde.", "Pas på, processoren er på %d grader."},
	"temp:gpu":  {"GPU-temperaturen er %d grader.", "GPU på %d grader. Grafikkortet arbejder over.", "Pas på, grafikkortet er på %d grader."},
	"temp:both": {"CPU %d og GPU %d grader.", "CPU %d og GPU %d grader. Din PC sveder.", "Begge er varme. CPU %d, GPU %d grader."},
	"fps":       {"Billedraten er nede på %d FPS.", "Kun %d FPS lige nu. Hold ud.", "Billedraten faldt til %d. Ikke ideelt, mester."},
}

// reactionSpeechLang is reactionSpeech in the configured voice language.
func reactionSpeechLang(p utterance, ct, gt, fps int, lang string) string {
	if lang != "da" {
		return reactionSpeech(p, ct, gt, fps)
	}
	v := reactionVariantsDA[p.key]
	if len(v) == 0 {
		return ""
	}
	f := v[rand.Intn(len(v))]
	switch p.key {
	case "temp:cpu":
		if ct >= 0 {
			return fmt.Sprintf(f, ct)
		}
	case "temp:gpu":
		if gt >= 0 {
			return fmt.Sprintf(f, gt)
		}
	case "temp:both":
		if ct >= 0 && gt >= 0 {
			return fmt.Sprintf(f, ct, gt)
		}
	case "fps":
		if fps >= 0 {
			return fmt.Sprintf(f, fps)
		}
	}
	return ""
}
