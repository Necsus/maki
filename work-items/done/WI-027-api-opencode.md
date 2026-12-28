# WI-027 — Converser avec OpenCode à l’usage

## Objectif

Utiliser les crédits d’un espace OpenCode depuis Maki avec `maki -provider opencode -model IDENTIFIANT`. Garder la construction du contexte et le traitement du flux dans Maki, sans installer OpenCode.

## Périmètre

Lire la clé de la Console dans `~/.maki/settings.json` sous l’entrée `opencode`, saisie dans un panneau masqué à la première sélection explicite ([WI-101](WI-101-cles-api-des-fournisseurs.md)). Aucun réglage de facturation à modifier.

- Raccorder `opencode` à [`provider.New`](../../internal/provider/provider.go), aux arguments et à l’aide. Afficher « OpenCode (à l’usage) ». Exiger temporairement `-model` jusqu’au WI-029. Le forfait Go relève du WI-028.
- Lire le [catalogue](https://opencode.ai/docs/console/api/models/) authentifié avec `GET https://opencode.ai/inference/v1/models`. Retenir les modèles de conversation texte payants utilisables par un client tiers. Vérifier l’identifiant exact sans génération. `-model '?'` permet de découvrir les identifiants retenus.
- Envoyer le tour à `POST https://opencode.ai/inference/openai/v1/responses`. La [passerelle pour les harnais tiers](https://opencode.ai/docs/console/harnesses/#base-urls) traduit les requêtes des modèles texte dont le protocole natif diffère. Réutiliser [`responses.NewRequest` et `responses.ReadStream`](../../internal/provider/responses/responses.go).
- Documenter dans le README et le [guide](../../GUIDE.md) la clé, les droits nécessaires, les crédits consommés, les données transmises et les limites des traces.

## Contraintes

- Envoyer la clé uniquement dans `Authorization: Bearer` à l’origine HTTPS prévue. Refuser les redirections. Ne jamais utiliser une URL fournie par le catalogue. Ni clé ni en-têtes dans les arguments, `state.json`, les traces ou les erreurs. Ne conserver la clé que dans `~/.maki/settings.json`. Ne pas lire les fichiers d’authentification d’OpenCode.
- Les modèles de chat gratuits sont réservés au client OpenCode. Ne pas déduire l’éligibilité du seul nom du modèle. En cas de métadonnées insuffisantes, écarter les entrées ambiguës et signaler un catalogue inexploitable si nécessaire.
- Identifier Maki avec son `User-Agent`. Envoyer un `x-opencode-session` opaque et stable pour chaque conversation, sans information locale. Une nouvelle conversation après `/clear`, un nouveau lancement et chaque ligne redirigée ont des identifiants distincts. Ne pas conserver cet identifiant sur disque.
- Respecter les [règles du contexte](../../GUIDE.md#contexte-et-cache). Attendre `response.completed`. Préserver la distinction entre mesure absente et zéro ; utiliser `limit.context` du modèle vérifié si disponible. Ne pas confondre tokens facturés et occupation du contexte.
- Distinguer clé absente ou refusée, accès interdit, solde insuffisant, limite atteinte et erreur de flux. Ne jamais rejouer une génération ni changer de modèle, de protocole ou d’offre après échec.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec transport simulé et clé factice uniquement.

- Vérifier les URL, en-têtes et sorties, y compris avec `-debug`, une redirection et une erreur brute contenant la clé factice. Sans clé, aucun appel réseau.
- Simuler un catalogue mixte, incomplet ou vide, un modèle absent et les refus HTTP 401, 402, 403 et 429. Vérifier qu’aucun test de modèle ne déclenche de génération.
- Comparer les instructions, messages et identifiants de session sur deux tours, après `/clear` et en entrée redirigée. Vérifier le premier fragment avant livraison du suivant, les compteurs, l’annulation, la coupure du flux et l’erreur d’écriture. Aucun tour incomplet dans le contexte.

## Acceptation fonctionnelle — Auteur de Maki

- Sans clé enregistrée dans `~/.maki/settings.json`, lancer `maki -provider opencode -model '?'` : Maki nomme le fichier à renseigner sans ouvrir de navigateur.
- Avec un accès autorisé, relancer la commande : les identifiants de conversation payants sont proposés sans génération. Un modèle inconnu ne déclenche aucune substitution.
- Si tu acceptes le coût, choisir un de ces identifiants et poser une question de programmation non sensible en plein écran : « OpenCode (à l’usage) » et le modèle sont visibles, le texte arrive progressivement et `/context` montre le tour terminé.
- Consulter l’historique d’utilisation de la Console : rapprocher la requête du modèle et du débit observés. L’affichage de Maki seul ne prouve pas le montant facturé.
