package agent

import (
	"context"
	"errors"
	"strings"
)

const (
	editName    = "edit"
	editApplied = "Modification appliquée."
)

var (
	errEditArguments = errors.New("edit refusé : chemin ou textes invalides")
	errEditNoMatch   = errors.New("edit refusé : aucune occurrence du texte source")
	errEditAmbiguous = errors.New("edit refusé : plusieurs occurrences du texte source")
)

type editRequest struct {
	path, oldText, newText string
}

func editDefinition() Tool {
	root, err := captureReadRoot()
	tool := Tool{
		ToolDefinition: ToolDefinition{
			Name:        editName,
			Description: "Remplacer un passage littéral dans un fichier texte existant, avec ou sans extension. Le texte source doit apparaître exactement une fois. Dans le périmètre automatique, le fichier est modifié sans confirmation. Demande edit seul et réponds sans autre appel après son résultat.",
			Parameters: map[string]ToolParameter{
				"path":     {Type: "string", Description: "Chemin relatif au dossier de lancement, ou absolu pour une exception. Ni lien ni remontée par .."},
				"old_text": {Type: "string", Description: "Texte source non vide, à recopier exactement, fins de ligne comprises."},
				"new_text": {Type: "string", Description: "Remplacement littéral, vide pour retirer le passage."},
			},
		},
		mutate: func(ctx context.Context, args map[string]any, authorize ToolAuthorize) (MutationResult, error) {
			return runScopedEdit(ctx, root, args, authorize)
		},
	}
	if !editSupported {
		tool.Unavailable = "plateforme sans prise en charge de edit"
	} else if err != nil {
		tool.Unavailable = "dossier de lancement inaccessible"
	}
	return tool
}

func runScopedEdit(ctx context.Context, launch readRoot, args map[string]any, authorize ToolAuthorize) (MutationResult, error) {
	request := editRequest{args["path"].(string), args["old_text"].(string), args["new_text"].(string)}
	preview, err := request.preview()
	if err != nil {
		return MutationResult{}, err
	}
	const warning = "Autoriser la lecture locale puis l’écriture ci-dessus sans seconde confirmation. Seul le statut est transmissible au modèle."
	scope := ToolScope{Tool: editName, Path: request.path, OldText: request.oldText, NewText: request.newText}
	return runScopedMutation(ctx, launch, scope, warning, authorize, func(root readRoot, path string, exception bool) (MutationResult, error) {
		return replaceTextFile(ctx, root, path, exception, editApplied, func(text string) (string, string, error) {
			updated, err := request.replace(text)
			return updated, preview, err
		})
	})
}

func (r editRequest) preview() (string, error) {
	if !validToolPath(r.path) || r.path == "." || r.oldText == "" {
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
