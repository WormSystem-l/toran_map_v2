package scanner

import (
	"testing"

	"github.com/wormsystem/toran_map/utils"
)

// ── P0.5: percentage formatting ─────────────────────────────────────────────

func TestPctFormat(t *testing.T) {
	cases := map[float64]string{
		1.0:  "100.0%",
		0.85: "85.0%",
		0.857: "85.7%",
		0.0:  "0.0%",
	}
	for in, want := range cases {
		if got := pct(in); got != want {
			t.Errorf("pct(%v) = %q, want %q", in, got, want)
		}
	}
}

// ── P0.1: signature-only evidence must never be reported ───────────────────

func TestVerifyRejectsSignatureOnly(t *testing.T) {
	g := &Gate{ctrlDB: map[string]bool{}}
	f := utils.FindingInfo{
		Parameter: "Cookie",
		Payload:   "session=1' OR '1'='1",
		Vector:    "Header Injection SQLi [Cookie] (PHP/MySQL)",
		Method:    "GET/Header",
		Evidence:  `[Header/PHP/MySQL: X-Powered-By="PHP/8.2.9"] | [StatusCode 200] OK`,
	}
	if _, ok := g.Verify(f); ok {
		t.Fatal("header-only signature was confirmed; must be rejected")
	}
}

func TestVerifyRejectsFingerprintAlreadyOnCleanPage(t *testing.T) {
	g := &Gate{ctrlDB: map[string]bool{"MySQL": true}}
	f := utils.FindingInfo{
		Payload:  "'",
		Evidence: `[Body/MySQL] "syntax error near '''"`,
	}
	if _, ok := g.Verify(f); ok {
		t.Fatal("DB fingerprint present on the control response must not be attributed to the payload")
	}
}

func TestVerifyRejectsUncorrelatedError(t *testing.T) {
	g := &Gate{ctrlDB: map[string]bool{}}
	f := utils.FindingInfo{
		Payload:  "1 AND 1=1",
		Evidence: `[Body/MySQL] "SQL syntax error"`,
	}
	if _, ok := g.Verify(f); ok {
		t.Fatal("DB error that is not correlated with the payload must be rejected")
	}
}

// ── P0.1: behavioural evidence is confirmed ────────────────────────────────

func TestVerifyConfirmsErrorBased(t *testing.T) {
	g := &Gate{ctrlDB: map[string]bool{}}
	f := utils.FindingInfo{
		Parameter: "id",
		Payload:   "'",
		Evidence:  `[Body/MySQL] "Uncaught PDOException: SQLSTATE[42000] ... near ''' at line 1"`,
	}
	got, ok := g.Verify(f)
	if !ok {
		t.Fatal("correlated DB error should be confirmed")
	}
	if got.Cause != ProofError || got.Severity != "High" || got.Confidence != 0.95 {
		t.Fatalf("unexpected annotation: cause=%q severity=%q conf=%v", got.Cause, got.Severity, got.Confidence)
	}
}

func TestVerifyConfirmsDifferential(t *testing.T) {
	g := &Gate{ctrlDB: map[string]bool{}}
	f := utils.FindingInfo{
		Parameter: "id",
		Payload:   "1 AND 1=1",
		Evidence:  "Ratio-based differential confirmed SQLi: ...",
	}
	got, ok := g.Verify(f)
	if !ok || got.Cause != ProofDifferential || got.Severity != "High" {
		t.Fatalf("differential proof should be confirmed as High, got ok=%v cause=%q sev=%q", ok, got.Cause, got.Severity)
	}
}

func TestVerifyDowngradesTiming(t *testing.T) {
	g := &Gate{ctrlDB: map[string]bool{}}
	f := utils.FindingInfo{Payload: "' AND SLEEP(5)--", Evidence: "Response delayed 5.0s (threshold 5s)"}
	got, ok := g.Verify(f)
	if !ok || got.Severity != "Medium" {
		t.Fatalf("single-sample timing should be Medium, got ok=%v sev=%q", ok, got.Severity)
	}
}

// ── P0.3: root-cause de-duplication ────────────────────────────────────────

func TestDedupeCollapsesSameRootCause(t *testing.T) {
	same := []utils.FindingInfo{
		{Parameter: "id", Method: "GET", Vector: "Error-Based (MySQL)", Payload: "'", Cause: ProofError, Confidence: 0.95},
		{Parameter: "id", Method: "GET", Vector: "Double-Quote SQLi (MySQL)", Payload: `"`, Cause: ProofError, Confidence: 0.95},
		{Parameter: "id", Method: "GET", Vector: "Stacked Query SQLi (MySQL)", Payload: "1; SELECT 1", Cause: ProofError, Confidence: 0.95},
		{Parameter: "id", Method: "GET", Vector: "Polyglot SQLi (MySQL)", Payload: `';"/*`, Cause: ProofError, Confidence: 0.95},
	}
	out := Dedupe(same)
	if len(out) != 1 {
		t.Fatalf("expected 1 finding after dedupe, got %d", len(out))
	}
	if out[0].Variants != 4 {
		t.Fatalf("expected 4 variants merged, got %d", out[0].Variants)
	}
}

func TestDedupeKeepsDistinctRootCauses(t *testing.T) {
	in := []utils.FindingInfo{
		{Parameter: "id", Method: "GET", Cause: ProofError, Confidence: 0.95},
		{Parameter: "id", Method: "GET", Cause: ProofError, Confidence: 0.95},
		{Parameter: "id", Method: "GET", Cause: ProofDifferential, Confidence: 0.90},
	}
	if out := Dedupe(in); len(out) != 2 {
		t.Fatalf("expected 2 findings (error + boolean), got %d", len(out))
	}
}
