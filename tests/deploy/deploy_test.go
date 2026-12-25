package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeployCollector(t *testing.T) {
	const probe = "exec candidate /collector check-heater-reading 2026-12-07T10:00:00Z"
	rollback := []string{
		"rm --force candidate",
		"rename previous homepoll-collector",
		"start previous",
	}
	shell, operationError := exec.LookPath("sh")
	if operationError != nil {
		t.Skip("deployment script tests require a POSIX shell")
	}
	docker, operationError := os.ReadFile("testdata/docker")
	if operationError != nil {
		t.Fatalf("read Docker test fixture: %v", operationError)
	}

	for _, testCase := range []struct {
		scenario       string
		wantCalls      []string
		unwantedCalls  []string
		wantProbeCount int
		wantFailure    bool
	}{
		{
			scenario: "delayed_reading",
			wantCalls: []string{
				"rm backup", "rename previous homepoll-collector-previous", "stop previous",
				"rename candidate homepoll-collector", "start candidate", probe, probe,
				"image rm ghcr.io/salzy/homepoll:backup",
			},
			unwantedCalls:  []string{"rm previous", "rm --force candidate", "start previous"},
			wantProbeCount: 2,
		},
		{
			scenario:       "first_deployment",
			wantCalls:      []string{"rename candidate homepoll-collector", "start candidate", probe},
			unwantedCalls:  []string{"stop previous", "rm backup", "rm --force candidate"},
			wantProbeCount: 1,
		},
		{
			scenario: "interrupted_deployment",
			wantCalls: []string{
				"rename backup homepoll-collector", "start backup",
				"rename backup homepoll-collector-previous", "stop backup", "start candidate", probe,
			},
			unwantedCalls:  []string{"rm backup", "rm --force candidate"},
			wantProbeCount: 1,
		},
		{
			scenario:       "no_reading",
			wantCalls:      append([]string{"start candidate", probe}, rollback...),
			unwantedCalls:  []string{"image rm ghcr.io/salzy/homepoll:backup"},
			wantProbeCount: 24,
			wantFailure:    true,
		},
		{
			scenario:    "restart",
			wantCalls:   append([]string{"start candidate"}, rollback...),
			wantFailure: true,
		},
		{
			scenario:    "start_failure",
			wantCalls:   append([]string{"start candidate"}, rollback...),
			wantFailure: true,
		},
		{
			scenario:      "pull_failure",
			wantCalls:     []string{"pull ghcr.io/salzy/homepoll:next"},
			unwantedCalls: []string{"stop previous", "start candidate", "rm backup"},
			wantFailure:   true,
		},
	} {
		t.Run(testCase.scenario, func(t *testing.T) {
			directory := t.TempDir()
			if operationError := os.WriteFile(
				filepath.Join(directory, "docker"),
				docker,
				0o700,
			); operationError != nil {
				t.Fatalf("write Docker test fixture: %v", operationError)
			}
			immediateSleep := []byte("#!/bin/sh\nexit 0\n")
			if operationError := os.WriteFile(
				filepath.Join(directory, "sleep"),
				immediateSleep,
				0o700,
			); operationError != nil {
				t.Fatalf("write sleep test fixture: %v", operationError)
			}
			callsPath := filepath.Join(directory, "calls")
			command := exec.CommandContext(
				t.Context(),
				shell,
				"../../.github/scripts/deploy-collector.sh",
			)
			command.Env = append(os.Environ(),
				"PATH="+directory+string(os.PathListSeparator)+os.Getenv("PATH"),
				"DOCKER_CALLS="+callsPath, "SCENARIO="+testCase.scenario,
				"GHCR_TOKEN=example", "DEPLOY_ACTOR=example", "DEPLOY_COMMIT=next",
				"DOCKER_NETWORK=host", "MCP_PUBLISH=", "NETATMO_DIRECTORY=/srv/netatmo",
			)
			output, operationError := command.CombinedOutput()
			if (operationError != nil) != testCase.wantFailure {
				t.Fatalf(
					"deploy error = %v, want failure = %t\n%s",
					operationError,
					testCase.wantFailure,
					output,
				)
			}
			calls, operationError := os.ReadFile(callsPath)
			if operationError != nil {
				t.Fatalf("read Docker calls: %v\n%s", operationError, output)
			}
			remaining := string(calls)
			if !testCase.wantFailure &&
				!strings.Contains(
					remaining,
					"--mount type=bind,src=/srv/netatmo,dst=/netatmo -e NETATMO_DIRECTORY=/netatmo",
				) {
				t.Fatal("missing Netatmo credentials mount")
			}
			for _, call := range testCase.wantCalls {
				var found bool
				_, remaining, found = strings.Cut(remaining, call+"\n")
				if !found {
					t.Fatalf("missing or out-of-order Docker call %q\n%s", call, calls)
				}
			}
			for _, call := range testCase.unwantedCalls {
				if strings.Contains(string(calls), "\n"+call+"\n") {
					t.Errorf("unexpected Docker call %q\n%s", call, calls)
				}
			}
			if count := strings.Count(string(calls), probe+"\n"); count != testCase.wantProbeCount {
				t.Errorf(
					"ran the reading probe %d times, want %d\n%s",
					count,
					testCase.wantProbeCount,
					calls,
				)
			}
		})
	}
}
