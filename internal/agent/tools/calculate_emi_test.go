package tools

import (
	"math"
	"testing"
)

func TestCalculateEMI_ZeroInterest(t *testing.T) {
	out, err := calculateEMI(12000, 0, 12, 2)
	if err != nil {
		t.Fatalf("calculateEMI: %v", err)
	}
	if out.EMI != 1000 || out.FinalEMI != 1000 {
		t.Fatalf("got EMI=%v FinalEMI=%v, want 1000", out.EMI, out.FinalEMI)
	}
	if out.TotalInterest != 0 || out.TotalPayment != 12000 {
		t.Fatalf("got TotalInterest=%v TotalPayment=%v, want 0 and 12000", out.TotalInterest, out.TotalPayment)
	}
	if out.ActualInstallments != 12 || out.ReconciliationNote != "" {
		t.Fatalf("unexpected installments=%d note=%q", out.ActualInstallments, out.ReconciliationNote)
	}
}

func TestCalculateEMI_StandardLoan(t *testing.T) {
	out, err := calculateEMI(100000, 12, 12, 2)
	if err != nil {
		t.Fatalf("calculateEMI: %v", err)
	}
	if out.EMI != 8884.88 {
		t.Fatalf("EMI = %v, want 8884.88", out.EMI)
	}
	if out.ActualInstallments != 12 {
		t.Fatalf("ActualInstallments = %d, want 12", out.ActualInstallments)
	}
	if out.FirstMonthInterest != 1000 {
		t.Fatalf("FirstMonthInterest = %v, want 1000", out.FirstMonthInterest)
	}
	if diff := math.Abs((out.Principal + out.TotalInterest) - out.TotalPayment); diff > 0.01 {
		t.Fatalf("balance did not reconcile: %v + %v != %v", out.Principal, out.TotalInterest, out.TotalPayment)
	}
	if out.Method != "reducing_balance_monthly_rests" || out.RoundingMode != "half_away_from_zero" {
		t.Fatalf("unexpected metadata: method=%q rounding=%q", out.Method, out.RoundingMode)
	}
}

func TestCalculateEMI_ValidationErrors(t *testing.T) {
	tests := []struct {
		name      string
		principal float64
		rate      float64
		tenure    int
		decimals  int
	}{
		{name: "zero principal", principal: 0, rate: 8, tenure: 12, decimals: 2},
		{name: "NaN principal", principal: math.NaN(), rate: 8, tenure: 12, decimals: 2},
		{name: "negative rate", principal: 10000, rate: -1, tenure: 12, decimals: 2},
		{name: "rate over max", principal: 10000, rate: 1001, tenure: 12, decimals: 2},
		{name: "zero tenure", principal: 10000, rate: 8, tenure: 0, decimals: 2},
		{name: "tenure over max", principal: 10000, rate: 8, tenure: 1201, decimals: 2},
		{name: "negative decimals", principal: 10000, rate: 8, tenure: 12, decimals: -1},
		{name: "decimals over max", principal: 10000, rate: 8, tenure: 12, decimals: 5},
		{name: "principal rounds to zero", principal: 0.1, rate: 8, tenure: 12, decimals: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := calculateEMI(tc.principal, tc.rate, tc.tenure, tc.decimals); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestRoundHalfAway(t *testing.T) {
	if got := roundHalfAway(2.5, 0); got != 3 {
		t.Fatalf("roundHalfAway(2.5, 0) = %v, want 3", got)
	}
	if got := roundHalfAway(-2.5, 0); got != -3 {
		t.Fatalf("roundHalfAway(-2.5, 0) = %v, want -3", got)
	}
	if got := roundHalfAway(1.236, 2); got != 1.24 {
		t.Fatalf("roundHalfAway(1.236, 2) = %v, want 1.24", got)
	}
}
