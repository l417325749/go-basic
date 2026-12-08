package xconf

import "testing"

func TestStoreYAMLReplacesMap(t *testing.T) {
	if err := storeYAML("demo", "a: 1\nb: 2\n"); err != nil {
		t.Fatal(err)
	}
	if err := storeYAML("demo", "b: 3\n"); err != nil {
		t.Fatal(err)
	}
	got, ok := Get("demo").(map[string]any)
	if !ok {
		t.Fatalf("type %T", Get("demo"))
	}
	if _, stale := got["a"]; stale {
		t.Fatalf("旧字段还在: %#v", got)
	}
	if got["b"] == nil {
		t.Fatalf("新字段丢失: %#v", got)
	}
}
