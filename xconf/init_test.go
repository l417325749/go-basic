package xconf

import "testing"

func TestStoreYAMLReplacesMap(t *testing.T) {
	var store Store
	if err := store.storeYAML("demo", "a: 1\nb: 2\n"); err != nil {
		t.Fatal(err)
	}
	if err := store.storeYAML("demo", "b: 3\n"); err != nil {
		t.Fatal(err)
	}
	got, ok := store.Get("demo").(map[string]any)
	if !ok {
		t.Fatalf("type %T", store.Get("demo"))
	}
	if _, stale := got["a"]; stale {
		t.Fatalf("旧字段还在: %#v", got)
	}
	if got["b"] == nil {
		t.Fatalf("新字段丢失: %#v", got)
	}
}

func TestGetCopiesNestedConfigAndRetainsValidYAML(t *testing.T) {
	var store Store
	if err := store.storeYAML("demo", "items:\n  - nested: [original]\n"); err != nil {
		t.Fatal(err)
	}
	first := store.Get("demo").(map[string]any)["items"].([]any)
	first[0].(map[string]any)["nested"].([]any)[0] = "changed"
	if err := store.storeYAML("demo", "items: ["); err == nil {
		t.Fatal("invalid YAML accepted")
	}
	second := store.Get("demo").(map[string]any)["items"].([]any)
	if value := second[0].(map[string]any)["nested"].([]any)[0]; value != "original" {
		t.Fatalf("nested value = %v", value)
	}
}
