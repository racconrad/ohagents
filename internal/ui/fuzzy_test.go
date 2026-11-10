package ui

import (
	"reflect"
	"sort"
	"testing"
)

func TestFuzzyMatchPositionsAndSubsequence(t *testing.T) {
	_, pos, ok := fuzzyMatch("pnc", "/panic")
	if !ok || !reflect.DeepEqual(pos, []int{1, 3, 5}) {
		t.Fatalf("pnc in /panic: ok=%v pos=%v", ok, pos)
	}
	if _, _, ok := fuzzyMatch("xyz", "/panic"); ok {
		t.Fatal("non-subsequence matched")
	}
	if _, _, ok := fuzzyMatch("PAN", "/panic"); !ok {
		t.Fatal("matching must ignore case")
	}
	if _, pos, ok := fuzzyMatch("", "anything"); !ok || pos != nil {
		t.Fatal("empty query must match everything")
	}
	if _, pos, _ := fuzzyMatch("é", "Café"); !reflect.DeepEqual(pos, []int{3}) {
		t.Fatalf("positions must be rune indexes, got %v", pos)
	}
}

func TestFuzzyRanksPrefixThenWordBoundaryThenInside(t *testing.T) {
	labels := []string{"/xmodx", "/agent-model", "/model"}
	sort.SliceStable(labels, func(i, j int) bool {
		a, _, _ := fuzzyMatch("mod", labels[i])
		b, _, _ := fuzzyMatch("mod", labels[j])
		return a > b
	})
	if labels[0] != "/model" || labels[1] != "/agent-model" || labels[2] != "/xmodx" {
		t.Fatalf("unexpected ranking: %v", labels)
	}
}

func TestMatchItemChecksEveryWordAndHidesValueWhenAsked(t *testing.T) {
	item := pickItem{label: "#3 sentinel", detail: "Error: build failed due to syntax error", value: "secret body"}
	if _, _, _, ok := matchItem("sentinel syntax", item, true); !ok {
		t.Fatal("words in label and description must both match")
	}
	if _, _, _, ok := matchItem("sentinel nowhere", item, true); ok {
		t.Fatal("a word that matches nothing must reject the item")
	}
	if _, _, _, ok := matchItem("secret", item, true); !ok {
		t.Fatal("value should match when allowed")
	}
	if _, _, _, ok := matchItem("secret", item, false); ok {
		t.Fatal("value must not match when hidden")
	}
	_, label, detail, _ := matchItem("sent syntax", item, true)
	if len(label) != 4 || len(detail) != 6 {
		t.Fatalf("emphasis positions: label=%v detail=%v", label, detail)
	}
}

func TestFilteringStaysFastWithHundredsOfItems(t *testing.T) {
	p := &picker{}
	for i := range 600 {
		p.items = append(p.items, pickItem{label: "/command-" + string(rune('a'+i%26)) + "-number", detail: "does something useful for the user", group: "G"})
	}
	p.filter = "cmnum"
	if len(p.matches()) == 0 {
		t.Fatal("expected matches")
	}
	if allocs := testing.AllocsPerRun(1, func() { p.matches() }); allocs > 200000 {
		t.Fatalf("too many allocations: %v", allocs)
	}
}
