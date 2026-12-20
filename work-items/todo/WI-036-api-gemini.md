# WI-036 — Converser avec Gemini par clé API

## Objectif

Lancer `maki -provider gemini -model IDENTIFIANT` et recevoir une réponse en flux via la Gemini Developer API. Permettre l’usage des crédits éligibles d’un abonnement Google AI sans confondre ces crédits avec le quota direct du forfait.

## Périmètre

Proposition à approuver avant de modifier l’authentification : lire `GEMINI_API_KEY` dans l’environnement. Aucun abonnement requis. Ne pas configurer le projet Google, activer la facturation ni réclamer de crédits. Vertex AI et l’accès direct au forfait (WI-038) sont exclus.

- Raccorder `gemini` à [`provider.New`](../../internal/provider/provider.go), aux arguments et à l’aide. Afficher « Gemini (API) ». Exiger `-model` jusqu’au WI-037.
- Parcourir le [catalogue paginé](https://aistudio.google.com/api-reference/models/list-models) `GET /v1beta/models`. Retenir les modèles de conversation texte compatibles avec `generateContent`. Présenter `models/IDENTIFIANT` sous la forme `IDENTIFIANT` et vérifier ce nom exact sans génération. `-model '?'` indique les choix disponibles.
- Adapter [`agent.Prompt`](../../internal/agent/agent.go) à [GenerateContent](https://aistudio.google.com/api-reference/generate-content) : instructions non vides dans `systemInstruction`, messages ordonnés dans `contents`, rôles `user` et `model` pour l’utilisateur et l’assistant. Utiliser `POST /v1beta/models/{model}:streamGenerateContent?alt=sse` sans historique distant géré par Maki.
- Documenter dans le README et le [guide](../../GUIDE.md) la clé, les quotas, le suivi du projet et les [conditions de traitement des données](https://aistudio.google.com/docs/terms). Expliquer comment les [crédits Google AI Pro ou Ultra](https://aistudio.google.com/docs/google-ai-plans#claim-api-credits) peuvent couvrir des appels API éligibles et pourquoi un dépassement peut être facturé.

## Contraintes

- Transmettre la clé uniquement dans l’en-tête `x-goog-api-key` à `https://generativelanguage.googleapis.com`. Refuser les redirections. Aucun secret dans les arguments, l’URL, l’état, les traces ou les erreurs. Sans clé, échouer avant tout appel. Ne pas chercher de session Google ou d’autre identifiant.
- Décoder le flux SSE distinct de Responses. Écrire dans l’ordre le texte d’un seul candidat, sans exposer de réflexion ni exécuter d’outil. Exiger une réponse textuelle avec `finishReason: STOP`. Signaler blocage du prompt, filtrage, troncature, coupure ou erreur d’écriture. Ne pas mémoriser de tour incomplet ni rejouer une génération.
- Distinguer clé refusée, modèle inaccessible, limite atteinte et erreur du service. Ne pas basculer vers l’abonnement. La présence au catalogue ne garantit ni accès ni gratuité.
- Lire `usageMetadata` sans sommer les compteurs cumulés. `promptTokenCount` inclut déjà `cachedContentTokenCount`. Distinguer les tokens du candidat des éventuels tokens de réflexion et documenter le calcul de la sortie. Conserver les mesures inconnues à `nil`.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec transport simulé et clé factice uniquement.

- Couvrir pagination, curseur répété, modèle incompatible, identifiant absent, clé manquante, redirection et refus HTTP. Vérifier les destinations et l’absence de fuite, même avec `-debug` et une erreur brute contenant la clé factice.
- Comparer les requêtes de deux tours interactifs, du premier après `/clear` et de deux lignes redirigées. Vérifier les rôles et l’absence d’instructions et d’historique pour chacune de ces lignes.
- Bloquer le deuxième fragment jusqu’à l’écriture du premier. Simuler plusieurs parties de texte, `STOP`, `MAX_TOKENS`, blocage sans candidat, interruption, erreur d’écriture et fin manquante. Vérifier le contexte et les mesures absentes, nulles ou répétées. Pour 100 tokens en entrée dont 60 en cache, attendre 100 en entrée et 60 réutilisés.

## Acceptation fonctionnelle — Auteur de Maki

- Sans clé, lancer `maki -provider gemini -model '?'` : Maki nomme `GEMINI_API_KEY` sans ouvrir de navigateur. Avec un accès autorisé, la même commande indique les modèles sans génération.
- Si tu acceptes la consommation du projet, relancer avec un identifiant proposé et demander un texte long non sensible : « Gemini (API) » et le modèle sont visibles, la réponse progresse et `/context` montre le tour terminé.
- Interrompre la réponse suivante avec `Échap` : le tour interrompu est absent de `/context`.
- Consulter l’usage du projet dans Google AI Studio : vérifier la consommation API. Le libellé de Maki ne prouve pas qu’un crédit de l’abonnement a couvert la requête.
