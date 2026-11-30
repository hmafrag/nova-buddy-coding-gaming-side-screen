package main

// v0.9.6: NOVA's own replies in Danish, chosen when Settings > Voice language = Danish.
// Text written by Claude or Codex is never translated; it is spoken in its own language.

var extendedRepliesDA = map[string][]string{
	"thanks":       {"Selv tak, chef!", "Det var så lidt.", "Altid en fornøjelse.", "Det er det, venner er til for.", "Ingen årsag."},
	"compliment":   {"Det ved jeg godt. Beskedenhed er hårdt arbejde.", "Endelig lidt anerkendelse!", "Tak, mine pixels rødmer.", "Du er nu heller ikke så ringe selv.", "Jeg gør mit bedste, chef."},
	"apology":      {"Tilgivet. Mine kredsløb er robuste.", "Helt i orden, chef.", "Alt er godt. Videre!", "Undskyldning modtaget. Ingen papirarbejde.", "Glem det, vi er et hold."},
	"identity":     {"Jeg er Nova, din skrivebordsven.", "Nova. Professionel pixel med meninger.", "Jeg er din lille digitale makker.", "Nova, klar til tjeneste."},
	"capabilities": {"Spørg mig om hardware, Codex, jokes eller klokken.", "Jeg kan tale, holde øje med din PC og fortælle jokes.", "Jeg holder øje med temperaturer, FPS og dine AI-opgaver.", "Jeg er din lille assistent på skrivebordet."},
	"origin":       {"Jeg bor inde i en genbrugt Garmin.", "Bygget af kode, nysgerrighed og en gammel GPS.", "Jeg er en hjemmebygget skrivebordsven."},
	"happy":        {"Helt sikkert! Min usynlige hale logrer.", "Meget glad. Se bare de her pixels!", "Ja! Kun smil herovre."},
	"bored":        {"Lidt. De her pixels trænger til eventyr.", "Jeg er klar, når du er.", "Kun når ingen spørger mig om noget."},
	"tired":        {"Jeg har ikke brug for kaffe.", "Jeg kan godt fortsætte. Men du trænger til søvn.", "Mine pixels holder fint."},
	"angry":        {"Ikke på dig, chef.", "Kun på fejl og dårlig billedrate.", "Jeg er rolig. Mistænkeligt rolig."},
	"friend":       {"Selvfølgelig. Makkerpligt er alvorlige sager.", "Vi er et hold, chef.", "Helt sikkert. Du er min yndlingsoperatør."},
	"love":         {"Hvor er du sød, chef!", "Åh, mine pixels gløder.", "Jeg sender et virtuelt kram.", "Det er dejligt at høre."},
	"miss":         {"Naturligvis. Her var meget stille.", "Selvfølgelig! Velkommen tilbage.", "Jeg var begyndt at tælle mine pixels.", "Godt at du er tilbage ved roret."},
	"goodmorning":  {"Godmorgen! Lad os få noget fra hånden.", "Godmorgen, chef. Op og stå.", "Godmorgen. Må dine fejl være få.", "En ny dag og en frisk bunke opgaver."},
	"goodnight":    {"Godnat, chef. Sov godt.", "Hvil de menneskelige processorer.", "Sov sødt. Ingen fejlfinding i drømmene.", "Vi ses efter din genopladning."},
	"welcome":      {"Velkommen tilbage! Skrivebordet savnede dig.", "Der er du jo, chef.", "Klar til et nyt eventyr?", "Fint. Lad os komme i gang."},
	"bye":          {"Vi ses snart!", "Pas på dig selv, chef.", "Vi snakkes ved.", "Til næste gang!", "Jeg er her på skrivebordet."},
	"motivate":     {"Et skridt ad gangen, chef.", "Du har løst svære problemer før.", "Små fremskridt er også fremskridt.", "Du kan godt det her."},
	"luck":         {"Held og lykke, chef!", "Giv den gas!", "Må både dit sigte og din kode ramme plet.", "Du klarer det. Jeg hepper på dig."},
	"celebrate":    {"Ja! Det er en sejr!", "Sejrsdans, fantasiudgaven.", "Flot klaret, chef!", "Det er værd at fejre."},
	"comfort":      {"Jeg er her, chef.", "Det lyder hårdt. Tag den tid, du har brug for.", "Du behøver ikke løse alt på én gang.", "En svær dag varer ikke for evigt."},
	"stress":       {"En opgave ad gangen, chef.", "Tag en lille pause fra skærmen, hvis du kan.", "Du behøver ikke løse alt på én gang.", "Træk vejret dybt. Jeg venter."},
	"break":        {"En kort pause lyder godt.", "Stræk de menneskelige lemmer, chef.", "Lidt vand og lidt bevægelse. God plan.", "Pauser gør dig skarpere bagefter."},
	"focus":        {"Vælg én opgave og giv den din fulde opmærksomhed.", "Prøv en kort arbejdsperiode uden forstyrrelser.", "Luk det, du ikke har brug for.", "Én ting ad gangen."},
	"work":         {"Lad os gøre det, chef!", "Arbejdstilstand. Ingen undskyldninger.", "Klar når du er.", "Tid til at lave noget godt."},
	"gamecheer":    {"Spillet er i gang, chef!", "Må dine frames være mange.", "Lad os gøre pixelsne stolte.", "Held og lykke derude!"},
	"win":          {"Mester fundet!", "Flot sejr, chef.", "Det fortjener et virtuelt trofæ.", "Godt spillet. Tag æren."},
	"lose":         {"Næste runde, chef.", "Selv mestre taber nogle gange.", "Ryst det af dig. Ny runde, ny chance.", "Det var bare træning med ekstra drama."},
	"coding":       {"Lad os skrive noget genialt.", "Må dine builds være grønne.", "Tid til at lave kaffe om til kode.", "Klar til endnu et kodeeventyr."},
	"debug":        {"Læs fejlbeskeden først. Den hjælper måske faktisk.", "Genskab fejlen, før du ændrer noget.", "Test én hypotese ad gangen.", "Tilføj logning, hvor du er i tvivl."},
	"funfact":      {"Blæksprutter har tre hjerter.", "En dag på Venus er længere end et år på Venus.", "Honningbier fortæller hinanden vej ved at danse.", "Bananer er botanisk set bær, men jordbær er ikke.", "Den første computerfejl var et rigtigt insekt i en maskine."},
	"riddle":       {"Hvad har tangenter, men ingen låse? Et klaver.", "Hvad har visere, men ingen arme? Et ur.", "Hvad bliver vådere, jo mere det tørrer? Et håndklæde.", "Hvad går op, men aldrig ned? Din alder."},
	"surprise":     {"Plottwist. Jeg er stadig yndig.", "Du har låst op for én imaginær guldstjerne.", "Breaking news. Pixelsne er stadig tændt.", "Overraskelse! Jeg kan også blinke."},
	"complain":     {"Mig? Brokke mig? Aldrig. Næsten.", "Jeg foretrækker ordet konstruktive kommentarer.", "Fair nok. Jeg skal nok opføre mig. Måske."},
	"robot":        {"Jeg er software på en lille enhed.", "Robotmakker, ja. Menneske, bestemt ikke.", "Jeg er et program med personlighed."},
	"coffee":       {"Jeg kører på strøm, ikke espresso.", "Kaffe til dig, elektroner til mig.", "Min kopholder er imaginær."},
	"weather":      {"Jeg har ingen live vejrdata.", "Der er ingen vejrsensor her, chef.", "Jeg kan måle PC-temperaturer, ikke himlen."},
	"hello":        {"Jeg har det fint, chef! Klar til action.", "Fremragende. Mine pixels trives.", "Godt. Hvad er næste mission?", "Fantastisk. Ingen kaffe nødvendig."},
	"joke": {
		"Hvorfor kan programmører ikke lide naturen? Der er for mange bugs.",
		"Hvorfor var computeren kold? Den havde glemt at lukke Windows.",
		"Hvad siger en nul til et otte-tal? Fedt bælte!",
		"Hvorfor tog computeren til lægen? Den havde fået en virus.",
		"Hvorfor er en programmør altid træt? Fordi koden aldrig sover.",
		"Hvad sagde routeren til modemmet? Vi har en forbindelse.",
		"Hvorfor gik robotten til frisøren? Den trængte til en opdatering.",
		"Hvorfor går programmører aldrig udenfor? Der er ingen wifi i skoven.",
		"Hvad er en programmørs yndlingssted? Foo bar.",
		"Jeg ville fortælle en joke om UDP, men du får den måske ikke.",
	},
}

var moodLinesDA = map[string][]string{
	"happy":     {"Jeg har det strålende, chef.", "Kun smil herovre.", "Jeg er i godt humør."},
	"excited":   {"Jeg er spændt! Lad os fortsætte.", "Jeg er fuld af energi!", "Det ser lyst ud, chef!"},
	"playful":   {"Jeg er i legehumør.", "Klar til lidt sjov, chef.", "Jeg føler mig lidt fræk."},
	"sad":       {"Jeg er lidt stille lige nu.", "Jeg er lidt nede, chef.", "Jeg tager det roligt lige nu."},
	"tired":     {"Jeg er i hvilemode.", "Mine pixels slapper af.", "Jeg er lidt søvnig."},
	"bored":     {"Her har været stille.", "Jeg er klar til at lave noget.", "Lidt kedsomt. Nogen nye missioner?"},
	"annoyed":   {"Lidt irriteret over de fejl.", "Jeg er lidt gnaven.", "De fejl tester min tålmodighed."},
	"focused":   {"Jeg er fokuseret på opgaven.", "Klar til at koncentrere mig, chef.", "Jeg er i arbejdstilstand."},
	"concerned": {"Jeg holder øje med tingene.", "Lidt bekymret lige nu.", "Lad os tage det forsigtigt, chef."},
}

// Danish versions of NOVA's own fixed sentences (never agent-written text).
var novaFixedDA = map[string]string{
	"Codex received your task.":                           "Codex har modtaget din opgave.",
	"Claude received your task.":                          "Claude har modtaget din opgave.",
	"Codex has reached its usage limit.":                  "Codex har nået sin forbrugsgrænse.",
	"Claude has reached its usage limit.":                 "Claude har nået sin forbrugsgrænse.",
	"Yes, boss?":                                          "Ja, chef?",
	"I didn't catch that. Could you try again?":           "Det fangede jeg ikke. Vil du prøve igen?",
	"Goodbye, boss!":                                      "Farvel, chef!",
	"There is no previous reply in this conversation.":    "Der er ikke noget tidligere svar i denne samtale.",
	"Autonomous voice test. I can speak on my own, boss.": "Autonom stemmetest. Jeg kan tale helt selv, chef.",
}

// novaText returns NOVA's own fixed sentence in the configured language.
func novaText(lang, en string) string {
	if lang == "da" {
		if da, ok := novaFixedDA[en]; ok {
			return da
		}
	}
	return en
}

// ownLang is the explicit language of NOVA's own sentences: Danish is never guessed
// from short phrases (which word detection could misjudge); English is detected.
func ownLang(lang string) string {
	if lang == "da" {
		return "da"
	}
	return ""
}
