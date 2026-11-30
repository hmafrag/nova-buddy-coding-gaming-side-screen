package main

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

func TestParseUnifiedWindows(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	line := []byte(fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"five_hour":{"utilization":0.234,"resetsAt":%d},"seven_day":{"utilization":0.41,"resetsAt":%d},"seven_day_overage_included":{"utilization":0.9,"resetsAt":%d}}},"session_id":"x"}`, now.Unix()+3600, now.Unix()+86400, now.Unix()+86400))
	u, ok := parseEvent(line, now)
	if !ok || len(u) != 2 || u["five_hour"].Used != 23.4 || u["seven_day"].Used != 41 || u["five_hour"].Reset != now.Unix()+3600 {
		t.Fatalf("%v %+v %+v", ok, u["five_hour"], u["seven_day"])
	}
}
func TestParseMillisAndNullAndInvalid(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	ms := (now.Unix() + 600) * 1000
	u, ok := parseEvent([]byte(fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"unifiedWindows":{"five_hour":{"utilization":1,"resetsAt":%d},"seven_day":null}}}`, ms)), now)
	if !ok || u["five_hour"].Used != 100 || u["five_hour"].Reset != now.Unix()+600 {
		t.Fatalf("%+v", u)
	}
	if v, present := u["seven_day"]; !present || v != nil {
		t.Fatal("null must clear")
	}
	for _, bad := range []string{
		`{"type":"assistant","message":"rate_limit_event"}`,
		`{"type":"rate_limit_event","rate_limit_info":{"unifiedWindows":{"five_hour":{"utilization":0.5,"resetsAt":1}}}}`,
		`{"type":"rate_limit_event","rate_limit_info":{"unifiedWindows":{"five_hour":{"utilization":-3,"resetsAt":1800000600}}}}`,
		`{"type":"rate_limit_event"`,
	} {
		if _, ok := parseEvent([]byte(bad), now); ok {
			t.Fatal("accepted", bad)
		}
	}
}
func TestLegacyTopLevel(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	u, ok := parseEvent([]byte(`{"type":"rate_limit_event","rate_limit_info":{"rateLimitType":"seven_day","utilization":0.5,"resetsAt":1800090000}}`), now)
	if !ok || u["seven_day"].Used != 50 {
		t.Fatalf("%+v", u)
	}
}
func TestMergeKeepsOtherWindowAndDropsExpired(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	prev := &quotaFile{Rate: map[string]*quotaWindow{"seven_day": {41, now.Unix() + 100}, "five_hour": {10, now.Unix() - 1}}}
	q := merge(prev, map[string]*quotaWindow{"five_hour": {20, now.Unix() + 50}}, now)
	if q.Rate["seven_day"].Used != 41 || q.Rate["five_hour"].Used != 20 {
		t.Fatalf("%+v", q.Rate)
	}
	q = merge(&quotaFile{Rate: map[string]*quotaWindow{"five_hour": {10, now.Unix() - 1}}}, nil, now)
	if len(q.Rate) != 0 {
		t.Fatal("expired window kept")
	}
}
func TestLineTapSplitsAndSkipsOverlong(t *testing.T) {
	var got []string
	tap := &lineTap{onLine: func(b []byte) { got = append(got, string(b)) }}
	tap.Write([]byte("ab"))
	tap.Write([]byte("c\nde"))
	tap.Write(bytes.Repeat([]byte("x"), maxLine+10))
	tap.Write([]byte("\nok\n"))
	if len(got) != 2 || got[0] != "abc" || got[1] != "ok" {
		t.Fatalf("%q", got)
	}
}
func TestTeeOutPassesBytesUnchanged(t *testing.T) {
	var out bytes.Buffer
	tee := teeOut{&out, &lineTap{onLine: func([]byte) { panic("boom") }}}
	data := []byte("{\"type\":\"rate_limit_event\"}\npartial")
	if n, e := tee.Write(data); n != len(data) || e != nil || !bytes.Equal(out.Bytes(), data) {
		t.Fatal(n, e)
	}
}
