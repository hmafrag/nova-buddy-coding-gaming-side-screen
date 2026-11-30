package main

import "testing"

func TestSmartIntents(t *testing.T) {
	for _, x := range []struct {
		s     string
		armed bool
		want  string
	}{
		{"hey nova can you tell me what the graphics card temperature is right now", false, "gpu"},
		{"the g p u", true, "gpu"}, {"how hot is my cpu at the moment", true, "cpu"},
		{"me a joke please", true, "joke"}, {"something funny please", true, "joke"},
		{"how much code x do i have remaining today", true, "codex"},
		{"tell me the frames per second right now", true, "fps"},
		{"what is my ram doing", true, "ram"}, {"cpu and gpu temp", true, "report"},
		{"hey no va joke", false, "joke"}, {"gpu", false, ""},
		{"do not tell a joke", true, ""}, {"delete cpu files", true, ""},
		{"cpu and codex", true, ""}, {"the computer is quiet", true, ""},
		{"please wake up now", true, "wake"}, {"can you cheer me up", true, "joke"}, {"what is my g p you temperature", true, "gpu"}, {"cpu and gpu temperatures", true, "report"},
	} {
		if got, _ := commandIntent(x.s, x.armed); got != x.want {
			t.Errorf("%q got %q want %q", x.s, got, x.want)
		}
	}
}
