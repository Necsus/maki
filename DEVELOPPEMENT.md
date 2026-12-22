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

## Ajouter un outil natif

1. Déclare un `agent.Tool` avec un nom unique, une description, ses paramètres et son traitement `Run`, puis ajoute-le à `NativeTools` dans [`internal/agent/tools.go`](internal/agent/tools.go). Le catalogue génère la définition et valide les arguments à partir des mêmes paramètres : ils sont tous requis, de type `string` ou `integer`, et aucune clé supplémentaire n’est acceptée. Prends [`read`](internal/agent/read.go) comme exemple pour les vérifications propres à l’outil.
2. Garde les restrictions de plateforme dans `Unavailable`, et les validations métier et l’autorisation dans le traitement, avant l’accès aux données. Le catalogue ne donne aucune autorisation. Ne mets ni chemin de lancement ni décision de permission dans la définition envoyée au modèle. Réutilise les limites de disponibilité existantes sans élargir la compatibilité des fournisseurs.
3. Avec un transport simulé, compare la définition inspectée avec celle envoyée et vérifie que seul le bon traitement est appelé. Vérifie aussi qu’un nom inconnu, un outil désactivé et des arguments non conformes n’atteignent pas `Run`. [`TestToolCatalogInspectionAndDispatch`](internal/ui/tools_catalog_test.go) utilise un outil fictif réservé aux tests.

Pour inspecter la disponibilité à la main, lance Maki avec `-tools NOM` sur un [couple compatible](GUIDE.md#autoriser-une-lecture-dessai). `/tools` doit indiquer l’outil activé et `/context` doit montrer sa définition une seule fois après la vérification du modèle. Après `/tools disable NOM`, la définition doit disparaître sans que les résultats précédents soient effacés.
