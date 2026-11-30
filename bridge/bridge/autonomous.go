package main

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
)

// Only the USB worker owns this scheduler. It has no timers, I/O or PC control.
// Time-based conditions are derived from fresh observations, never inferred game outcomes.
type autonomousSample struct {
	mode, game     string
	idle           time.Duration
	idleKnown      bool
	fps            int
	warning, sleep bool
}
type autonomousEngine struct {
	mode, game                                            string
	since, lastSample, highSince, quietSince, returnedAt  time.Time
	last, lastAttempt                                     time.Time
	per                                                   map[string]time.Time
	idleSpoken, returned, started, longSpoken, highSpoken bool
	completion                                            time.Time
	asleep                                                bool
	replies                                               replySelector
	// v0.9.6 gaming performance reactions (measured values only).
	lang              string // voice language for NOVA's own comments ("en"/"da")
	fpsAvg            float64
	dropAt            time.Time
	dropFrom, dropFPS int
}

func newAutonomous() *autonomousEngine { return &autonomousEngine{per: map[string]time.Time{}} }
func (a *autonomousEngine) event(now time.Time, source, state string) {
	if source == "local" {
		if state == "sleep" {
			a.asleep = true
		}
		if state == "wake" || state == "idle" {
			a.asleep = false
		}
		return
	}
	if source == "codex" || source == "claude" {
		switch state {
		case "success":
			a.completion = now
		case "error", "warning", "thinking", "coding", "running", "testing":
			a.completion = time.Time{}
		}
	}
}
func (a *autonomousEngine) observe(now time.Time, s autonomousSample) {
	gap := !a.lastSample.IsZero() && now.Sub(a.lastSample) > 25*time.Second
	changed := a.mode != s.mode || a.game != s.game || gap || a.since.IsZero()
	if changed {
		a.mode, a.game, a.since = s.mode, s.game, now
		a.started = false
		a.longSpoken = false
		a.highSpoken = false
		a.highSince = time.Time{}
		a.quietSince = time.Time{}
		a.idleSpoken = false
		a.returned = false
		a.fpsAvg, a.dropAt = 0, time.Time{}
	}
	a.lastSample = now
	if s.mode == "gaming" && s.fps > 0 {
		switch {
		case a.fpsAvg == 0:
			a.fpsAvg = float64(s.fps)
		case a.fpsAvg >= 60 && float64(s.fps) <= a.fpsAvg*0.65:
			if a.dropAt.IsZero() || now.Sub(a.dropAt) > 12*time.Second {
				a.dropAt, a.dropFrom, a.dropFPS = now, int(a.fpsAvg+0.5), s.fps
			}
			a.fpsAvg = a.fpsAvg*0.9 + float64(s.fps)*0.1 // a lasting drop becomes the new normal slowly
		default:
			a.fpsAvg = a.fpsAvg*0.8 + float64(s.fps)*0.2
		}
	}
	if s.mode == "gaming" && s.fps >= 120 {
		if a.highSince.IsZero() {
			a.highSince = now
		}
	} else {
		a.highSince = time.Time{}
	}
	if s.mode == "desktop" && s.idleKnown && s.idle >= 2*time.Minute && !s.sleep {
		if a.quietSince.IsZero() {
			a.quietSince = now
		}
		if !a.idleSpoken {
			a.returned = false
		}
	} else if !a.quietSince.IsZero() && s.idleKnown && s.idle < 30*time.Second {
		a.returned = true
		a.returnedAt = now
		a.quietSince = time.Time{}
		a.idleSpoken = false
	}
	// Sleep may have started before the first sample; resume only on actual input.
	if s.mode == "desktop" && s.idleKnown && s.idle >= 2*time.Minute && a.quietSince.IsZero() {
		a.quietSince = now
	}
}
func spontaneousInterval(c personalityConfig) time.Duration {
	// 100/100 = at most one every 90 seconds. Lower either slider to slow it down.
	level := c.Initiative * c.Talk / 100
	return time.Duration(90+(100-level)*5) * time.Second
}
func (a *autonomousEngine) candidate(now time.Time, s autonomousSample, c personalityConfig, v VoiceConfig) string {
	if c.Initiative == 0 || c.Talk == 0 || !v.Enabled || v.Volume == 0 || s.warning || s.sleep || a.asleep || !s.idleKnown {
		return ""
	}
	// A sudden measured frame drop is worth a quicker reaction than routine chatter,
	// but never more often than every 3 minutes or within 30 s of another comment.
	if s.mode == "gaming" && v.SpeakGaming && !a.dropAt.IsZero() && now.Sub(a.dropAt) < 12*time.Second &&
		(a.last.IsZero() || now.Sub(a.last) >= 30*time.Second) && (a.per["fps_drop"].IsZero() || now.Sub(a.per["fps_drop"]) >= 3*time.Minute) &&
		rand.Intn(100) < c.Talk {
		return "fps_drop"
	}
	if now.Sub(a.since) < 25*time.Second || (!a.last.IsZero() && now.Sub(a.last) < spontaneousInterval(c)) || (!a.lastAttempt.IsZero() && now.Sub(a.lastAttempt) < 15*time.Second) {
		return ""
	}
	if !a.completion.IsZero() && now.Sub(a.completion) > 3*time.Minute {
		a.completion = time.Time{}
	}
	ready := func(key string) bool { return a.per[key].IsZero() || now.Sub(a.per[key]) >= 10*time.Minute }
	if v.SpeakAI && !a.completion.IsZero() && now.Sub(a.completion) >= 35*time.Second && (s.mode == "desktop" || s.mode == "coding-idle") && s.idle < 2*time.Minute && ready("coding_done") {
		return "coding_done"
	}
	switch s.mode {
	case "gaming":
		if !v.SpeakGaming || s.idle >= 2*time.Minute {
			return ""
		}
		if !a.started && now.Sub(a.since) <= 2*time.Minute && ready("gaming_start") {
			return "gaming_start"
		}
		if !a.longSpoken && now.Sub(a.since) >= 45*time.Minute && ready("gaming_long") {
			return "gaming_long"
		}
		if !a.highSpoken && !a.highSince.IsZero() && now.Sub(a.highSince) >= 25*time.Second && ready("fps_high") {
			return "fps_high"
		}
		if now.Sub(a.since) >= 5*time.Minute && ready("gaming_ongoing") {
			return "gaming_ongoing"
		}
	case "coding":
		if !v.SpeakAI || s.idle >= 2*time.Minute {
			return ""
		}
		if !a.started && now.Sub(a.since) <= 2*time.Minute && ready("coding_start") {
			return "coding_start"
		}
		if !a.longSpoken && now.Sub(a.since) >= 5*time.Minute && ready("coding_long") {
			return "coding_long"
		}
		if now.Sub(a.since) >= 2*time.Minute && ready("coding_ongoing") {
			return "coding_ongoing"
		}
	case "coding-idle":
		if !v.SpeakAI || s.idle >= 2*time.Minute {
			return ""
		}
		if !a.started && ready("coding_ready") {
			return "coding_ready"
		}
		if now.Sub(a.since) >= 5*time.Minute && ready("coding_ready") {
			return "coding_ready"
		}
	case "desktop":
		if a.returned && now.Sub(a.returnedAt) < 2*time.Minute && s.idle < 30*time.Second && ready("return") {
			return "return"
		}
		if s.idle >= 2*time.Minute {
			if !a.idleSpoken && ready("quiet") {
				return "quiet"
			}
			return ""
		}
		if now.Sub(a.since) >= a.desktopDelay() && ready("desktop") {
			return "desktop"
		}
	}
	return ""
}
func (a *autonomousEngine) desktopDelay() time.Duration {
	if a.per["desktop"].IsZero() {
		return 45 * time.Second
	}
	return 5 * time.Minute
}

// Explain the scheduler's admission state without changing the state machine.
func (a *autonomousEngine) sampleBlock(s autonomousSample, c personalityConfig, v VoiceConfig) string {
	switch {
	case c.Talk == 0 || c.Initiative == 0:
		return "Talkativeness or spontaneous comments is 0%"
	case !v.Enabled || v.Volume == 0:
		return "Voice disabled or volume 0"
	case s.warning:
		return "Hardware warning has priority"
	case s.sleep || a.asleep:
		return "Sleep mode"
	case !s.idleKnown:
		return "Windows input-idle measurement unavailable"
	case s.mode == "gaming" && !v.SpeakGaming:
		return "Gaming speech disabled"
	case (s.mode == "coding" || s.mode == "coding-idle") && !v.SpeakAI:
		return "AI speech disabled"
	case s.mode == "other-ai":
		return "Other AI activity has priority"
	}
	return ""
}
func (a *autonomousEngine) waitingReason(now time.Time, s autonomousSample) string {
	if !a.lastAttempt.IsZero() && now.Sub(a.lastAttempt) < 15*time.Second {
		return "Retry cooldown"
	}
	if !a.since.IsZero() && s.mode == "desktop" && a.per["desktop"].IsZero() && s.idle < 2*time.Minute && now.Sub(a.since) < a.desktopDelay() {
		return fmt.Sprintf("First desktop comment eligible in %ds (if no higher priority activity)", int((a.desktopDelay()-now.Sub(a.since)).Seconds())+1)
	}
	return fmt.Sprintf("Waiting for eligible %s event or cooldown (mode age %ds, input idle %ds)", s.mode, int(now.Sub(a.since).Seconds()), int(s.idle.Seconds()))
}
func (a *autonomousEngine) commit(now time.Time, key string) {
	a.last = now
	a.per[key] = now
	switch key {
	case "gaming_start", "coding_start", "coding_ready":
		a.started = true
	case "gaming_long", "coding_long":
		a.longSpoken = true
	case "fps_high":
		a.highSpoken = true
	case "fps_drop":
		a.dropAt = time.Time{}
	case "quiet":
		a.idleSpoken = true
	case "return":
		a.returned = false
	case "coding_done":
		a.completion = time.Time{}
	}
}

// Content is kept short for the display's eight-second dynamic speech clip.
// No new factual assertions, outcomes, errors, or hardware readings are invented;
// numbers come only from fresh measurements (see autonomousTemplates).
//
// v0.9.6 personalities:
//
//	Coding  - intelligent, curious, focused, sarcastic, supportive.
//	Gaming  - energetic, competitive, humorous, performance-aware.
var autonomousLines = map[string][]string{
	"gaming_start": {"Finally, time for pixels instead of semicolons.", "Game mode. Let us keep those frames moving.", "Game time. May your reflexes be sharp.", "Gaming mode is looking good.", "Ready for some virtual adventures.", "Let's see what this session brings.", "Your mission awaits, boss.", "Pixels at the ready.", "I will keep an eye on the system.", "The game is on.", "Time to put those controls to work.", "Enjoy the action, boss.",
		"Game on! I will watch the hardware, you watch your back.", "Warming up the frame counter. Try to impress me.", "The code can wait. Victory cannot.", "Lobby loaded. My circuits are ready to cheer.", "Show them who owns this graphics card.", "New session. New chances to be legendary."},
	"gaming_ongoing": {"How is the gaming going?", "Still in the game. Nice.", "The pixels are busy today.", "Enjoy the challenge.", "I am here if you need a status report.", "Stay sharp out there.", "Every session is a new adventure.", "Your robot sidekick is on standby.", "Keep your focus on the game.", "No button mashing advice from me.",
		"Still going strong. Your graphics card salutes you.", "I would help, but I have no thumbs.", "Focus mode engaged. I will keep quiet. Mostly.", "Competitive spirit detected. Carry on, champion.", "Your hardware is working hard. So are you, I hope.", "Remember, the respawn timer is not a coffee break."},
	"gaming_long": {"Long gaming session. Stretch when you can.", "Even champions deserve a short break.", "A little water might be nice.", "Give your eyes a rest when convenient.", "Remember to relax your shoulders.", "A checkpoint is a good time to stretch.", "Your next break can wait for a safe moment.", "Take a breather between rounds.", "A short pause can feel good.", "Your robot approves of comfortable gaming."},
	"fps_high": {"The frame rate is looking smooth.", "Those frames are moving nicely.", "Smooth frames detected.", "The frame rate has been high for a while.", "The pixels are keeping up.", "A nice run of smooth frames.", "Frame rate looks healthy right now.", "That is some fluid gaming.", "The frame counter is looking good.", "Plenty of frames at the moment.",
		"Butter smooth frames. Your graphics card is showing off.", "High frame rate. No excuses left, champion.", "Frames this smooth deserve a winning streak."},
	"coding_ready": {"Coding mode ready. I am on standby.", "Ready for your next development task.", "The compiler can wait, boss.", "Your coding sidekick is ready.",
		"Editor open. What are we building today?", "I am curious what this session will bring.", "VS Code is open. My curiosity is too.", "Ready when you are. The bugs are not."},
	"coding_start": {"The code has my attention, boss.", "Time to negotiate with the compiler.", "Coding mode. Let the logic begin.", "A coding task is active.", "Time for a little digital craftsmanship.", "Your coding agent has work to do.", "Ready to watch the code take shape.", "Let's keep the workflow moving.", "Your coding sidekick is here.", "May the tests be friendly.", "The development session is underway.", "I will leave the typing to you.",
		"An agent is working. I will pretend I understood the plan.", "Interesting. Let's see where this task goes.", "The agent is thinking. I am mostly blinking."},
	"coding_ongoing": {"Ah, the eternal battle with syntax.", "May your tests be less dramatic than your code.", "Coding is still underway.", "Quiet focus mode suits us.", "One step at a time, boss.", "Your assistant is on standby.", "I hope the logic behaves.", "May the compiler be kind.", "Your little robot is on standby.", "Keep going at your own pace.", "The task is still active.", "A little patience goes a long way.",
		"Somewhere a semicolon is plotting against us.", "I wonder which bug will introduce itself first.", "Steady progress. I approve, quietly.", "Works on my machine is not a test strategy, boss."},
	"coding_long": {"This coding task has been active for a while.", "A longer task today. Take your time.", "Some code takes a little patience.", "A stretch might be nice between tasks.", "The development session is keeping us busy.", "Remember, small steps still count.", "I am still here for status checks.", "No need to rush the logic.", "Long task detected. Keep comfortable.", "Your little sidekick is standing by.",
		"Big task. Good thing we are both patient. Well, one of us."},
	"coding_done": {"Nice to have that task behind us.", "A little progress worth celebrating.", "One task off the list.", "That is a pleasant milestone.", "Good time to review the result.", "Your next mission can wait a moment.", "A small victory for the workflow.", "Take a moment to enjoy the progress.", "The task is complete. Nicely done.", "Onward whenever you are ready.",
		"Done. Now the fun part, reading the diff.", "Task finished. I take no credit. Some credit."},
	"quiet":   {"It has been quiet around here.", "Your robot is standing by.", "A quiet moment for the pixels.", "No rush, boss.", "I will be here if you need me.", "A little peace in the digital world.", "The desktop is taking it easy.", "All quiet at my little station.", "I have some time to spare.", "Standing by for your next command."},
	"return":  {"Welcome back, boss.", "Ready whenever you are.", "Activity is back on the menu.", "Nice to have you back.", "Your sidekick is still here.", "Back to business at your own pace.", "The desktop has company again.", "Hello again from your little robot.", "Ready for the next mission.", "Let's pick up wherever you like."},
	"desktop": {"Your robot is here if you need a hand.", "I am keeping things company.", "A little progress is still progress.", "Ready for a hardware report anytime.", "Hope your work is going smoothly.", "I am in standby mode, boss.", "Another moment in the digital workshop.", "Your desktop has a tiny sidekick.", "Remember to keep comfortable.", "You set the pace, I will be here."},
}

// Templates filled only with fresh measured values: %[1]d previous average FPS, %[2]d current FPS.
var autonomousTemplates = map[string][]string{
	"fps_drop": {"Frame drop! From %[1]d to %[2]d FPS. Who pulled the plug?", "Whoa, %[1]d down to %[2]d frames. Stay focused.", "Ouch. %[2]d FPS now, it was %[1]d. Hang in there.", "The frames just dived from %[1]d to %[2]d. Not my fault.", "%[2]d FPS, down from %[1]d. The graphics card needs a pep talk."},
}

var autonomousPrefixes = map[string][]string{
	"neutral": {"", "Hey, boss. ", "Quick thought. "},
	"humor":   {"Tiny robot reporting. ", "Pixel dispatch. ", "Robot bulletin. "},
	"sarcasm": {"In shocking news. ", "Very official robot report. ", "A completely vital announcement. "},
	"energy":  {"Let's go! ", "Oh yes! ", "Nice! "},
	"gentle":  {"", "Just a thought. ", "Whenever you like. "},
	// Mode personalities.
	"coding": {"Curious observation. ", "Developer note. ", "Fun fact. "},
	"gaming": {"Game time! ", "Player one! ", "Arena update. ", "Boom! "},
}

func autoModeOf(key string) string {
	switch {
	case strings.HasPrefix(key, "gaming_") || strings.HasPrefix(key, "fps_"):
		return "gaming"
	case strings.HasPrefix(key, "coding_"):
		return "coding"
	}
	return ""
}
func autoPrefixBank(c personalityConfig, mood, key string) []string {
	if mood == "sad" || mood == "concerned" || mood == "tired" || key == "gaming_long" || key == "quiet" {
		return autonomousPrefixes["gentle"]
	}
	p := append([]string{}, autonomousPrefixes["neutral"]...)
	if rand.Intn(100) < c.Humor {
		p = append(p, autonomousPrefixes["humor"]...)
	}
	if rand.Intn(100) < c.Sarcasm && (key == "desktop" || key == "gaming_start" || key == "gaming_ongoing" || key == "fps_high" || key == "coding_start" || key == "coding_ongoing" || key == "coding_ready") {
		p = append(p, autonomousPrefixes["sarcasm"]...)
	}
	switch autoModeOf(key) {
	case "coding":
		// Curiosity scales with talkativeness; coding stays focused rather than loud.
		if rand.Intn(100) < c.Talk {
			p = append(p, autonomousPrefixes["coding"]...)
		}
	case "gaming":
		if rand.Intn(100) < c.Energy {
			p = append(p, autonomousPrefixes["gaming"]...)
		}
	}
	if rand.Intn(100) < c.Energy && (mood == "happy" || mood == "excited" || mood == "playful") && autoModeOf(key) != "coding" {
		p = append(p, autonomousPrefixes["energy"]...)
	}
	return p
}
func (a *autonomousEngine) phrase(c personalityConfig, mood, key string) string {
	var base string
	templates, lines := autonomousTemplates, autonomousLines
	if a.lang == "da" {
		templates, lines = autonomousTemplatesDA, autonomousLinesDA
	}
	if t, ok := templates[key]; ok {
		if a.dropFrom <= 0 || a.dropFPS < 0 {
			return ""
		}
		base = fmt.Sprintf(a.replies.pick("auto:"+a.lang+key, t), a.dropFrom, a.dropFPS)
		return base // numbers already carry the reaction; no prefix
	}
	if a.lang == "da" {
		// Danish lines carry their own personality; English prefixes would mix languages.
		return a.replies.pick("auto:da"+key, lines[key])
	}
	base = a.replies.pick("auto:"+key, lines[key])
	if base == "" {
		return ""
	}
	p := autoPrefixBank(c, mood, key)
	text := p[rand.Intn(len(p))] + base
	if len(strings.Fields(text)) > 17 {
		return base
	}
	if _, e := validateSpeech(text); e != nil {
		return base
	}
	return text
}

// Only actual priority activity reserves the speech channel. Routine visual
// events must not extend the voice cooldown or starve autonomous observations.
func autonomousEventPause(source, state string, speech utterance) time.Duration {
	if state == "warning" || state == "error" || speech.text != "" {
		return 35 * time.Second
	}
	if source == "local" {
		switch state {
		case "speaking", "listening", "sleep", "offline":
			return 20 * time.Second
		}
	}
	return 0
}

func autonomousReactionPause(state string, speech utterance) time.Duration {
	if state == "warning" || speech.text != "" {
		return 25 * time.Second
	}
	if state == "sleep" {
		return 20 * time.Second
	}
	return 0
}

// Pure admission policy shared by runtime and tests. Existing normal voice jobs
// have priority; spontaneous speech must never join the normal voice queue.
type autonomousGate struct {
	enabled, muted, ready, blocked      bool
	volume, pending                     int
	listenUntil, deferUntil, guardUntil time.Time
}

func (g autonomousGate) allows(now time.Time) bool {
	return g.reason(now) == ""
}
func (g autonomousGate) reason(now time.Time) string {
	switch {
	case !g.enabled:
		return "Voice disabled"
	case g.muted:
		return "Muted"
	case !g.ready:
		return "Dynamic display voice not ready"
	case g.volume <= 0:
		return "Volume is 0"
	case g.pending > 0:
		return "Normal voice queue has priority"
	case g.blocked:
		return "Microphone opening, listen-once or active conversation"
	case now.Before(g.listenUntil):
		return "Microphone speech activity detected"
	case now.Before(g.deferUntil):
		return "Priority event / warning cooldown"
	case now.Before(g.guardUntil):
		return "Waiting after voice playback"
	}
	return ""
}
