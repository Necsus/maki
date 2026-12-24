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
			Description: "Create or replace an entire text file. Use create for a new file and replace for an existing file. Does not create directories. Within the automatic scope, writes proceed without confirmation. Call write on its own, then respond without making any further calls.",
			Parameters: map[string]ToolParameter{
				"path":      {Type: "string", Description: "Text file with or without an extension in an existing directory. Use a path relative to the launch directory or an absolute path for an exception."},
				"operation": {Type: "string", Description: "create to create without overwriting, or replace to replace an existing file in full."},
				"content":   {Type: "string", Description: "Entire file contents as UTF-8 without NUL bytes. An empty string produces an empty file."},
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
