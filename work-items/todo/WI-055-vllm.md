# WI-055 — Converser avec un serveur vLLM local

## Objectif

Utiliser `maki -provider vllm -model IDENTIFIANT` avec un serveur vLLM existant sans confondre son catalogue, ses requêtes ou ses identifiants avec ceux d’oMLX.

## Périmètre

Prérequis : traitement de Chat Completions du WI-052 disponible. Le port habituel de vLLM, `8000`, est déjà celui d’[oMLX dans Maki](../../internal/provider/provider.go). Proposition à valider avant implémentation : réserver `http://127.0.0.1:8001` au client vLLM et accepter une clé facultative `VLLM_API_KEY` après accord sur l’authentification. Un serveur accessible seulement sur `8000` devra être configuré séparément par son propriétaire.

- Raccorder `vllm` à `provider.New`, aux arguments et à l’aide. Afficher « vLLM ». Exiger `-model` jusqu’au WI-056.
- Interroger le [serveur compatible OpenAI de vLLM](https://github.com/vllm-project/vllm/blob/main/docs/serving/online_serving/openai_compatible_server.md) via `GET /v1/models`. Vérifier `data[].id` à l’identique, y compris les noms avec `/` et les alias servis. `-model '?'` indique les choix sans génération.
- Utiliser `POST /v1/chat/completions` en flux avec le traitement du WI-052. Demander les statistiques de fin de flux. Exploiter `max_model_len` seulement si la valeur est valide et correspond sans ambiguïté au modèle choisi.
- Documenter dans le README et le [guide](../../GUIDE.md) la différence de port, le prérequis d’un modèle avec gabarit de conversation, l’authentification facultative et les limites du diagnostic par le catalogue.

## Contraintes

- Ne pas démarrer ou reconfigurer vLLM, scanner les ports, télécharger un modèle ou modifier le comportement d’oMLX. Aucun repli sur `8000` si `8001` est indisponible. Les serveurs réseau et les URL arbitraires sont hors périmètre.
- Sans clé, omettre `Authorization`. Sinon, envoyer uniquement la clé dédiée en `Bearer` à la destination prévue. Refuser les redirections. Aucun secret dans les arguments, traces, erreurs ou choix mémorisé. Ne pas utiliser les routes d’administration du serveur.
- Une réponse à `/v1/models` ne prouve ni l’identité du logiciel ni la présence d’un gabarit de conversation. Distinguer les erreurs de connexion, d’accès, de modèle, de gabarit et de contexte lorsque le serveur les identifie. Ne pas réessayer une autre route.
- Préserver le [contexte de Maki](../../GUIDE.md#contexte-et-cache). Accepter un dernier événement de statistiques sans candidat avant `[DONE]`. Une fenêtre ou une mesure absente reste inconnue, sans invalider une réponse complète.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec transport simulé, sans serveur ni clé réelle.

- Simuler oMLX et vLLM avec deux clés factices et un identifiant commun. Vérifier les destinations, les en-têtes et les protocoles dans les deux sens, y compris quand seul oMLX répond. Couvrir clé absente, refus et redirection.
- Tester plusieurs modèles, un alias, une limite absente ou invalide, un gabarit incompatible et une entrée trop longue. Vérifier l’absence de génération à la sélection et de renvoi après échec.
- Comparer deux tours, le premier après `/clear` et deux lignes redirigées. Vérifier l’écriture du premier fragment avant le suivant, les statistiques finales, l’annulation, la coupure et l’erreur d’écriture. Aucun tour incomplet dans le contexte.

## Acceptation fonctionnelle — Auteur de Maki

- Avec un serveur vLLM déjà accessible sur le port convenu, lancer `maki -provider vllm -model '?'` : les identifiants servis apparaissent sans lancer de génération.
- Relancer avec un identifiant proposé et poser une question non sensible en plein écran : « vLLM » et le modèle sont visibles, la réponse progresse et `/context` présente les mesures disponibles.
- Relancer avec `-debug` et un texte non sensible : la trace montre la destination vLLM et `/v1/chat/completions`, sans clé ni requête vers oMLX.
- Dans un environnement sans vLLM sur le port prévu, demander ce même modèle : Maki signale le serveur indisponible sans basculer vers oMLX.
