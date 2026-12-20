# WI-031 — Converser avec Claude par l’API Anthropic

## Objectif

Lancer `maki -provider anthropic -model IDENTIFIANT` avec une clé de la Console Anthropic et recevoir une réponse en flux, sans dépendre de Claude Code ni d’un abonnement Claude.

## Périmètre

Indépendant du WI-030. Proposition à approuver avant de modifier l’authentification : lire `ANTHROPIC_API_KEY` dans l’environnement pour un espace de travail déterminé. Aucune modification du compte ou de sa facturation.

- Raccorder `anthropic` à [`provider.New`](../../internal/provider/provider.go), aux arguments et à l’aide. Afficher « Anthropic (API) ». Exiger `-model` jusqu’au WI-032.
- Parcourir le [catalogue paginé](https://platform.claude.com/docs/en/api/models/list) `GET /v1/models`. Vérifier l’identifiant exact sans génération. Avec `-model '?'`, indiquer les identifiants disponibles.
- Adapter [`agent.Prompt`](../../internal/agent/agent.go) à [Messages](https://platform.claude.com/docs/en/api/messages/create) : `POST /v1/messages`, `stream: true`, instructions non vides dans `system`, rôles et ordre conservés dans `messages`. Documenter le plafond `max_tokens` retenu et respecter la limite du modèle.
- Expliquer dans le README et le [guide](../../GUIDE.md) les prérequis, les traces et les coûts. Les [crédits API inclus dans certains forfaits](https://platform.claude.com/docs/en/about-claude/api-credits-for-subscribers) peuvent couvrir l’usage de l’organisation liée. Leur présence et l’absence de frais supplémentaires ne sont pas garanties par Maki.

## Contraintes

- Suivre le [contrat HTTP](https://platform.claude.com/docs/en/api/overview) avec une version explicite. Restreindre l’envoi de la clé à `https://api.anthropic.com`, refuser les redirections. Aucun secret dans les arguments, l’état, les traces ou les erreurs. Aucun accès aux sessions Claude.ai ou Claude Code.
- Décoder le [flux SSE Messages](https://platform.claude.com/docs/en/build-with-claude/streaming) séparément de Responses. Écrire uniquement les fragments de texte dans l’ordre. Ne pas afficher les blocs de réflexion, exécuter d’outil ou relancer automatiquement la requête.
- Pour ce parcours texte, attendre `message_stop` avec `stop_reason: end_turn`. Signaler les [autres motifs d’arrêt](https://platform.claude.com/docs/en/build-with-claude/handling-stop-reasons), notamment troncature et refus. Propager les erreurs HTTP, SSE et d’écriture, même après du texte. Ne jamais mémoriser un tour incomplet.
- Pour `agent.Usage`, compter en entrée les tokens hors cache, écrits et lus, sans double comptage. Seuls les [tokens lus](https://platform.claude.com/docs/en/build-with-claude/prompt-caching#tracking-cache-performance) sont réutilisés. Ne pas sommer les compteurs cumulés de sortie. Garder les mesures inconnues distinctes de zéro. Ne pas activer de politique de cache payante.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec transport simulé et clé factice uniquement.

- Vérifier l’absence d’appel sans clé, les en-têtes, la pagination bornée, un curseur répété, un modèle absent, une redirection et les erreurs d’accès, de crédit et de débit. Aucune fuite de clé, même avec `-debug`.
- Comparer les requêtes de deux tours interactifs, du premier après `/clear` et de deux lignes redirigées. Vérifier l’absence de `system` et d’historique pour ces lignes.
- Bloquer le deuxième fragment jusqu’à l’écriture du premier. Couvrir plusieurs blocs, `ping`, erreur en flux, fin manquante, limite de sortie, refus, annulation et erreur d’écriture. Vérifier l’état du contexte.
- Avec 10 tokens hors cache, 20 écrits et 70 lus, attendre 100 en entrée et 70 réutilisés. Avec deux valeurs cumulées de sortie de 3 puis 8, attendre 8. Tester aussi les mesures absentes.

## Acceptation fonctionnelle — Auteur de Maki

- Sans clé, lancer `maki -provider anthropic -model '?'` : Maki nomme la variable attendue sans ouvrir de navigateur. Avec un accès autorisé, la même commande indique les modèles sans génération.
- Si tu acceptes le coût API, lancer la commande avec un identifiant proposé et demander un texte long non sensible : « Anthropic (API) » et le modèle sont visibles, la réponse progresse et `/context` montre le tour terminé.
- Interrompre la réponse suivante avec `Échap` : le tour interrompu est absent de `/context`. Une interruption n’annule pas nécessairement les frais déjà engagés.
- Consulter l’usage dans la Console de l’organisation : vérifier l’imputation à l’API sans conclure du seul libellé de Maki que des crédits inclus ont été utilisés.
