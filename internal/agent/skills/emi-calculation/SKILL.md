---
name: emi-calculation
description: Calculate and validate Equated Monthly Installments (EMI) using standard banking reducing-balance methodology, interest conventions, rounding rules, and required disclosures.
---

# EMI Calculation

Use this skill whenever a user asks to calculate, estimate, compare, break down, or validate loan Equated Monthly Installments (EMI), total interest payable, total repayment, or effective annual rate.

## Standard Banking Methodology

- **Reducing-balance (diminishing-balance) with monthly rests** is the standard convention used by major banks for retail amortizing loans (home, auto, personal, education).
- **Formula:**
  `EMI = P * r * (1 + r)^n / ((1 + r)^n - 1)`
  where:
  - `P` = loan principal amount
  - `r` = nominal monthly interest rate (`annual_interest_rate / 12 / 100`)
  - `n` = loan tenure in whole months
- **Zero-interest loans (`r = 0`):** `EMI = P / n` (equal principal installments).
- **Do not confuse with flat-rate loans:** Flat-rate interest is charged on the original principal throughout the tenure and produces a materially higher effective rate. Never apply a flat-rate formula unless explicitly requested or specified by policy, and clearly label it if discussed.

## Workflow

1. **Gather exact inputs:** Identify principal (`P`), annual nominal interest rate (`% p.a.`), and tenure in whole months (convert years accurately, e.g. `20 years = 240 months`).
   - If the user references a specific bank product without stating its rate, tenure cap, or rounding convention, search authoritative policies via `search_policies` first.
   - If required inputs remain missing and are not defined in policy, ask for them instead of assuming figures.
2. **Always compute via tool:** Call `calculate_emi` for every EMI calculation—never perform mental arithmetic or estimate figures.
   - For comparisons (e.g., different tenures, interest rates, or loan amounts), call `calculate_emi` separately for each scenario.
3. **Match policy rounding rules:**
   - Default to `rounding_decimals: 2` (standard currency precision).
   - Use `rounding_decimals: 0` (nearest whole currency unit) only when explicitly requested or required by the governing bank policy.
4. **Reconcile schedule totals:**
   - Report `emi` as the regular monthly installment.
   - When `final_emi` differs from `emi` (or `actual_installments` is less than `tenure_months`), explicitly disclose the final-installment rounding adjustment so the balance clears to zero (`principal + total_interest = total_payment`).
   - When relevant, highlight the `first_month_interest` vs. `first_month_principal` split to explain front-loaded interest in reducing-balance amortization.

## Required Disclosures & Banking Practices

- **Inputs & convention:** State the principal, nominal annual interest rate (`% p.a.`), tenure in months, rounding precision, and method (reducing balance, monthly rests).
- **Nominal vs. effective rate:** Distinguish the nominal annual interest rate from the effective annual rate (`effective_annual_rate`, which reflects monthly compounding: `(1 + r)^12 - 1`).
- **Standard exclusions:** Note that base EMI figures exclude upfront and ancillary charges that affect total borrowing cost / APR—such as processing fees, legal/valuation fees, stamp duty, insurance premiums, applicable taxes (e.g., GST), and prepayment/foreclosure penalties—unless sourced from policy and itemized separately.
- **Floating / benchmark-linked rates:** For floating-rate loans, note that changes in the benchmark rate alter future EMIs or residual tenure.
- **Indicative estimate:** Frame calculated values as indicative estimates rather than a binding loan sanction, Key Fact Statement (KFS), or Truth in Lending disclosure.

## Validation Checklist

When validating a candidate answer containing EMI figures:

1. Independently call `calculate_emi` with the exact same principal, annual rate, tenure in months, and rounding precision for every scenario mentioned.
2. Verify exact numeric agreement for `emi`, `final_emi` (when applicable), `total_interest`, `total_payment`, `effective_annual_rate`, and any first-month interest/principal split.
3. Confirm tenure conversions (years to months) are exact and reducing-balance methodology was not confused with flat-rate calculations.
4. Reject if material disclosures are omitted where relevant (missing assumptions, unmentioned final-installment adjustment, fee/tax exclusions when asked for total cost, or floating-rate variability).
