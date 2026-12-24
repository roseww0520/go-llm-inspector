package budget

import "testing"

func TestDeployLimits(t *testing.T) {
	const money = "INSPECTOR_BUDGET_MICROS"
	const tokens = "INSPECTOR_BUDGET_TOKENS"
	for _, tc := range []struct {
		a, b                  string
		wantMoney, wantTokens int64
	}{
		{"", "", 5000000, 1000000}, {"0", "10", 0, 10}, {"9000000", "2000000", 9000000, 2000000},
		{"1.1", "", -1, 0}, {"-1", "", -1, 0}, {"10000000001", "", -1, 0}, {"", "1000000001", -1, 0},
	} {
		t.Setenv(money, tc.a)
		t.Setenv(tokens, tc.b)
		l, err := LoadLimits()
		if tc.wantMoney < 0 {
			if err == nil {
				t.Fatal("expected invalid limit")
			}
			continue
		}
		got := l.effective(Quota{Micros: 5000000, Tokens: 1000000})
		if err != nil || got.Micros != tc.wantMoney || got.Tokens != tc.wantTokens {
			t.Fatal(tc, got, err)
		}
	}
}
