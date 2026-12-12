# Maki

Maki est un programme Go minimaliste pour discuter avec un modèle local via Ollama ou oMLX.

Le [cadrage du projet](CADRAGE.md) présente les objectifs d’apprentissage en ingénierie des agents et en Go.

## Démarrage

Maki fonctionne sous Windows, Linux et macOS avec Go 1.24+. Le serveur du fournisseur choisi doit déjà être démarré sur la machine.

### Ollama (par défaut)

Sans `-provider`, Maki utilise `-provider ollama`. Si nécessaire, lance `ollama serve` dans un terminal séparé.

Depuis le dépôt, liste les modèles installés puis lance Maki avec le nom de celui que tu veux utiliser :

```powershell
ollama list
go run ./cmd/maki -model qwen3:4b
```

Remplace `qwen3:4b` par un modèle installé, ou installe cet exemple avec `ollama pull qwen3:4b`.

### oMLX (Mac Apple Silicon)

Remplace `NOM_DU_MODELE` par l’identifiant exact (`data[].id`) annoncé par ton serveur oMLX dans `http://127.0.0.1:8000/v1/models`.

```sh
go run ./cmd/maki -provider omlx -model NOM_DU_MODELE -history 2 -debug
```

Si ton serveur exige une clé, Maki lit `OMLX_API_KEY` dans l’environnement du processus et l’envoie uniquement à oMLX. Sans cette variable, Maki n’envoie pas d’en-tête d’autorisation.

### Conversation

Avant d’afficher `Toi :`, Maki vérifie le modèle auprès du fournisseur choisi (`127.0.0.1:11434/api/show` pour Ollama ou `127.0.0.1:8000/v1/models` pour oMLX, délai de 5 secondes). Si le modèle est absent ou si la vérification échoue, Maki affiche une erreur et quitte sans télécharger de modèle ni changer de fournisseur.

À l’invite `Toi :`, saisis un message et appuie sur Entrée. Tape `/quit` pour quitter. Maki n’enregistre pas la conversation sur disque.

## Régler l’historique

`-history N` conserve les `N` derniers échanges complets (question et réponse) en mémoire, en plus de la question en cours. Par défaut, `N` vaut 10. Avec `-history 0`, chaque requête contient uniquement la question en cours. Les valeurs négatives sont refusées.

## Voir les échanges HTTP

```powershell
go run ./cmd/maki -model qwen3:4b -history 2 -debug
```

`-debug` affiche sur la sortie d’erreur la méthode, l’URL, le JSON envoyé et le statut HTTP, sans les en-têtes. Il affiche aussi le JSON reçu pour `/api/chat` et les réponses réussies d’oMLX. Maki n’enregistre pas ces traces. Ne les partage pas si elles contiennent des données sensibles.

Avec l’exemple ci-dessus, à la quatrième question, `messages` doit contenir les échanges 2 et 3 puis la question 4, soit cinq messages.

Dans un terminal compatible ANSI, le texte du debug apparaît en cyan et les réponses de Maki en vert. Maki n’ajoute pas de codes couleur aux sorties redirigées ni lorsque `NO_COLOR` est défini.

## Organisation du code

- [`cmd/maki`](cmd/maki) lit les arguments et assemble le fournisseur, le moteur et le terminal.
- [`internal/agent`](internal/agent) gère les tours de conversation et l’historique. Il définit l’interface `Provider` dont il a besoin, sans dépendre de HTTP ni du terminal.
- [`internal/provider`](internal/provider) traduit les appels de cette interface en requêtes HTTP pour Ollama ou oMLX.
- [`internal/ui`](internal/ui) gère la saisie, `/quit`, l’affichage et les couleurs du terminal.

## Tests

`go test ./...` vérifie les conversations avec un fournisseur simulé et les protocoles HTTP avec des réponses simulées, sans terminal interactif, serveur local ni clé réelle.

Licence : [MIT](LICENSE).
