package search

import (
	"reflect"
	"testing"
)

func ids(hs []Hit) []int64 {
	var out []int64
	for _, h := range hs {
		out = append(out, h.ID)
	}
	return out
}

func TestFuse(t *testing.T) {
	text := []Hit{{ID: 1}, {ID: 2}, {ID: 3}}
	near := []Hit{{ID: 3}, {ID: 4}, {ID: 1}}
	// 1: 1/61 + 1/63; 3: 1/63 + 1/61 (a tie, broken by id); 2: 1/62; 4: 1/62.
	if got, want := ids(Fuse(text, near)), []int64{1, 3, 2, 4}; !reflect.DeepEqual(got, want) {
		t.Fatalf("fused %v, want %v", got, want)
	}
	if got := ids(Fuse(text)); !reflect.DeepEqual(got, []int64{1, 2, 3}) {
		t.Fatalf("one list keeps its order: %v", got)
	}
	if got := Fuse(); len(got) != 0 {
		t.Fatalf("no lists: %v", got)
	}
}

func TestVectorText(t *testing.T) {
	if got := vectorText([]float32{1, 0.5, -2}); got != "[1,0.5,-2]" {
		t.Fatalf("got %q", got)
	}
}

// One reader (K3): an unknown reader or a missing tenant reads nothing, before any query runs.
func TestReadRefusesUnknownReaders(t *testing.T) {
	ix := &Index{}
	if _, err := ix.Read(t.Context(), "admin", "example-solo", "x", nil, 5); err == nil {
		t.Fatal("an unknown reader was served")
	}
	if _, err := ix.Read(t.Context(), ReaderChat, "", "x", nil, 5); err == nil {
		t.Fatal("a read without a tenant was served")
	}
}

// K4: the door reads only the kinds of its fixed list; a kind outside it is refused before any
// query runs, so a client cannot ask for hidden scenarios by name.
func TestTheDoorReadsOnlyItsKinds(t *testing.T) {
	ix := &Index{}
	for _, k := range []string{"hidden_scenarios", "finding", ""} {
		if _, err := ix.Read(t.Context(), ReaderDoor, "example-solo", "x", []string{k}, 5); err == nil {
			t.Fatalf("the door read kind %q", k)
		}
	}
	if got := visible[ReaderDoor]; len(got) != 1 || got[0] != "all" {
		t.Fatalf("the door must read visibility all only, got %v", got)
	}
}
