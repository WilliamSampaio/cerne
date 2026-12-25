package tools

import "testing"

func TestApprovalPolicy(t *testing.T) {
	policy := Policy{Allow: map[string]bool{}}
	if decision := policy.Decision("read_file", false); decision.Decision != "approved" || decision.Source != "policy" {
		t.Fatalf("%#v", decision)
	}
	if decision := policy.Decision("edit_file", false); decision.Decision != "refused" {
		t.Fatalf("%#v", decision)
	}
	policy.Allow["shell"] = true
	if decision := policy.Decision("shell", false); decision.Decision != "approved_for_session" || decision.Source != "flag" {
		t.Fatalf("%#v", decision)
	}
}
