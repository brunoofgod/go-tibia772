package punishment

import "testing"

func TestNextBanishment(t *testing.T) {
	t.Parallel()
	cases := []struct {
		previous        int
		hadFinal, asked bool
		days            int
		final           bool
	}{
		{0, false, false, FirstBanishmentDays, false},
		{1, false, false, FinalWarningDays, true},
		{3, false, false, FinalWarningDays, true},
		{0, false, true, FinalWarningDays, true},
		{1, true, false, Forever, false},
		{1, true, true, Forever, false},
	}
	for _, c := range cases {
		d, f := NextBanishment(c.previous, c.hadFinal, c.asked)
		if d != c.days || f != c.final {
			t.Errorf("%+v: %d %v", c, d, f)
		}
	}
}

func TestUntilAndActive(t *testing.T) {
	t.Parallel()
	now := int64(1000)
	if Until(Forever, now) != 0 || Until(7, now) != now+7*86400 {
		t.Fatal("Until")
	}
	p := Punishment{Until: 0}
	if !p.Active(now) {
		t.Fatal("para sempre")
	}
	p.Until = now + 1
	if !p.Active(now) || p.Active(now+1) {
		t.Fatal("prazo")
	}
	if DaysByte(Forever) != 0xff || DaysByte(7) != 7 || DaysByte(300) != 0xff {
		t.Fatal("DaysByte")
	}
}
