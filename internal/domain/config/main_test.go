package config

import "testing"

func TestParseCLIParams_ParsesIntBoolFloatString(t *testing.T) {
	t.Parallel()

	m, err := ParseCLIParams([]string{"i=10", "b=true", "f=1.5", "s=hello"})
	if err != nil {
		t.Fatalf("ParseCLIParams() err = %v", err)
	}

	if got, ok := m["i"].(int64); !ok || got != 10 {
		t.Errorf("ParseCLIParams()[%q] = %#v (%T), want 10 (int64)", "i", m["i"], m["i"])
	}
	if got, ok := m["b"].(bool); !ok || got != true {
		t.Errorf("ParseCLIParams()[%q] = %#v (%T), want true (bool)", "b", m["b"], m["b"])
	}
	if got, ok := m["f"].(float64); !ok || got != 1.5 {
		t.Errorf("ParseCLIParams()[%q] = %#v (%T), want 1.5 (float64)", "f", m["f"], m["f"])
	}
	if got, ok := m["s"].(string); !ok || got != "hello" {
		t.Errorf("ParseCLIParams()[%q] = %#v (%T), want %q (string)", "s", m["s"], m["s"], "hello")
	}
}

func TestParseCLIParams_InvalidFormat(t *testing.T) {
	t.Parallel()

	if _, err := ParseCLIParams([]string{"nope"}); err == nil {
		t.Errorf("ParseCLIParams(%q) = nil error, want non-nil error", []string{"nope"})
	}
}
