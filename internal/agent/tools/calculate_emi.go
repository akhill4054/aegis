package tools

import (
	"fmt"
	"log/slog"
	"math"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
)

const (
	CalculateEMIToolName = "calculate_emi"
	defaultEMIRounding   = 2
	maxEMIRounding       = 4
	maxEMITenureMonths   = 1200 // 100 years
	maxAnnualRatePct     = 1000 // sanity bound to prevent floating-point overflow
)

// CalculateEMIArgs defines the input parameters for the calculate_emi tool.
type CalculateEMIArgs struct {
	Principal          float64 `json:"principal" jsonschema:"Loan principal amount in currency units (must be > 0)."`
	AnnualInterestRate float64 `json:"annual_interest_rate" jsonschema:"Annual nominal interest rate as a percentage, e.g. 8.5 for 8.5% p.a. (must be >= 0)."`
	TenureMonths       int     `json:"tenure_months" jsonschema:"Loan tenure in whole months, e.g. 240 for 20 years (must be > 0)."`
	RoundingDecimals   *int    `json:"rounding_decimals,omitempty" jsonschema:"Optional decimal places for rounding currency amounts (0 to 4). Defaults to 2. Use 0 only when whole-unit EMI rounding is required by policy or requested."`
}

// CalculateEMIOutput defines the structured output returned by the calculate_emi tool.
type CalculateEMIOutput struct {
	Principal            float64 `json:"principal"`
	AnnualInterestRate   float64 `json:"annual_interest_rate"`
	MonthlyInterestRate  float64 `json:"monthly_interest_rate"`
	EffectiveAnnualRate  float64 `json:"effective_annual_rate"`
	TenureMonths         int     `json:"tenure_months"`
	RoundingDecimals     int     `json:"rounding_decimals"`
	Method               string  `json:"method"`
	RoundingMode         string  `json:"rounding_mode"`
	EMI                  float64 `json:"emi"`
	FinalEMI             float64 `json:"final_emi"`
	TotalInterest        float64 `json:"total_interest"`
	TotalPayment         float64 `json:"total_payment"`
	FirstMonthInterest   float64 `json:"first_month_interest"`
	FirstMonthPrincipal  float64 `json:"first_month_principal"`
	ActualInstallments   int     `json:"actual_installments"`
	ReconciliationNote   string  `json:"reconciliation_note,omitempty"`
}

// NewCalculateEMITool creates an ADK function tool named "calculate_emi" using
// standard banking reducing-balance monthly-rest methodology.
func NewCalculateEMITool() (tool.Tool, error) {
	return functiontool.New(
		functiontool.Config{
			Name:        CalculateEMIToolName,
			Description: "Calculate loan Equated Monthly Installment (EMI) using standard banking reducing-balance methodology with monthly rests. Returns rounded monthly EMI, balance-clearing final installment, exact total interest, total payment, first-month interest/principal split, and effective annual rate (EAR). Excludes fees, taxes, and insurance.",
		},
		func(_ agent.Context, args CalculateEMIArgs) (CalculateEMIOutput, error) {
			decimals := defaultEMIRounding
			if args.RoundingDecimals != nil {
				decimals = *args.RoundingDecimals
			}

			slog.Info(
				"Tool call",
				"tool", CalculateEMIToolName,
				"principal", args.Principal,
				"annual_interest_rate", args.AnnualInterestRate,
				"tenure_months", args.TenureMonths,
				"rounding_decimals", decimals,
			)

			return calculateEMI(args.Principal, args.AnnualInterestRate, args.TenureMonths, decimals)
		},
	)
}

func calculateEMI(principal, annualRatePct float64, tenureMonths, decimals int) (CalculateEMIOutput, error) {
	if math.IsNaN(principal) || math.IsInf(principal, 0) || principal <= 0 {
		return CalculateEMIOutput{}, fmt.Errorf("principal must be a finite number greater than 0")
	}
	if math.IsNaN(annualRatePct) || math.IsInf(annualRatePct, 0) || annualRatePct < 0 || annualRatePct > maxAnnualRatePct {
		return CalculateEMIOutput{}, fmt.Errorf("annual_interest_rate must be between 0 and %d", maxAnnualRatePct)
	}
	if tenureMonths <= 0 || tenureMonths > maxEMITenureMonths {
		return CalculateEMIOutput{}, fmt.Errorf("tenure_months must be between 1 and %d", maxEMITenureMonths)
	}
	if decimals < 0 || decimals > maxEMIRounding {
		return CalculateEMIOutput{}, fmt.Errorf("rounding_decimals must be between 0 and %d", maxEMIRounding)
	}

	roundedPrincipal := roundHalfAway(principal, decimals)
	if roundedPrincipal <= 0 {
		return CalculateEMIOutput{}, fmt.Errorf("principal is too small for %d decimal places", decimals)
	}

	r := annualRatePct / 12.0 / 100.0
	earPct := 0.0
	var rawEMI float64

	if r == 0 {
		rawEMI = roundedPrincipal / float64(tenureMonths)
	} else {
		earPct = roundHalfAway(math.Expm1(12.0*math.Log1p(r))*100.0, 4)
		// Use Expm1/Log1p to avoid catastrophic cancellation at very small interest rates.
		factor := math.Expm1(float64(tenureMonths) * math.Log1p(r))
		if math.IsInf(factor, 0) {
			rawEMI = roundedPrincipal * r
		} else {
			rawEMI = roundedPrincipal * r * (1.0 + factor) / factor
		}
	}

	if math.IsNaN(rawEMI) || math.IsInf(rawEMI, 0) {
		return CalculateEMIOutput{}, fmt.Errorf("inputs produce an out-of-range EMI value")
	}

	emi := roundHalfAway(rawEMI, decimals)

	// Reconcile month-by-month on a reducing-balance schedule so the closing balance
	// reaches exactly 0 and principal + total_interest == total_payment.
	balance := roundedPrincipal
	var totalInterest float64
	var totalPayment float64
	var firstMonthInterest float64
	var firstMonthPrincipal float64
	var finalEMI float64
	actualInstallments := 0

	for month := 1; month <= tenureMonths; month++ {
		if balance <= 0 {
			break
		}
		interest := roundHalfAway(balance*r, decimals)

		var principalPaid float64
		var installment float64
		if month == tenureMonths || roundHalfAway(emi-interest, decimals) >= balance {
			principalPaid = balance
			installment = roundHalfAway(principalPaid+interest, decimals)
			balance = 0
		} else {
			principalPaid = roundHalfAway(emi-interest, decimals)
			installment = emi
			balance = roundHalfAway(balance-principalPaid, decimals)
		}

		if month == 1 {
			firstMonthInterest = interest
			firstMonthPrincipal = principalPaid
		}

		totalInterest = roundHalfAway(totalInterest+interest, decimals)
		totalPayment = roundHalfAway(totalPayment+installment, decimals)
		finalEMI = installment
		actualInstallments = month
	}

	var note string
	if actualInstallments < tenureMonths {
		note = fmt.Sprintf("Rounding caused the loan balance to clear early in month %d with a final installment of %.*f.", actualInstallments, decimals, finalEMI)
	} else if finalEMI != emi {
		note = fmt.Sprintf("Final installment adjusted to %.*f to clear the remaining balance after periodic rounding.", decimals, finalEMI)
	}

	return CalculateEMIOutput{
		Principal:           roundedPrincipal,
		AnnualInterestRate:  annualRatePct,
		MonthlyInterestRate: roundHalfAway(r, 8),
		EffectiveAnnualRate: earPct,
		TenureMonths:        tenureMonths,
		RoundingDecimals:    decimals,
		Method:              "reducing_balance_monthly_rests",
		RoundingMode:        "half_away_from_zero",
		EMI:                 emi,
		FinalEMI:            finalEMI,
		TotalInterest:       totalInterest,
		TotalPayment:        totalPayment,
		FirstMonthInterest:  firstMonthInterest,
		FirstMonthPrincipal: firstMonthPrincipal,
		ActualInstallments:  actualInstallments,
		ReconciliationNote:  note,
	}, nil
}

// roundHalfAway performs commercial rounding (half away from zero) to the
// requested number of decimal places.
func roundHalfAway(value float64, decimals int) float64 {
	scale := math.Pow(10, float64(decimals))
	return math.Round(value*scale) / scale
}
