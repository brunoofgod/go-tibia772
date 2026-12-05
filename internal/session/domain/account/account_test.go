package account

import "testing"

func TestPremium(t *testing.T) {
	t.Parallel()
	var a Account
	now := int64(1_000_000)
	if a.Premium(now) || a.PremiumDays(now) != 0 {
		t.Fatal("sem premium")
	}
	a.AddPremium(3, now)
	if !a.Premium(now) || a.PremiumDays(now) != 3 || a.PremiumDays(now+1) != 3 || a.PremiumDays(now+86400+1) != 2 {
		t.Fatalf("premium %d", a.PremiumDays(now))
	}
	a.AddPremium(2, now+10) // soma ao fim do atual
	if a.PremiumDays(now) != 5 {
		t.Fatalf("somado %d", a.PremiumDays(now))
	}
	if a.Premium(a.PremiumUntil) {
		t.Fatal("acabou")
	}
	a.PremiumUntil = now + 1e10
	if a.PremiumDays(now) != 0xfffe {
		t.Fatalf("teto %d", a.PremiumDays(now))
	}
}

func TestLoginBlock(t *testing.T) {
	t.Parallel()
	var a Account
	now := int64(500)
	for i := 0; i < MaxFailedLogins-1; i++ {
		a.LoginFailed(now)
		if a.Blocked(now) {
			t.Fatalf("bloqueou na %d", i+1)
		}
	}
	a.LoginSucceeded()
	if a.FailedLogins != 0 {
		t.Fatal("não zerou")
	}
	for i := 0; i < MaxFailedLogins; i++ {
		a.LoginFailed(now)
	}
	if !a.Blocked(now) || !a.Blocked(now+AccountBlockTime-1) || a.Blocked(now+AccountBlockTime) || a.FailedLogins != 0 {
		t.Fatalf("bloqueio %+v", a)
	}
	if IPBlocked(MaxIPFailures-1) || !IPBlocked(MaxIPFailures) {
		t.Fatal("IP")
	}
	if !HasRight([]string{"A", "PREMIUM_ACCOUNT"}, "PREMIUM_ACCOUNT") || HasRight(nil, "A") {
		t.Fatal("direitos")
	}
}

func TestValidName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]error{
		"Guide Synth": nil, "Ab": nil, "A": ErrNameLength, "Abcdefghijklmnopqrstuvwxyzabc": nil,
		"Abcdefghijklmnopqrstuvwxyzabcd": ErrNameLength, "guide": ErrNameCase, "Guide synth": ErrNameCase,
		"Guide  Synth": ErrNameChars, " Guide": ErrNameChars, "Guide ": ErrNameChars, "Gu1de": ErrNameChars,
		"Gu-ide": ErrNameChars, "Gu\xe9de": ErrNameChars,
	} {
		if got := ValidName(name); got != want {
			t.Errorf("%q: %v, queria %v", name, got, want)
		}
	}
}
