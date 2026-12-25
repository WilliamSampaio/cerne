package main

type exitCategory string

const (
	exitSuccess        exitCategory = "success"
	exitOperational    exitCategory = "operational"
	exitUsage          exitCategory = "usage"
	exitMissing        exitCategory = "missing"
	exitAuthentication exitCategory = "authentication"
	exitConflict       exitCategory = "conflict"
	exitTransient      exitCategory = "transient"
	exitInterrupted    exitCategory = "interrupted"
	exitTerminated     exitCategory = "terminated"
)

func exitCode(category exitCategory) int {
	switch category {
	case exitSuccess:
		return 0
	case exitUsage:
		return 2
	case exitMissing:
		return 3
	case exitAuthentication:
		return 4
	case exitConflict:
		return 5
	case exitTransient:
		return 6
	case exitInterrupted:
		return 130
	case exitTerminated:
		return 143
	default:
		return 1
	}
}

func aggregateExitCode(statuses []string) int {
	for _, status := range statuses {
		if status == "failed" {
			return 1
		}
	}
	return 0
}
