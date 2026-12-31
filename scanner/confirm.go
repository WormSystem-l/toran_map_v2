// Package scanner — confirm.go
//
// P0.1 Confirmation Gate
// P0.2 Location Binding (behavioural evidence only)
// P0.3 Dedup + Root-Cause Grouping
// P0.4 Evidence-driven Severity
//
// Rule enforced here: a signature match alone is NEVER a finding. A finding is
// only reported when the injected request produced a behavioural difference
// that is absent from a clean control response.
//
// Evidence classes, strongest first:
//
//	error-based            DB error text that the control response did not contain
//	                       and that is correlated with the payload
//	boolean-differential   TRUE/FALSE payload pair diverged from baseline
//	time-based             measured response delay
//	structural-change      single payload changed the page structure
//	signature-only         (no behaviour) → REJECTED
package scanner

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/wormsystem/toran_map/utils"
)

// Evidence classes.
const (
	ProofError        = "error-based"
	ProofDifferential = "boolean-differential"
	ProofTiming       = "time-based"
	ProofStructural   = "structural-change"
	ProofSignature    = "signature-only"
)

// dbTagRe extracts the DBMS name from a body-level signature evidence entry,
// e.g. `[Body/MySQL] "You have an error in your SQL syntax..."`.
var dbTagRe = regexp.MustCompile(`\[Body/([A-Za-z0-9+_\- ]+)\]`)

// ─────────────────────────── Gate ────────────────────────────────────────────

// Gate holds the control-response fingerprint of a target. It is built once
// per scan and used to decide whether a candidate finding has behavioural
// proof or is just a signature match.
type Gate struct {
	ctrlBody   string
	ctrlStatus int
	ctrlDB     map[string]bool // body-level DB fingerprints already present on a clean response
	available  bool
}

// NewGate performs the control request and records what a clean response
// already looks like (status + body-level DB fingerprints).
func NewGate(ctx context.Context, d *Dispatcher, target string) *Gate {
	g := &Gate{ctrlDB: make(map[string]bool)}
	body, resp, err := FetchBaseline(ctx, d, target)
	if err != nil {
		return g
	}
	g.ctrlBody = body
	g.available = true
	if resp != nil {
		g.ctrlStatus = resp.StatusCode
		for _, hit := range MatchSignatures(body, resp) {
			if hit.Tier == TierBody {
				g.ctrlDB[hit.DB] = true
			}
		}
	}
	return g
}

// Available reports whether the control request succeeded. When the control
// request fails the gate stays closed and nothing is reported (fail-safe).
func (g *Gate) Available() bool { return g.available }

// Verify applies the confirmation gate to one candidate finding.
//
// It returns the annotated finding and true when behavioural proof exists;
// otherwise it returns false and the finding is dropped.
func (g *Gate) Verify(f utils.FindingInfo) (utils.FindingInfo, bool) {
	ev := f.Evidence

	switch {
	case strings.Contains(ev, "Ratio-based differential"):
		// TRUE/FALSE pair diverged from baseline → behavioural proof.
		return annotate(f, ProofDifferential, 0.90, "High"), true

	case strings.Contains(ev, "Response delayed"):
		// Single-sample timing proof — kept but down-weighted until P2
		// introduces multi-sample median/MAD validation.
		return annotate(f, ProofTiming, 0.70, "Medium"), true

	case strings.Contains(ev, "Similarity ratio"):
		// Single-payload structural change: real behaviour, weaker proof.
		return annotate(f, ProofStructural, 0.60, "Medium"), true
	}

	// ── Error-based path ────────────────────────────────────────────────
	// Needs: (1) a BODY-level DB error, (2) not present on the clean control,
	//        (3) correlated with the payload that was sent.
	m := dbTagRe.FindStringSubmatch(ev)
	if m == nil {
		// Header / status-code signatures only → corroboration, not proof.
		f.Cause = ProofSignature
		f.Confidence = 0.15
		return f, false
	}
	db := strings.TrimSpace(m[1])
	if g.ctrlDB[db] {
		// The clean response already leaks this DB fingerprint → the payload
		// did not cause it.
		f.Cause = ProofSignature
		f.Confidence = 0.15
		return f, false
	}
	if !payloadCorrelated(ev, f.Payload) {
		f.Cause = ProofSignature
		f.Confidence = 0.15
		return f, false
	}
	return annotate(f, ProofError, 0.95, "High"), true
}

// annotate sets the evidence-driven metadata on a confirmed finding.
func annotate(f utils.FindingInfo, cause string, confidence float64, severity string) utils.FindingInfo {
	f.Cause = cause
	f.Confidence = confidence
	f.Severity = severity
	return f
}

// payloadCorrelated checks that the DB error text mentions either the payload
// itself or the quote character that triggered it ("... near ''' at line 1").
func payloadCorrelated(evidence, payload string) bool {
	p := strings.TrimSpace(payload)
	if p == "" {
		return false
	}
	if len(p) >= 2 && strings.Contains(evidence, p) {
		return true
	}
	low := strings.ToLower(evidence)
	if !strings.Contains(low, "near") && !strings.Contains(low, "syntax") {
		return false
	}
	for _, q := range []string{"'", "\"", "`"} {
		if strings.Contains(p, q) {
			return true
		}
	}
	return false
}

// ─────────────────────────── Dedup / Root-Cause Grouping ─────────────────────

// vectorPriority ranks how descriptive a vector label is for its root cause, so
// that a merged finding is reported under the canonical technique name (e.g.
// "Error-Based (MySQL)") instead of whichever polyglot variant happened to be
// recorded first.
func vectorPriority(v string) int {
	l := strings.ToLower(v)
	switch {
	case strings.Contains(l, "error-based"), strings.Contains(l, "boolean"), strings.Contains(l, "time-based"):
		return 3
	case strings.Contains(l, "union"):
		return 2
	default:
		return 1
	}
}

// Dedupe collapses findings that share the same root cause.
//
// Root-cause key = (parameter, injection location, evidence class). All the
// vectors that merely re-discover the same DB error on the same parameter
// collapse into one finding; the highest-confidence payload is kept and the
// number of merged duplicates is recorded in Variants.
func Dedupe(findings []utils.FindingInfo) []utils.FindingInfo {
	order := make([]string, 0, len(findings))
	best := make(map[string]utils.FindingInfo, len(findings))

	for _, f := range findings {
		key := strings.ToLower(strings.TrimSpace(f.Parameter)) + "|" +
			strings.ToLower(f.Method) + "|" + f.Cause
		cur, seen := best[key]
		if !seen {
			f.Variants = 1
			order = append(order, key)
			best[key] = f
			continue
		}
		merged := cur.Variants + 1
		if f.Confidence > cur.Confidence ||
			(f.Confidence == cur.Confidence && vectorPriority(f.Vector) > vectorPriority(cur.Vector)) {
			cur = f
		}
		cur.Variants = merged
		best[key] = cur
	}

	out := make([]utils.FindingInfo, 0, len(order))
	for _, k := range order {
		out = append(out, best[k])
	}
	return out
}

// ─────────────────────────── Enforcement Entry Point ─────────────────────────

// EnforcePrecision runs every raw finding through the confirmation gate and
// then collapses duplicates by root cause.
func EnforcePrecision(ctx context.Context, d *Dispatcher, target string, raw []utils.FindingInfo) []utils.FindingInfo {
	if len(raw) == 0 {
		return raw
	}

	gate := NewGate(ctx, d, target)
	if !gate.Available() {
		utils.PrintWarning("Confirmation gate: control request failed — refusing to report signature-only findings")
		return nil
	}

	confirmed := make([]utils.FindingInfo, 0, len(raw))
	rejected := 0
	for _, f := range raw {
		if v, ok := gate.Verify(f); ok {
			confirmed = append(confirmed, v)
		} else {
			rejected++
		}
	}

	unique := Dedupe(confirmed)
	utils.PrintInfo(fmt.Sprintf(
		"Confirmation gate: %d raw → %d confirmed → %d unique (rejected %d signature-only, merged %d root-cause duplicates)",
		len(raw), len(confirmed), len(unique), rejected, len(confirmed)-len(unique)))
	return unique
}
