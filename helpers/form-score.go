package helpers

import (
	"encoding/json"

	"github.com/cermuel/outpost/dto"
)

type scoreOption struct {
	ID     string  `json:"id"`
	Points float64 `json:"points"`
}

type scoreField struct {
	logicField
	Scored  bool          `json:"scored"`
	Options []scoreOption `json:"options"`
}

func ScoreAnswers(schema, rawAnswers json.RawMessage) *dto.ResponseScore {
	var doc struct {
		Fields []scoreField `json:"fields"`
	}
	var answers map[string]any
	if json.Unmarshal(schema, &doc) != nil || json.Unmarshal(rawAnswers, &answers) != nil {
		return nil
	}

	logic := make([]logicField, len(doc.Fields))
	for i, f := range doc.Fields {
		logic[i] = f.logicField
	}
	shown := visibleFieldIDs(logic, answers)

	var result dto.ResponseScore
	scored := false
	for _, f := range doc.Fields {
		if !f.Scored || !isChoiceField(f.Type) {
			continue
		}
		scored = true
		result.Max += maxPoints(f)
		if shown[f.ID] {
			result.Score += pickedPoints(f, answers[f.ID])
		}
	}
	if !scored {
		return nil
	}
	return &result
}

func pickedPoints(f scoreField, answer any) float64 {
	picked, ok := answer.([]any)
	if !ok {
		picked = []any{answer}
	}
	var sum float64
	for _, o := range f.Options {
		if listContains(picked, o.ID) {
			sum += o.Points
		}
	}
	return sum
}

func maxPoints(f scoreField) float64 {
	var best, sum float64
	for _, o := range f.Options {
		best = max(best, o.Points)
		sum += max(0, o.Points)
	}
	if f.Type == "multiple_choice" {
		return sum
	}
	return best
}
