package store

import (
	"strings"
	"unicode/utf8"
)

// Correction is a quote of what a person said and the agent's hypothesis of what it will do differently next.
// That the quote exists and that its interpretation is right are separate things. It is never a permission to act.
type Correction struct {
	SourceID string `json:"source_id" yaml:"source_id"`
	Quote    string `json:"quote,omitempty" yaml:"quote"`   // left out only in the bare form of a delivery (reflectBare): a
	Action   string `json:"action,omitempty" yaml:"action"` // valid correction has both, and an empty string read as empty words
}

func (c Correction) Valid() bool {
	return textTrace.MatchString(c.SourceID) && strings.TrimSpace(c.Quote) != "" && strings.TrimSpace(c.Action) != "" &&
		len(c.Quote) <= 400 && len(c.Action) <= 400 && utf8.ValidString(c.Quote) && utf8.ValidString(c.Action)
}

type CorrectionStats struct {
	Delivered     int `json:"delivered"`
	Followed      int `json:"followed"`
	Repeated      int `json:"repeated"`
	NotApplicable int `json:"not_applicable"`
	Unknown       int `json:"unknown"`
	// Of Unknown, what the agent said of the lesson itself (the assessment's result). Unknown is not an observed failure: it is a
	// correction whose behaviour the agent did not record. These two keep the agent's own words beside it. A result that is
	// neither (unknown, harmful) is counted in Unknown only. Each key is left out of the JSON when it is 0, so a reply
	// that carries the counts is the same size as before when there is nothing to break down.
	UnknownHelpful int `json:"unknown_helpful,omitempty"`
	UnknownUnused  int `json:"unknown_unused,omitempty"`
	Pending        int `json:"pending"`
}

func validCorrectionResult(s string) bool {
	return s == "" || s == "followed" || s == "repeated" || s == "not_applicable" || s == "unknown"
}
