# WI-051 — Converser via OpenRouter

## Objectif

Lancer `maki -provider openrouter -model AUTEUR/MODELE` et interroger un modèle choisi dans le catalogue du compte, sans installer le client du fournisseur qui exécute l’inférence.

## Périmètre

Proposition à approuver avant de modifier l’authentification : lire `OPENROUTER_API_KEY` dans l’environnement. Aucun changement de compte, de facturation ou de préférences de routage.

- Raccorder `openrouter` à [`provider.New`](../../internal/provider/provider.go), aux arguments et à l’aide. Afficher « OpenRouter ». Exiger `-model` jusqu’au WI-053.
- Lire le [catalogue filtré du compte](https://openrouter.ai/docs/api/api-reference/models/list-models-filtered-by-user-provider-preferences-privacy-settings-and-guardrails) avec `GET https://openrouter.ai/api/v1/models/user`. Retenir les entrées acceptant et produisant du texte via Responses. Vérifier `data[].id` tel quel, y compris les barres obliques et suffixes. `-model '?'` indique les choix sans génération.
- Envoyer le tour à `POST https://openrouter.ai/api/v1/responses` en [flux sans état](https://openrouter.ai/docs/api/reference/responses/overview). Réutiliser [`responses.NewRequest` et `responses.ReadStream`](../../internal/provider/responses/responses.go).
- Documenter dans le README et le [guide](../../GUIDE.md) la clé, la syntaxe des identifiants, les coûts possibles et le [routage par OpenRouter](https://openrouter.ai/docs/guides/routing/provider-selection). Le modèle demandé et le prestataire qui traite le contexte sont deux informations distinctes.

## Contraintes

- Sans clé, échouer avant tout appel. Envoyer la clé uniquement dans `Authorization: Bearer` à `https://openrouter.ai`. Refuser les redirections et ignorer les URL du catalogue. Ni clé ni en-têtes dans les arguments, l’état, les traces ou les erreurs.
- Ne pas remplacer un catalogue filtré indisponible par la liste publique. Ne pas choisir automatiquement un routeur de modèles, ajouter de modèle de secours, activer d’outil distant ou rejouer une génération. Ne pas promettre un prestataire fixe si OpenRouter choisit la route.
- Distinguer clé refusée, crédits insuffisants, modèle ou route indisponible, limite de débit et interruption. Ne pas révéler l’erreur brute du prestataire.
- Respecter le [contexte de Maki](../../GUIDE.md#contexte-et-cache). Exiger `response.completed`. Les mesures absentes restent inconnues. Ne pas présenter le maximum théorique du modèle comme la fenêtre effective d’une route inconnue.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec transport simulé et clé factice uniquement.

- Simuler un catalogue mixte, vide, incomplet et volumineux. Vérifier le filtrage, la lecture bornée, l’identifiant exact envoyé et l’absence de génération pendant la vérification.
- Vérifier les destinations, l’absence d’appel sans clé et l’absence de fuite en cas de redirection ou d’erreur contenant la clé factice, même avec `-debug`. Couvrir refus HTTP et erreur en cours de flux sans second envoi.
- Comparer deux tours interactifs, le premier après `/clear` et deux lignes redirigées. Vérifier le premier fragment avant le suivant, les compteurs, l’annulation, la coupure et l’erreur d’écriture. Aucun tour incomplet dans le contexte.

## Acceptation fonctionnelle — Auteur de Maki

- Sans clé, lancer `maki -provider openrouter -model '?'` : Maki nomme `OPENROUTER_API_KEY`. Avec un accès autorisé, la commande propose des identifiants sans génération.
- Sélectionner un identifiant absent : Maki refuse le lancement sans choisir de remplaçant.
- Si tu acceptes le routage et le coût, lancer la commande avec un identifiant proposé et poser une question non sensible en plein écran : le modèle exact apparaît, le texte progresse et `/context` montre le tour terminé.
- Consulter l’activité OpenRouter : comparer le modèle demandé, le prestataire indiqué et le coût constaté. La trace de Maki seule ne prouve pas le routage interne.
