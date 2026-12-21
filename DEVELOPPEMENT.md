# Développer Maki

[Cadrage du projet](CADRAGE.md) · [Lancement depuis les sources](README.md#lancer-depuis-les-sources) · [Tests](README.md#tests) · [Publication d’une version](RELEASE.md)

## Organisation du code

| Répertoire | Rôle |
| --- | --- |
| [`cmd/maki`](cmd/maki) | Lit les arguments et assemble le fournisseur, le moteur et le terminal. |
| [`internal/agent`](internal/agent) | Prépare les messages et construit le contexte suivant après une réponse réussie. |
| [`internal/provider`](internal/provider) | Adapte les appels à Ollama, oMLX et OpenAI et décode les réponses en flux. |
| [`internal/ui`](internal/ui) | Gère le mode texte et l’interface plein écran avec Bubble Tea, Bubbles et Lip Gloss. |
| [`internal/version`](internal/version) | Identifie le binaire et compare les versions stables. |
| [`internal/update`](internal/update) | Vérifie les releases, installe une version signée et restaure le binaire précédent. |

## Ajouter un fournisseur

Implémente [`provider.Catalog`](internal/provider/provider.go), qui étend [`agent.Provider`](internal/agent/agent.go) avec `ListModels`. Raccorde le fournisseur dans `provider.New`, puis complète les [arguments](cmd/maki/main.go) et les [choix du menu](internal/ui/selection.go). Le fournisseur vérifie le modèle, gère son authentification et traduit ses erreurs.

Pour le protocole Responses, réutilise [`responses.NewRequest` et `responses.ReadStream`](internal/provider/responses/responses.go) comme dans [Ollama](internal/provider/ollama.go). Pour un autre protocole, adapte séparément les instructions et les messages du `Prompt`, puis décode le flux dans `Chat` et écris les fragments dans l’`io.Writer` reçu. Propage les erreurs d’écriture et attends la confirmation de fin du protocole avant de signaler le succès. Dans `agent.Usage`, laisse à `nil` les mesures absentes.

Avec un transport simulé, vérifie que le premier fragment est écrit avant la livraison du suivant. Si tu modifies les dépendances, synchronise `go.mod` et `go.sum` avec `go mod tidy`.
