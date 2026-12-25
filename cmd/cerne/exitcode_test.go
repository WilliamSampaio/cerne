package main

import "testing"

func TestExitCodeCategories(t *testing.T) {
	cases := map[exitCategory]int{
		exitSuccess: 0, exitOperational: 1, exitUsage: 2, exitMissing: 3,
		exitAuthentication: 4, exitConflict: 5, exitTransient: 6,
		exitInterrupted: 130, exitTerminated: 143,
	}
	for category, want := range cases {
		if got := exitCode(category); got != want {
			t.Errorf("%s: got %d, want %d", category, got, want)
		}
	}
}

func TestAggregateExitCode(t *testing.T) {
	if got := aggregateExitCode([]string{"applied", "skipped"}); got != 0 {
		t.Fatal(got)
	}
	if got := aggregateExitCode([]string{"applied", "failed"}); got != 1 {
		t.Fatal(got)
	}
}
