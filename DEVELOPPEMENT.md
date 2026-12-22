# Développer Maki

[Cadrage du projet](CADRAGE.md) · [Lancement depuis les sources](README.md#lancer-depuis-les-sources) · [Tests](README.md#tests) · [Publication d’une version](RELEASE.md)

## Organisation du code

| Répertoire | Rôle |
| --- | --- |
| [`cmd/maki`](cmd/maki) | Lit les arguments et assemble le fournisseur, le moteur et le terminal. |
| [`internal/agent`](internal/agent) | Prépare le contexte, sélectionne et exécute les outils autorisés, puis conserve les tours réussis. |
| [`internal/provider`](internal/provider) | Vérifie les modèles et adapte les requêtes et les flux des fournisseurs. |
| [`internal/ui`](internal/ui) | Gère le mode texte et l’interface plein écran avec Bubble Tea, Bubbles et Lip Gloss. |
| [`internal/version`](internal/version) | Identifie le binaire et compare les versions stables. |
| [`internal/update`](internal/update) | Vérifie les releases, installe une version signée et restaure le binaire précédent. |

## Ajouter un fournisseur

Implémente [`provider.Catalog`](internal/provider/provider.go), qui étend [`agent.Provider`](internal/agent/agent.go) avec `ListModels`. Raccorde le fournisseur dans `provider.New`, puis complète les [arguments](cmd/maki/main.go) et les [choix du menu](internal/ui/selection.go). Le fournisseur gère la connexion, choisit la route et traduit ses erreurs. Il ne valide pas les arguments et n’exécute aucun outil.

`CheckModel` vérifie le modèle et renvoie en un seul appel la disponibilité des outils sur sa route et, si elle est connue, la fenêtre statique. Un modèle choisi dans un catalogue est vérifié au premier envoi, pas lors de `/tools` ou `/context`. Une capacité d’outils inconnue laisse la conversation utilisable sans outils. Si le fournisseur connaît seulement la fenêtre du modèle chargé, il peut l’interroger via `ContextWindow` après un tour réussi.

Pour Responses, réutilise [`responses.NewRequest`](internal/provider/responses/request.go) pour encoder les définitions et les échanges ordonnés et [`responses.ReadStream`](internal/provider/responses/responses.go) pour lire le flux. L’adaptateur distingue un appel confirmé d’un flux incomplet ou d’un fragment de texte qui ressemble à un appel. Propage les erreurs d’écriture et attends la confirmation de fin du protocole avant de signaler le succès. Dans `agent.Usage`, laisse à `nil` les mesures absentes. Chat Completions et Messages suivent le même contrat d’outils dans [`internal/provider/copilot`](internal/provider/copilot) en réutilisant [`responses.EncodeParameters`](internal/provider/responses/request.go).

Avec un transport simulé, vérifie que le premier fragment est écrit avant la livraison du suivant. Si tu modifies les dépendances, synchronise `go.mod` et `go.sum` avec `go mod tidy`.

## Ajouter un outil natif

1. Déclare un `agent.Tool` avec une `ToolDefinition` (nom unique, description, paramètres) et un traitement `Run`, puis ajoute-le à `NativeTools` dans [`internal/agent/tools.go`](internal/agent/tools.go). `/context` affiche le contrat sélectionné sans son enveloppe réseau. L’adaptateur encode les mêmes définitions dans le même ordre. Le harnais valide les appels contre les outils proposés à cette inférence. Il exige les paramètres `string` ou `integer` sauf les entiers ayant un `DefaultInt`, et refuse les clés supplémentaires. Il applique les défauts avant `Run`, sans réécrire les arguments de l’appel conservé dans le contexte.
2. Garde les restrictions de plateforme dans `Unavailable`, et les validations propres à l’outil et son autorisation dans le traitement avant l’accès aux données. Prends [`read`](internal/agent/read.go) comme exemple. Ne mets ni chemin de lancement ni décision de permission dans la définition envoyée au modèle. Le harnais conserve l’identifiant commun à l’appel et au résultat dans l’historique ; sur un envoi sans outils, il les transporte en texte sans les rejouer.
3. Avec un transport simulé, compare les définitions inspectées aux requêtes et vérifie que seul le bon traitement est appelé. [`TestToolCatalogInspectionAndDispatch`](internal/ui/tools_catalog_test.go) ajoute un outil au seul catalogue de test et utilise le même adaptateur Responses pour deux fournisseurs. Aucun fournisseur ne connaît le nom ni les paramètres de l’outil.

La politique de `read` ne dépend pas du fournisseur. Le répertoire de lancement fixe la racine des lectures. Une lecture valide est exécutée et transmise sans confirmation. `ToolExecution` donne au fil les arguments effectifs et le statut local sans y ajouter le résultat. Cette trace n’entre pas dans le contexte. Un changement de destinataire conserve le contexte, résultats et résumés compris.

Pour inspecter la disponibilité à la main, lance Maki avec `-tools NOM` sur un [couple compatible](GUIDE.md#observer-une-lecture). `/tools` doit indiquer l’outil activé et `/context` doit montrer sa définition une seule fois après la vérification du modèle. Après `/tools disable NOM`, la définition doit disparaître sans que les résultats précédents soient effacés.
