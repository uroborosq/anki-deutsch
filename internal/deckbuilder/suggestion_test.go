package deckbuilder

import "testing"

func twoChoices() Suggestion {
	return Suggestion{
		Choices: []Choice{
			{Front: "der See", Fields: map[string]string{"Back": "a"}, Preview: "pa"},
			{Front: "die See", Fields: map[string]string{"Back": "b"}, Preview: "pb"},
		},
	}
}

func TestChooseWraps(t *testing.T) {
	tests := []struct {
		i    int
		want int
	}{{1, 1}, {2, 0}, {-1, 1}}

	for _, tt := range tests {
		got := twoChoices().Choose(tt.i)
		c := got.Choices[tt.want]

		if got.Chosen != tt.want || got.Front != c.Front || got.Preview != c.Preview || got.Fields["Back"] != c.Fields["Back"] {
			t.Errorf("Choose(%d) = %+v, want choice %d", tt.i, got, tt.want)
		}
	}
}

func TestChooseSkipped(t *testing.T) {
	s := Suggestion{Skipped: true, Reason: "x"}
	got := s.Choose(3)

	if got.Chosen != 0 || got.Skipped != true || got.Reason != "x" || got.Choices != nil {
		t.Errorf("Choose on skipped changed it: %+v", got)
	}
}

func TestAmbiguous(t *testing.T) {
	if (Suggestion{}).Ambiguous() {
		t.Error("0 choices ambiguous")
	}

	if (Suggestion{Choices: make([]Choice, 1)}).Ambiguous() {
		t.Error("1 choice ambiguous")
	}

	if !(Suggestion{Choices: make([]Choice, 2)}).Ambiguous() {
		t.Error("2 choices not ambiguous")
	}
}
