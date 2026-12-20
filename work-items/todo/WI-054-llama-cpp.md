# WI-054 — Converser avec llama.cpp via llama-server

## Objectif

Utiliser `maki -provider llama-cpp -model IDENTIFIANT` avec un modèle déjà servi par `llama-server`, sans passer par Ollama ni par un service distant.

## Périmètre

Prérequis : traitement de Chat Completions du WI-052 disponible. Proposition à confirmer avant implémentation : contacter `http://127.0.0.1:8080` et accepter une clé facultative `LLAMA_CPP_API_KEY` après accord sur l’authentification.

- Raccorder `llama-cpp` à [`provider.New`](../../internal/provider/provider.go), aux arguments et à l’aide. Afficher « llama.cpp ». Exiger `-model` jusqu’au WI-056.
- Lire `GET /v1/models` du [serveur llama.cpp](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md). Utiliser l’identifiant exact `data[].id`, y compris un alias déclaré par le serveur. `-model '?'` indique les choix sans génération. Ne pas déduire le nom du modèle d’un chemin de fichier.
- Envoyer le tour à `POST /v1/chat/completions` en flux. Réutiliser la traduction du prompt et la lecture SSE du WI-052. Demander les compteurs si le serveur les prend en charge.
- Documenter dans le README et le [guide](../../GUIDE.md) le serveur attendu, le port, la clé facultative, la sélection par alias et le besoin d’un modèle avec un gabarit de conversation compatible.

## Contraintes

- Maki ne lance pas `llama-server`, ne télécharge pas de fichier GGUF et ne pilote pas le chargement ou le déchargement des modèles. Aucun accès au système de fichiers du modèle.
- Sans clé, omettre `Authorization`. Si elle est configurée, envoyer uniquement la clé dédiée en `Bearer` à la destination prévue. Refuser les redirections. Ne jamais emprunter une clé OpenAI, oMLX ou vLLM ni afficher une clé dans les traces ou les erreurs.
- Distinguer serveur inaccessible, modèle en cours de chargement, clé refusée, modèle absent et erreur de gabarit lorsque le serveur le permet. Ne jamais chercher un autre port, appeler `/completion` ou renvoyer le prompt à un autre fournisseur.
- Préserver les [règles du contexte](../../GUIDE.md#contexte-et-cache). Une limite d’entraînement ne donne pas la fenêtre réellement allouée. Sans mesure fiable, laisser la fenêtre inconnue. Une réponse complète reste valide sans statistiques.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec transport simulé, sans processus serveur, port ouvert, modèle ou clé réelle.

- Simuler un alias, des métadonnées absentes, un catalogue vide, un identifiant inconnu, une erreur de chargement et un gabarit incompatible. Vérifier l’absence de génération pendant la vérification.
- Contrôler l’origine, la clé facultative, le refus des redirections et l’absence de secret dans `-debug`. Vérifier qu’aucune clé d’un autre service n’est utilisée.
- Comparer deux tours, le premier après `/clear` et deux lignes redirigées. Vérifier le premier fragment avant le suivant, les statistiques facultatives, l’erreur d’écriture, la coupure et l’annulation sans mémoriser le tour incomplet.

## Acceptation fonctionnelle — Auteur de Maki

- Avec un `llama-server` déjà accessible, lancer `maki -provider llama-cpp -model '?'` : Maki indique l’identifiant servi, notamment l’alias si le serveur en déclare un.
- Relancer avec cet identifiant et demander un texte long en plein écran : « llama.cpp » et le modèle sont affichés, le texte progresse et `/context` contient le tour terminé.
- Interrompre la réponse suivante avec `Échap` : le tour interrompu est absent de `/context`.
- Utiliser un identifiant inexistant : Maki refuse le lancement sans choisir le premier modèle ni lancer de téléchargement.
