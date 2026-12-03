---
name: emi-calculation
description: Calculate, compare, or verify reducing-balance loan EMIs, interest, repayment totals, and effective annual rates.
---

# EMI calculation

Use `calculate_emi` for reducing-balance loans with monthly rests, including zero-interest loans. The tool does not support flat-rate loans. Skip calculations for capability descriptions.

## Inputs and calls

1. Identify the principal, nominal annual rate as a percentage, and tenure in whole months. Convert years to months. Ask for missing borrower inputs.
2. Use supplied assumptions directly for estimates. Use the policy-research skill only when an answer depends on a bank-specific term that needs verification. Never infer a borrower's rate from a published range.
3. Default to two decimal places. Use whole-unit rounding only when requested or required by policy.
4. Call `calculate_emi` once per distinct combination of principal, rate, months, and rounding precision in this attempt. Reuse the result for all figures and comparisons. Recalculate only when an input changes or needs correction.

## Reporting

- State the inputs, method, and precision. Label the estimate indicative. Fees, taxes, insurance, and penalties are excluded. Itemize verified additional charges separately.
- Report the regular EMI. Disclose any different final installment or shortened installment count. Use the returned totals and first-month split when relevant.
- Distinguish the nominal rate from the effective annual rate with monthly compounding. For floating rates, explain that payments or tenure may change.

## Validation

Independently call the tool once per distinct scenario. Check inputs against the question, including month conversion and rounding. Verify every quoted figure against the result. Reject incorrect calculations, unsupported assumptions, or missing material disclosures.
