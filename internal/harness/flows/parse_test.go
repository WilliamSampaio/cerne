package flows

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const header = "name: f\nversion: 1.0.0\ndescription: d\nwhen_to_use: w\n"

func TestGenericIsValidAndKeepsFileOrder(t *testing.T) {
	data, _ := builtin.ReadFile("builtin/generic.yaml")
	flow, err := Parse("generic", data)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, step := range flow.Steps {
		ids = append(ids, step.ID)
	}
	if strings.Join(ids, ",") != "understand,plan,execute,verify" || flow.Limits.Returns != 3 {
		t.Fatalf("steps=%v limits=%+v", ids, flow.Limits)
	}
	// The person approves once the plan exists, before any file changes.
	if plan, _ := flow.Step("plan"); plan.Approval != "" {
		t.Fatal("plan waits for approval")
	}
	if execute, _ := flow.Step("execute"); execute.Approval != "user" {
		t.Fatal("execute does not wait for approval")
	}
	verify, _ := flow.Step("verify")
	if verify.ReturnsTo != "execute" || verify.MaxReturns != 2 {
		t.Fatalf("verify=%+v", verify)
	}
}

func TestParseDefaultsAndBetween(t *testing.T) {
	flow, err := Parse("f", []byte(header+"limits: {returns: 4}\nsteps:\n  a: {requires: research, deliverable: x}\n  b: {requires: planning, depends_on: [a], deliverable: x}\n  c: {requires: review, depends_on: [b], returns_to: a, deliverable: x}\n"))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := flow.Step("c")
	if c.MaxReturns != 4 || strings.Join(flow.Between("a", "c"), ",") != "b" || strings.Join(flow.Dependents("a"), ",") != "b" {
		t.Fatalf("c=%+v between=%v", c, flow.Between("a", "c"))
	}
}

func TestParseRejectsEachInvalidFlow(t *testing.T) {
	step := "steps:\n  a: {requires: research, deliverable: x}\n"
	for want, data := range map[string]string{
		"flow-name-mismatch":       strings.Replace(header, "name: f", "name: g", 1) + step,
		"flow-key-unknown":         header + "color: red\n" + step,
		"flow-version-invalid":     strings.Replace(header, "1.0.0", "1.0", 1) + step,
		"flow-field-missing":       strings.Replace(header, "description: d\n", "", 1) + step,
		"flow-step-unknown":        header + "steps:\n  a: {requires: research, depends_on: [z], deliverable: x}\n",
		"flow-cycle":               header + "steps:\n  a: {requires: research, depends_on: [c], deliverable: x}\n  b: {requires: research, depends_on: [a], deliverable: x}\n  c: {requires: research, depends_on: [b], deliverable: x}\n",
		"flow-returns-to-invalid":  header + "steps:\n  a: {requires: research, deliverable: x}\n  b: {requires: review, returns_to: a, deliverable: x}\n",
		"flow-max-returns-invalid": header + "limits: {returns: 1}\nsteps:\n  a: {requires: research, deliverable: x}\n  b: {requires: review, depends_on: [a], returns_to: a, max_returns: 2, deliverable: x}\n",
		"flow-approval-invalid":    header + "steps:\n  a: {requires: research, approval: auto, deliverable: x}\n",
		"flow-capability-invalid":  header + "steps:\n  a: {requires: Research!, deliverable: x}\n",
		"flow-yaml-invalid":        header + "steps: [a, b]\n",
	} {
		_, err := Parse("f", []byte(data))
		var flowErr *Error
		if !errors.As(err, &flowErr) || flowErr.Code != want {
			t.Errorf("%s: err=%v", want, err)
		}
	}
	if _, err := Parse("f", []byte(header+"steps:\n  a: {requires: research, deliverable: x, extra: 1}\n")); err == nil || !strings.Contains(err.Error(), "flow-key-unknown") {
		t.Errorf("unknown step key: %v", err)
	}
}

func TestEncodeRoundTrips(t *testing.T) {
	for _, file := range []string{"builtin/generic.yaml"} {
		data, err := builtin.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		flow, err := Parse("generic", data)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := Encode(flow)
		if err != nil {
			t.Fatal(err)
		}
		again, err := Parse("generic", encoded)
		if err != nil {
			t.Fatalf("%v\n%s", err, encoded)
		}
		a, _ := json.Marshal(flow)
		b, _ := json.Marshal(again)
		if string(a) != string(b) {
			t.Fatalf("round trip changed the flow:\n%s\n%s", a, b)
		}
	}
}
