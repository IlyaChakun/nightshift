package chatapi

import "testing"

func TestEscapeNeutralisesMarkup(t *testing.T) {
	if got := Escape("<!channel> a&b <u|x>"); got != "&lt;!channel&gt; a&amp;b &lt;u|x&gt;" {
		t.Fatalf("got %q", got)
	}
}

func TestUnescapeUndoesEscape(t *testing.T) {
	for _, in := range []string{"<!channel> a&b <u|x>", "already &amp; once", "&lt;"} {
		if got := Unescape(Escape(in)); got != in {
			t.Errorf("Unescape(Escape(%q)) = %q", in, got)
		}
	}
}
