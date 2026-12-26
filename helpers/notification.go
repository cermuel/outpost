package helpers

import (
	"strings"
	"uuid"
)

// FormTitle flattens a title to one line so it is safe in an email subject.
func FormTitle(title string) string {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		return "Untitled form"
	}
	return title
}

func FormPath(formId uuid.UUID) string {
	return "/forms/" + formId.String()
}

func WorkflowRunsPath(formId, workflowId uuid.UUID) string {
	return FormPath(formId) + "/workflows/" + workflowId.String() + "?tab=runs"
}
