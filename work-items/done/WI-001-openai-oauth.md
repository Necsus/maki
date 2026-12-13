# WI-001 : Utiliser son abonnement ChatGPT dans Maki

## Objectif

Discuter avec un modèle accessible à un compte ChatGPT éligible via `-provider openai`, sans clé API ni bascule vers la facturation API.

## Périmètre

- Suivre le [flux officiel pour applications locales](https://developers.openai.com/siwc/token-sharing-open-source/sign-in). À la première connexion, demander le consentement dans le navigateur. Séparer cette étape du délai de vérification du modèle.
- Réutiliser la session, renouveler les jetons et permettre la déconnexion. Isoler les autorisations par compte et conserver les identifiants d’installation et d’enregistrement propres à Maki.
- Vérifier le modèle dans le [catalogue du compte](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference) avant l’invite. En cas d’identifiant inconnu, indiquer les modèles disponibles.
- Envoyer le contexte de Maki à Responses avec `store: false` et `stream: true`. Assembler le texte jusqu’à `response.completed` sans changer `Provider.Chat`. L’affichage progressif et les outils sont hors périmètre.

## Contraintes

- Utiliser PKCE S256 et un retour temporaire sur `127.0.0.1`, avec délai et arrêt garanti. Vérifier `state`, `nonce`, signature, émetteur, audience, expiration et autorisation d’utiliser le forfait.
- Choix proposés : `golang.org/x/oauth2` pour OAuth, `github.com/coreos/go-oidc/v3/oidc` pour la vérification d’identité et `github.com/zalando/go-keyring` pour le trousseau système. Aucun repli en clair. Ne pas lire les sessions de Pi ou Codex.
- Ne jamais exposer codes, jetons ou URL d’autorisation dans les traces et erreurs. Limiter `-debug` aux métadonnées non sensibles pour OpenAI.
- Signaler refus, expiration, quota épuisé et flux interrompu. Ne jamais intégrer une réponse partielle à l’historique.

## Validation technique : agent

- Exécuter `go test ./...` avec transport, navigateur et stockage simulés. Couvrir les contrôles OAuth, le renouvellement, la déconnexion, le catalogue, les flux complets et interrompus, et l’absence de secrets dans les traces.
- Vérifier avec `gopls` et préserver le fonctionnement d’Ollama et d’oMLX. Aucun compte réel, port ouvert ou appel d’inférence distant pendant ces tests.

## Acceptation fonctionnelle : auteur de Maki

- Refuser la connexion : Maki quitte avec une explication, sans envoyer de message.
- Autoriser le forfait et demander un modèle inconnu : Maki indique les modèles accessibles avant toute conversation.
- Relancer avec un modèle proposé : la session est réutilisée et une question reçoit une réponse complète.
- Se déconnecter : la prochaine utilisation exige une nouvelle autorisation. Si la révocation distante échoue, Maki le signale.
