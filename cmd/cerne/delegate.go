package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/WilliamSampaio/cerne-cli/internal/delegation"
	"github.com/WilliamSampaio/cerne-cli/internal/gitexec"
	"github.com/WilliamSampaio/cerne-cli/internal/skillinstall"
)

func runDelegate(args []string, stdout, stderr io.Writer, messages localizer, home string) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(stdout, messages.text(messageDelegateHelp))
		return 0
	}
	request, taskFile, ok := parseDelegateArgs(args)
	if !ok {
		fmt.Fprint(stderr, messages.text("delegate.usage"))
		return 2
	}
	if home == "" {
		fmt.Fprint(stderr, messages.text("common.home"))
		return 1
	}
	request.Home, request.Nested = home, nestedDelegation()
	if taskFile != "" {
		data, err := os.ReadFile(taskFile)
		if err != nil {
			return renderDelegationFailure(stderr, messages, delegation.Failure{Code: "task-invalid", Path: taskFile, Err: err})
		}
		request.Task = string(data)
	}
	result, err := delegateStage(request, stderr, messages)
	if err != nil {
		renderDelegationFailure(stderr, messages, err)
	}
	if err != nil || result.Status != delegation.StatusCompleted {
		fmt.Fprint(stderr, "\n"+delegation.ConductOnFailure)
	}
	if failure := (delegation.Failure{}); errors.As(err, &failure) && failure.Code == "repository-required" {
		return 2
	}
	if result.ID == "" {
		return 1
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if encoder.Encode(result) != nil || err != nil || result.Status != delegation.StatusCompleted {
		return 1
	}
	return 0
}

func delegateStage(request delegation.Request, stderr io.Writer, messages localizer) (delegation.StepResult, error) {
	var err error
	if request.Workspace, err = currentDelegationWorkspace(); err != nil {
		return delegation.StepResult{}, err
	}
	if request.Repository == "" {
		names := slices.Sorted(maps.Keys(request.Workspace.Repositories))
		switch len(names) {
		case 0:
			return delegation.StepResult{}, delegation.Failure{Code: "repository-none"}
		case 1:
			request.Repository = names[0]
		default:
			return delegation.StepResult{}, delegation.Failure{Code: "repository-required", Detail: strings.Join(names, ", ")}
		}
	}
	settings, err := delegation.LoadSettings(request.Home)
	if err != nil {
		return delegation.StepResult{}, err
	}
	request.Skills = map[string][]delegation.SkillOffer{}
	for _, name := range skillOfferRuntimes(settings) {
		for _, offer := range skillinstall.Offers(request.Home, request.Workspace.Root, name) {
			request.Skills[name] = append(request.Skills[name], delegation.SkillOffer{Name: offer.Name, Description: offer.Description, Path: offer.Path, Directory: offer.Directory, Files: offer.Files})
		}
	}
	definitions, err := loadDefinitions(request.Home, settings)
	if err != nil {
		return delegation.StepResult{}, err
	}
	renderPendingDefinitions(stderr, messages, definitions)
	inspect, err := delegationInspector()
	if err != nil {
		return delegation.StepResult{}, err
	}
	if diff, err := gitexec.FindDiffReader(); err == nil {
		request.Diff = diff
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	return delegation.Run(ctx, request, definitions, settings, delegationRuntime(settings), inspect)
}

func skillOfferRuntimes(settings delegation.Settings) []string {
	runtimes := []string{"claude", "codex", "antigravity"}
	for name := range settings.Runtimes {
		if !slices.Contains(runtimes, name) {
			runtimes = append(runtimes, name)
		}
	}
	return runtimes
}

func parseDelegateArgs(args []string) (request delegation.Request, taskFile string, ok bool) {
	if len(args) == 0 || args[0] != delegation.Read && args[0] != delegation.Write {
		return request, "", false
	}
	request.Access = args[0]
	single := map[string]*string{
		"--pipeline": &request.Pipeline, "--stage": &request.Stage, "--demand": &request.Demand,
		"--repo": &request.Repository, "--task": &request.Task, "--task-file": &taskFile, "--timeout": new(string),
		"--authorized": &request.Authorization,
	}
	for index := 1; index < len(args); index += 2 {
		if index+1 >= len(args) || args[index+1] == "" {
			return request, "", false
		}
		name, value := args[index], args[index+1]
		if name != "--task" && strings.HasPrefix(value, "-") {
			return request, "", false
		}
		if name == "--ref" {
			request.References = append(request.References, value)
			continue
		}
		target, known := single[name]
		if !known || *target != "" {
			return request, "", false
		}
		*target = value
	}
	if request.Pipeline == "" || request.Stage == "" || (request.Task == "") == (taskFile == "") {
		return request, "", false
	}
	if write := request.Access == delegation.Write; write != (request.Authorization != "") || write && !delegation.ValidAuthorization(request.Authorization) {
		return request, "", false
	}
	if value := *single["--timeout"]; value != "" {
		minutes, err := strconv.Atoi(value)
		if err != nil || minutes < 1 || minutes > delegation.MaxTimeoutMinutes {
			return request, "", false
		}
		request.Timeout = time.Duration(minutes) * time.Minute
	}
	return request, taskFile, true
}
