package provider

import "testing"

func TestParseCodexModelsSkipsHiddenAndKeepsEfforts(t *testing.T) {
	data := []byte(`{"models":[
		{"slug":"gpt-a","display_name":"A","default_reasoning_level":"low","visibility":"list","supported_reasoning_levels":[{"effort":"low"},{"effort":"high"}]},
		{"slug":"gpt-hidden","visibility":"hide","supported_reasoning_levels":[{"effort":"low"}]}]}`)
	models, err := parseCodexModels(data)
	if err != nil || len(models) != 1 || models[0].ID != "gpt-a" || models[0].DefaultEffort != "low" || len(models[0].Efforts) != 2 {
		t.Fatalf("unexpected models: %+v %v", models, err)
	}
}

func TestParseAgyModelsIgnoresProgressLine(t *testing.T) {
	models := parseAgyModels([]byte("Fetching available models...\ngemini-x-high\tGemini X (High)\nclaude-y\tClaude Y\n"))
	if len(models) != 2 || models[0].ID != "gemini-x-high" || models[1].Name != "Claude Y" {
		t.Fatalf("unexpected models: %+v", models)
	}
}
