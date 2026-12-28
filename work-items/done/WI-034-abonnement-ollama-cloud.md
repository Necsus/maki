# WI-034 — Utiliser son abonnement Ollama Cloud sans serveur local

## Objectif

Lancer `maki -provider ollama-cloud -model IDENTIFIANT` et converser avec un modèle hébergé par Ollama en utilisant les crédits du compte abonné, sans installer Ollama ni télécharger de modèle.

## Périmètre

Enregistrer la clé API Ollama sous l’entrée `ollama-cloud` de `~/.maki/settings.json`, comme les autres fournisseurs, et utiliser l’[accès direct à Ollama Cloud](https://docs.ollama.com/api/authentication#api-keys). Aucun changement de forfait, achat de crédits ou accès aux fichiers de connexion d’Ollama.

- Raccorder `ollama-cloud` à [`provider.New`](../../internal/provider/provider.go), aux arguments et à l’aide. Afficher « Ollama Cloud ». Exiger `-model` jusqu’au WI-035.
- Lire `GET https://ollama.com/api/tags`. Utiliser les [identifiants du catalogue distant](https://docs.ollama.com/cloud/models#model-names) tels quels, sans ajouter `:cloud`. Vérifier le modèle sans génération et proposer les identifiants avec `-model '?'`. Distinguer présence au catalogue et droit d’utilisation par le compte.
- Envoyer le tour à `POST https://ollama.com/v1/responses` en [flux sans état](https://docs.ollama.com/api/openai-compatibility#direct-cloud-access). Réutiliser [`responses.NewRequest` et `responses.ReadStream`](../../internal/provider/responses/responses.go). Ne pas activer d’outils distants.
- Documenter dans le README et le [guide](../../GUIDE.md) la clé, le choix du modèle, la transmission du contexte et le [suivi de la consommation](https://docs.ollama.com/cloud/usage). Expliquer la différence entre cet accès direct et un modèle `:cloud` servi par une installation locale connectée.

## Contraintes

- Conserver [`ollama`](../../internal/provider/ollama.go) sur `127.0.0.1:11434`, y compris avec `-model` seul ou une clé Cloud configurée. Aucun passage automatique d’une route à l’autre. Ne jamais transmettre la clé Cloud au serveur local.
- Envoyer la clé uniquement à `https://ollama.com` dans `Authorization: Bearer`. Refuser les redirections. Aucun secret dans les arguments, le choix mémorisé, les erreurs ou les traces. Maki ne lit aucune variable d’environnement pour cette clé. Sans clé enregistrée dans `settings.json`, indiquer le fichier attendu avant tout appel distant.
- Selon les [règles de consommation d’Ollama](https://ollama.com/pricing), les crédits inclus sont utilisés avant les crédits achetés. Maki ne peut pas garantir un usage limité au forfait. Ne pas déduire le solde des compteurs de tokens ni interroger le compte à chaque tour.
- Distinguer les [erreurs](https://docs.ollama.com/api/errors) de clé, paiement ou crédits, accès interdit, modèle absent et limite de requêtes. Ne pas rejouer une génération. Une erreur Cloud ne doit pas inviter à lancer `ollama serve` ou `ollama pull`.
- Respecter les [règles du contexte](../../GUIDE.md#contexte-et-cache). Exiger `response.completed` avant de valider le tour. Garder les compteurs absents à `nil` et la fenêtre inconnue sans mesure fiable. Ne pas appeler le `/api/ps` local pour le Cloud.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec transport simulé et clé factice uniquement.

- Vérifier les destinations, les en-têtes et l’absence de fuite, même avec `-debug`, une redirection ou une erreur brute contenant la clé factice. Couvrir `ollama`, `-model` seul et `ollama-cloud` avec et sans clé enregistrée dans `settings.json` ; vérifier qu’aucune variable d’environnement n’est utilisée pour cette clé.
- Simuler un catalogue vide ou invalide, un modèle absent et les statuts 401, 402, 403, 404 et 429. Vérifier l’absence de génération pendant la sélection et de nouvelle tentative après échec.
- Comparer les envois de deux tours interactifs, du premier après `/clear` et de deux lignes redirigées. Bloquer le deuxième fragment jusqu’à l’écriture du premier. Couvrir succès avec et sans mesures, coupure, annulation et erreur d’écriture. Aucun tour incomplet dans le contexte.

## Acceptation fonctionnelle — Auteur de Maki

- Sans clé enregistrée pour `ollama-cloud`, lancer `maki -provider ollama-cloud -model '?'` : Maki indique le chemin de `~/.maki/settings.json` à renseigner, sans demander de démarrer Ollama.
- Enregistrer une clé autorisée sous `ollama-cloud` dans `~/.maki/settings.json`, puis relancer la commande sans serveur local : les identifiants distants apparaissent sans téléchargement ni génération.
- Vérifier le solde du compte. Si tu acceptes la consommation, lancer `maki -provider ollama-cloud -model IDENTIFIANT` avec un modèle proposé et poser une question non sensible : le texte apparaît progressivement et `/context` montre le tour terminé.
- Consulter l’usage et les soldes chez Ollama après actualisation : vérifier l’imputation aux crédits inclus ou achetés. La réponse de Maki seule ne permet pas de les distinguer.
- Sans serveur local, lancer `maki -model IDENTIFIANT` avec la même clé enregistrée : Maki signale l’indisponibilité du serveur local sans basculer vers le Cloud.
