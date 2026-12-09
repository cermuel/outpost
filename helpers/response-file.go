package helpers

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/cermuel/outpost/dto"
)

const (
	MaxResponseFileBytes = 10 << 20
	MaxFilesPerField     = 10
	maxFileName          = 200
)

type schemaFields struct {
	Fields []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"fields"`
}

func FileFieldIDs(schema json.RawMessage) map[string]bool {
	var s schemaFields
	_ = json.Unmarshal(schema, &s)
	ids := map[string]bool{}
	for _, f := range s.Fields {
		if f.Type == "file" {
			ids[f.ID] = true
		}
	}
	return ids
}

func AnswerFileRefs(answers json.RawMessage, fileFields map[string]bool) ([]dto.FileRef, bool) {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(answers, &all); err != nil {
		return nil, false
	}
	var refs []dto.FileRef
	for fieldID := range fileFields {
		raw, ok := all[fieldID]
		if !ok || string(raw) == "null" {
			continue
		}
		var files []dto.FileAnswer
		if err := json.Unmarshal(raw, &files); err != nil {
			return nil, false
		}
		for _, f := range files {
			refs = append(refs, dto.FileRef{FieldID: fieldID, FileID: f.ID})
		}
	}
	return refs, true
}

func SafeFileName(name string) string {
	name = strings.TrimSpace(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	if name == "" || name == "." || name == "/" {
		return "file"
	}
	for utf8.RuneCountInString(name) > maxFileName {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return name
}

func FileMime(declared string, data []byte) string {
	detected := http.DetectContentType(data)
	if detected != "application/octet-stream" && !strings.HasPrefix(detected, "text/plain") {
		return detected
	}
	if declared != "" && len(declared) <= 100 {
		return declared
	}
	return detected
}
