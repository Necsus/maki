# WI-039 — Converser avec OpenAI par clé API

## Objectif

Lancer `maki -provider openai-api -model IDENTIFIANT` avec la clé d’un projet OpenAI, sans compte ChatGPT connecté. Conserver `-provider openai` pour le forfait ChatGPT, même si une clé API est configurée.

## Périmètre

Proposition à approuver avant de modifier l’authentification : lire `OPENAI_API_KEY` dans l’environnement uniquement pour `openai-api`. Ne pas modifier le projet, les permissions ou la facturation.

- Raccorder `openai-api` à [`provider.New`](../../internal/provider/provider.go), aux arguments et à l’aide. Afficher « OpenAI (API) ». Exiger `-model` jusqu’au WI-040. Réserver `-account` et `-logout` à `openai`.
- Lire le [catalogue API](https://developers.openai.com/api/reference/resources/models/methods/list/) avec `GET https://api.openai.com/v1/models`. Lire `data[].id`, pas les champs `slug` et `visibility` du [catalogue ChatGPT](../../internal/provider/openai/responses.go). Vérifier l’identifiant exact sans génération. `-model '?'` indique les identifiants proposés.
- Envoyer le tour à `POST https://api.openai.com/v1/responses` avec `stream: true` et `store: false`. Réutiliser [`responses.NewRequest` et `responses.ReadStream`](../../internal/provider/responses/responses.go) pour le [flux SSE](https://developers.openai.com/api/docs/guides/streaming-responses/).
- Documenter dans le README et le [guide](../../GUIDE.md) la variable attendue, les accès nécessaires au catalogue et à Responses, le contexte transmis et la [facturation distincte de ChatGPT](https://help.openai.com/en/articles/8156019-how-can-i-move-my-chatgpt-subscription-to-the-api).

## Contraintes

- Les deux accès utilisent `api.openai.com`. Sélectionner l’identifiant selon le fournisseur demandé, jamais selon sa disponibilité. En mode API, ne pas ouvrir le navigateur, consulter le trousseau ou lire le profil ChatGPT. Aucun repli entre les deux accès, même après un refus ou un dépassement de quota.
- Transmettre la clé uniquement dans `Authorization: Bearer` à `https://api.openai.com`. Refuser les redirections. Aucun secret dans les arguments, l’URL, l’état, les traces ou les erreurs. Sans clé, échouer avant tout appel réseau.
- La liste des modèles ne garantit pas la compatibilité avec Responses en texte. Écarter les modèles connus comme incompatibles, expliquer les limites de la vérification et signaler un refus à la génération sans changer de modèle ni de protocole.
- Distinguer clé refusée, droits insuffisants, quota API épuisé, limitation de débit et contexte trop long selon les codes disponibles. Ne pas renvoyer vers les réglages ChatGPT. Ne jamais rejouer automatiquement une génération.
- Préserver les [règles du contexte](../../GUIDE.md#contexte-et-cache). Exiger `response.completed` avant de valider le tour. Propager les erreurs d’écriture et d’annulation. Garder les mesures absentes à `nil`, sans déduire une fenêtre de contexte du nom du modèle.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec transport, clé et session simulés. Aucun accès au trousseau réel ni requête externe.

- Avec une clé et un jeton OAuth factices distincts, vérifier le bon en-tête sur le catalogue et la génération pour chaque fournisseur. Simuler l’absence et le refus de chacun, une redirection et une erreur brute contenant la clé. Vérifier l’absence de repli et de fuite, même avec `-debug`.
- Couvrir les deux formats de catalogue, un catalogue API vide ou invalide, un modèle absent ou incompatible, les deux motifs de HTTP 429 et le rejet de `-account` et `-logout` avec `openai-api`.
- Comparer les envois de deux tours interactifs, du premier après `/clear` et de deux lignes redirigées. Vérifier `store: false`, le premier fragment avant livraison du suivant, les compteurs avec et sans cache, la coupure du flux, l’annulation et l’erreur d’écriture. Aucun tour incomplet dans le contexte.

## Acceptation fonctionnelle — Auteur de Maki

- Sans clé, lancer `maki -provider openai-api -model '?'` : Maki nomme `OPENAI_API_KEY` sans lancer de connexion ChatGPT, même si un profil existe.
- Avec une clé autorisée, relancer la commande : les identifiants API proposés apparaissent sans génération. Avec `-account travail` en plus, Maki refuse les arguments.
- Si tu acceptes le coût API, choisir un modèle compatible et poser une question non sensible en plein écran : « OpenAI (API) » et l’identifiant sont visibles, la réponse progresse et `/context` montre le tour terminé.
- Consulter l’usage du projet sur la plateforme OpenAI après actualisation : vérifier l’imputation à l’API. L’URL affichée par `-debug` ne permet pas à elle seule de distinguer les deux accès.
