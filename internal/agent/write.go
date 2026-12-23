package agent

import (
	"context"
	"errors"
)

const (
	writeName    = "write"
	writeCreate  = "create"
	writeReplace = "replace"
	writeCreated = "Fichier créé."
	writeApplied = "Fichier réécrit."
)

var errWriteArguments = errors.New("write refusé : chemin, opération ou contenu invalide")

func writeDefinition() Tool {
	root, err := captureReadRoot()
	tool := Tool{
		ToolDefinition: ToolDefinition{
			Name:        writeName,
			Description: "Créer ou réécrire un fichier texte entier. create exige une cible absente et replace une cible existante. Ne crée pas de dossier. Dans le périmètre automatique, écrit sans confirmation. Demande write seul et réponds sans autre appel après son résultat.",
			Parameters: map[string]ToolParameter{
				"path":      {Type: "string", Description: "Fichier texte avec ou sans extension, dans un dossier existant. Chemin relatif au lancement, ou absolu pour une exception."},
				"operation": {Type: "string", Description: "create pour créer sans écraser, replace pour remplacer intégralement un fichier existant."},
				"content":   {Type: "string", Description: "Contenu UTF-8 intégral, sans octet NUL. Une chaîne vide produit un fichier vide."},
			},
		},
		mutate: func(ctx context.Context, args map[string]any, authorize ToolAuthorize) (MutationResult, error) {
			return runScopedWrite(ctx, root, args, authorize)
		},
	}
	if !editSupported {
		tool.Unavailable = "plateforme sans prise en charge de write"
	} else if err != nil {
		tool.Unavailable = "dossier de lancement inaccessible"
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
	warning := "Autoriser la création de ce fichier sans écrasement. Seul le statut est transmissible au modèle."
	if operation == writeReplace {
		warning = "Autoriser la lecture locale puis la réécriture complète avec ce contenu. Seul le statut est transmissible au modèle."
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
