package agent

import (
	"context"
	"errors"
	"strings"
)

const (
	editName    = "edit"
	editApplied = "Edit applied."
)

var (
	errEditArguments = errors.New("edit denied: invalid path or text")
	errEditNoMatch   = errors.New("edit denied: source text not found")
	errEditAmbiguous = errors.New("edit denied: multiple occurrences of the source text")
)

type editRequest struct {
	path, oldText, newText string
}

func editDefinition() Tool {
	root, err := captureReadRoot()
	tool := Tool{
		ToolDefinition: ToolDefinition{
			Name:        editName,
			Description: "Replace a literal passage in an existing text file, with or without an extension. The source text must occur exactly once. Within the automatic scope, the file is modified without confirmation. Call edit on its own, then respond without making any further calls.",
			Parameters: map[string]ToolParameter{
				"path":     {Type: "string", Description: "Path relative to the launch directory, or an absolute path for an exception. No symbolic links or .. traversal."},
				"old_text": {Type: "string", Description: "Nonempty source text to match exactly, including line endings."},
				"new_text": {Type: "string", Description: "Literal replacement. Use an empty string to remove the passage."},
			},
		},
		mutate: func(ctx context.Context, args map[string]any, authorize ToolAuthorize) (MutationResult, error) {
			return runScopedEdit(ctx, root, args, authorize)
		},
	}
	if !editSupported {
		tool.Unavailable = "edit is not supported on this platform"
	} else if err != nil {
		tool.Unavailable = "launch directory inaccessible"
	}
	return tool
}

func runScopedEdit(ctx context.Context, launch readRoot, args map[string]any, authorize ToolAuthorize) (MutationResult, error) {
	request := editRequest{args["path"].(string), args["old_text"].(string), args["new_text"].(string)}
	preview, err := request.preview()
	if err != nil {
		return MutationResult{}, err
	}
	const warning = "Allow a local read followed by the edit shown above without a second confirmation. Only the status may be sent to the model."
	scope := ToolScope{Tool: editName, Path: request.path, OldText: request.oldText, NewText: request.newText}
	return runScopedMutation(ctx, launch, scope, warning, authorize, func(root readRoot, path string, exception bool) (MutationResult, error) {
		return replaceTextFile(ctx, root, path, exception, editApplied, func(text string) (string, string, error) {
			updated, err := request.replace(text)
			return updated, preview, err
		})
	})
}

func (r editRequest) preview() (string, error) {
	if !validToolPath(r.path) || r.path == "." || r.path == "/" || r.oldText == "" {
		return "", errEditArguments
	}
	if !mutationText(r.oldText) || !mutationText(r.newText) {
		return "", errEditArguments
	}
	return mutationPreview(r.oldText, r.newText, false)
}

func (r editRequest) replace(text string) (string, error) {
	if !mutationText(text) {
		return "", errMutationText
	}
	start := strings.Index(text, r.oldText)
	if start < 0 {
		return "", errEditNoMatch
	}
	// Une occurrence chevauchante rend aussi la cible ambiguë.
	if strings.Contains(text[start+1:], r.oldText) {
		return "", errEditAmbiguous
	}
	if len(text)-len(r.oldText)+len(r.newText) > maxMutationFile {
		return "", errMutationLimit
	}
	return text[:start] + r.newText + text[start+len(r.oldText):], nil
}
