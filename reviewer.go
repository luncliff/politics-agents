package main

type reviewer struct{}

func (reviewer) name() string { return "reviewer" }

func (reviewer) prompt(h handoff) (string, error) {
	return encode("Review the request and input independently. Return only relevant concerns and limits.", handoff{Task: h.Task, Feedback: h.Feedback})
}
