# WI-052 — Converser avec Mistral AI en Chat Completions

## Objectif

Lancer `maki -provider mistral -model IDENTIFIANT` et observer une réponse progressive au format Chat Completions. Isoler la traduction des messages et la lecture du flux que llama.cpp et vLLM pourront réutiliser.

## Périmètre

Propositions à confirmer avant implémentation : lire `MISTRAL_API_KEY` dans l’environnement et partager le traitement de Chat Completions sans modifier [`agent.Provider`](../../internal/agent/agent.go). Aucun accès à la session Vibe, changement de forfait ou nouvelle dépendance.

- Raccorder `mistral` à [`provider.New`](../../internal/provider/provider.go), aux arguments et à l’aide. Afficher « Mistral AI ». Exiger `-model` jusqu’au WI-053.
- Lire `GET https://api.mistral.ai/v1/models`. Retenir les [modèles du compte](https://docs.mistral.ai/api/endpoint/models) capables de conversation texte. Vérifier l’identifiant exact sans génération. `-model '?'` indique les choix.
- Envoyer le tour à `POST https://api.mistral.ai/v1/chat/completions` selon le [contrat Mistral](https://docs.mistral.ai/api/endpoint/chat). Réserver à cet adaptateur le catalogue, les identifiants, les erreurs et les particularités de contenu de Mistral.
- Décrire dans le README et le [guide](../../GUIDE.md) la clé, le coût API, les traces et la différence entre [usage API et usage de Vibe](https://docs.mistral.ai/vibe/code/cli/api-keys-profiles).

## Contraintes

- Sans clé, échouer avant le réseau. Envoyer la clé uniquement dans `Authorization: Bearer` à `https://api.mistral.ai`. Refuser les redirections. Ne jamais afficher ou mémoriser la clé. Distinguer accès refusé, crédit insuffisant, quota et modèle incompatible sans afficher le corps d’erreur brut.
- Pour Chat Completions, envoyer `model`, `stream: true` et `messages`. Placer les instructions non vides dans un seul premier message `system`, puis conserver rôles et ordre du prompt. Ne pas modifier le prompt ni ajouter de mémoire distante.
- Lire les événements SSE avec des limites de taille explicites. Écrire dans l’ordre le texte de `choices[0].delta.content`. Accepter les fragments de rôle sans texte, les commentaires et les événements de statistiques sans choix. Pour [Mistral](https://docs.mistral.ai/inference/conversations/chat-completion), traiter aussi les listes de blocs typés. Ne pas afficher la réflexion ni exécuter d’outil.
- Pour une réponse texte réussie, exiger `finish_reason: stop` et `data: [DONE]`. Signaler troncature, demande d’outil inattendue, erreur en flux ou fin prématurée. Propager annulation et erreur d’écriture. Aucun renvoi automatique ni repli vers Responses.
- Lire `usage` jusqu’à la fin sans sommer les compteurs cumulés. Préserver la distinction entre zéro et absence. Avec `-debug`, montrer le JSON transmis et les étapes du flux sans en-têtes ni contenu interne.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec transport simulé et clé factice uniquement.

- Vérifier les en-têtes, le catalogue mixte, la sélection exacte, les refus HTTP et l’absence de fuite, y compris après redirection ou en mode `-debug`.
- Comparer deux tours interactifs, le premier après `/clear` et deux lignes redirigées. Ces dernières doivent produire chacune un seul message `user`.
- Bloquer le deuxième fragment jusqu’à l’écriture du premier. Couvrir texte simple, blocs typés, statistiques finales seules, compteur nul ou absent, `length`, `[DONE]` sans motif, motif sans `[DONE]`, événement trop grand, coupure, annulation et erreur d’écriture. Aucun tour incomplet dans le contexte.
- Vérifier que les parcours Responses existants restent inchangés.

## Acceptation fonctionnelle — Auteur de Maki

- Sans clé, lancer `maki -provider mistral -model '?'` : Maki nomme `MISTRAL_API_KEY`. Avec une clé autorisée, la commande propose les identifiants de conversation sans génération.
- Si tu acceptes le coût API, utiliser l’un de ces modèles en plein écran et demander un texte long non sensible : « Mistral AI » et le modèle sont visibles, le texte apparaît progressivement et `/context` contient le tour terminé.
- Interrompre la réponse suivante avec `Échap` : le tour interrompu est absent de `/context`.
- Avec `-debug` et des données non sensibles, inspecter un envoi interactif : la trace montre `messages` avec `system` en tête, puis la fin du flux Chat Completions, sans clé.
