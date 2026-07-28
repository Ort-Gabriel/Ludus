package bracket

import "testing"

func TestNextPow2(t *testing.T) {
	cases := map[int]int{0: 1, 1: 1, 2: 2, 3: 4, 4: 4, 5: 8, 7: 8, 8: 8, 9: 16, 16: 16, 17: 32, 128: 128}
	for in, want := range cases {
		if got := NextPow2(in); got != want {
			t.Errorf("NextPow2(%d) = %d, esperado %d", in, got, want)
		}
	}
}

func TestRoundsFor(t *testing.T) {
	cases := map[int]int{2: 1, 3: 2, 4: 2, 5: 3, 8: 3, 9: 4, 16: 4, 17: 5, 32: 5, 64: 6, 128: 7}
	for in, want := range cases {
		if got := RoundsFor(in); got != want {
			t.Errorf("RoundsFor(%d) = %d, esperado %d", in, got, want)
		}
	}
}

func TestByesFor(t *testing.T) {
	cases := map[int]int{2: 0, 3: 1, 4: 0, 5: 3, 6: 2, 7: 1, 8: 0, 9: 7, 16: 0}
	for in, want := range cases {
		if got := ByesFor(in); got != want {
			t.Errorf("ByesFor(%d) = %d, esperado %d", in, got, want)
		}
	}
}

func TestRoundLabel(t *testing.T) {
	cases := []struct {
		number, total int
		want          string
	}{
		{1, 1, "Final"},
		{2, 2, "Final"},
		{1, 2, "Semifinal"},
		{1, 3, "Quartas de final"},
		{2, 3, "Semifinal"},
		{3, 3, "Final"},
		{1, 4, "Oitavas de final"},
		{1, 5, "16 avos de final"},
		{1, 6, "32 avos de final"},
		{1, 7, "Rodada 1"},
	}
	for _, c := range cases {
		if got := RoundLabel(c.number, c.total); got != c.want {
			t.Errorf("RoundLabel(%d, %d) = %q, esperado %q", c.number, c.total, got, c.want)
		}
	}
}
