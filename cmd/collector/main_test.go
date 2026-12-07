package main

import (
	"strings"
	"testing"
)

func TestRunCommand(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		arguments []string
		wantError string
	}{
		{"should reject a missing start time", []string{"check-heater-reading"}, "usage:"},
		{
			"should reject an invalid start time",
			[]string{"check-heater-reading", "yesterday"},
			"parse container start time",
		},
		{"should reject an unknown command", []string{"unknown"}, "usage:"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			operationError := runCommand(testCase.arguments)
			if operationError == nil ||
				!strings.Contains(operationError.Error(), testCase.wantError) {
				t.Errorf(
					"runCommand(%v) = %v, want %q",
					testCase.arguments,
					operationError,
					testCase.wantError,
				)
			}
		})
	}
}
