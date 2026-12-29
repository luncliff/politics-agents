package main

type researcher struct{}

func (researcher) name() string { return "researcher" }

func (researcher) prompt(h handoff) (string, error) {
	return encode("Apply only the analytical criteria in guide. Return updated findings with evidence.", struct {
		Task     *assignment `json:"task"`
		Guide    string      `json:"guide,omitempty"`
		Feedback string      `json:"feedback,omitempty"`
	}{h.Task, h.Task.guide, h.Feedback})
}
