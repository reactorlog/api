package textarray

import "testing"

func TestTextArrayValue(t *testing.T) {
	value, err := TextArray{`6 miles WNW of Russellville, AR`, `say "hello"`, `a\b`}.Value()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"6 miles WNW of Russellville, AR","say \"hello\"","a\\b"}`
	if value != want {
		t.Fatalf("value = %s", value)
	}
}
