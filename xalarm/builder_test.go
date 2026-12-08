package xalarm

import "testing"

func TestResolveAlarmEnabled(t *testing.T) {
	raw := map[string]any{
		"default": map[string]any{
			"enabled": true,
			"token":   "tok",
			"type":    "feishu",
			"secret":  "sec",
		},
	}
	cfg, ok, err := resolveAlarm(raw, "default")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || cfg.Token != "tok" || cfg.Type != "feishu" {
		t.Fatalf("cfg=%+v ok=%v", cfg, ok)
	}
}

func TestResolveAlarmDisabledAndMissing(t *testing.T) {
	raw := map[string]any{
		"default": map[string]any{"enabled": false, "type": "ding"},
	}
	if _, ok, err := resolveAlarm(raw, "default"); err != nil || ok {
		t.Fatalf("disabled should not send, ok=%v err=%v", ok, err)
	}
	if _, ok, err := resolveAlarm(raw, "other"); err != nil || ok {
		t.Fatalf("missing group should not send, ok=%v err=%v", ok, err)
	}
	if _, ok, err := resolveAlarm(nil, "default"); err != nil || ok {
		t.Fatalf("nil config should not send, ok=%v err=%v", ok, err)
	}
}

func TestDingColor(t *testing.T) {
	if dingColor("red") != "FF0000" || dingColor("green") != "00C853" || dingColor("#336699") != "336699" {
		t.Fatalf("red=%s green=%s hex=%s", dingColor("red"), dingColor("green"), dingColor("#336699"))
	}
}
