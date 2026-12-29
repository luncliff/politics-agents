package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type orchestrator struct {
	roles []string
}

type decision struct {
	Done     *bool    `json:"done"`
	Roles    []string `json:"roles"`
	Feedback string   `json:"feedback"`
}

func (orchestrator) name() string { return "orchestrator" }

func (o orchestrator) prompt(h handoff) (string, error) {
	phase := "Choose only the roles needed for this request. Set done to false. Give neutral tasks, not conclusions."
	if h.Draft != "" || h.Validation != "" {
		phase = `Evaluate only answer as the requested deliverable. If it meets the request, return {"done":true,"roles":[],"feedback":""} now. Otherwise give specific feedback.`
		if h.Validation != "" {
			phase = "The draft failed host validation. Set done to false. Request a correction without changing the JSON contract."
		}
		h.Feedback = ""
	}
	return encode(phase+` Return only JSON: {"done":false,"roles":[],"feedback":""}. roles is a subset of `+
		strings.Join(o.roles, ", ")+`. Use [] for editor-only work or completion. Do not request tools.`, h)
}

func (o orchestrator) parse(raw string, h handoff) (decision, error) {
	var d decision
	if err := json.Unmarshal([]byte(stripFence(raw)), &d); err != nil {
		return d, fmt.Errorf("orchestrator response: %w", err)
	}
	if d.Done == nil || d.Roles == nil {
		return d, errors.New("invalid orchestrator response")
	}
	for i, name := range d.Roles {
		if !slices.Contains(o.roles, name) || slices.Contains(d.Roles[:i], name) {
			return d, errors.New("invalid or duplicate role")
		}
	}
	if *d.Done {
		if h.Validation != "" {
			return d, fmt.Errorf("completion rejected: %s", h.Validation)
		}
		if h.Draft == "" || len(d.Roles) != 0 {
			return d, errors.New("premature or conflicting completion")
		}
	} else if h.Draft != "" && strings.TrimSpace(d.Feedback) == "" {
		return d, errors.New("missing revision instructions")
	}
	return d, nil
}
