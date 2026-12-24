package agent

import (
	"context"
	"errors"
)

const (
	writeName    = "write"
	writeCreate  = "create"
	writeReplace = "replace"
	writeCreated = "File created."
	writeApplied = "File replaced."
)

var errWriteArguments = errors.New("write denied: invalid path, operation, or content")

func writeDefinition() Tool {
	root, err := captureReadRoot()
	tool := Tool{
		ToolDefinition: ToolDefinition{
			Name:        writeName,
			Description: "Write a whole text file in an existing directory. Call alone, then answer without further calls.",
			Parameters: map[string]ToolParameter{
				"path":      {Type: "string", Description: filePathDescription},
				"operation": {Type: "string", Description: "create for a new file, replace for an existing one."},
				"content":   {Type: "string", Description: "Full UTF-8 content, possibly empty, without NUL."},
			},
		},
		mutate: func(ctx context.Context, args map[string]any, authorize ToolAuthorize) (MutationResult, error) {
			return runScopedWrite(ctx, root, args, authorize)
		},
	}
	if !editSupported {
		tool.Unavailable = "write is not supported on this platform"
	} else if err != nil {
		tool.Unavailable = "launch directory inaccessible"
	}
	return tool
}

func runScopedWrite(ctx context.Context, launch readRoot, args map[string]any, authorize ToolAuthorize) (MutationResult, error) {
	path, operation, content := args["path"].(string), args["operation"].(string), args["content"].(string)
	if !validToolPath(path) || path == "." || path == "/" || operation != writeCreate && operation != writeReplace || !mutationText(content) {
		return MutationResult{}, errWriteArguments
	}
	preview, err := mutationPreview("", content, true)
	if err != nil {
		return MutationResult{}, err
	}
	scope := ToolScope{Tool: writeName, Path: path, Operation: operation, NewText: content}
	warning := "Allow creation of this file without overwriting an existing entry. Only the status may be sent to the model."
	if operation == writeReplace {
		warning = "Allow a local read followed by a full replacement with this content. Only the status may be sent to the model."
	}
	return runScopedMutation(ctx, launch, scope, warning, authorize, func(root readRoot, target string, exception bool) (MutationResult, error) {
		if operation == writeCreate {
			return createTextFile(ctx, root, target, content, preview, exception)
		}
		return replaceTextFile(ctx, root, target, exception, writeApplied, func(before string) (string, string, error) {
			if !mutationText(before) {
				return "", "", errMutationText
			}
			if before == content {
				return before, "", nil
			}
			preview, err := mutationPreview(before, content, false)
			return content, preview, err
		})
	})
}
