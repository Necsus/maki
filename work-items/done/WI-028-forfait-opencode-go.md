# WI-028 — Utiliser le forfait OpenCode Go

## Objectif

Choisir explicitement `maki -provider opencode-go -model IDENTIFIANT` pour envoyer la conversation sur la route du forfait, même quand le même modèle existe à l’usage.

## Périmètre

Prérequis : WI-027 accepté. Réutiliser l’adaptateur OpenCode, la clé de la Console et le protocole Responses. La clé doit donner accès à un espace abonné à [OpenCode Go](https://opencode.ai/docs/console/go/). La présence d’une clé ne détermine pas l’offre.

- Ajouter `opencode-go` aux arguments et à l’aide. Afficher « OpenCode Go » dès la sélection. Exiger `-model` jusqu’au WI-029.
- Utiliser exclusivement `GET https://opencode.ai/inference/go/v1/models` et `POST https://opencode.ai/inference/go/openai/v1/responses`. Vérifier le modèle dans ce catalogue, sans lui appliquer le critère de prix de l’offre à l’usage. Exclure les modèles non conversationnels.
- Expliquer dans le [guide](../../GUIDE.md) le choix entre les deux offres, les conditions d’usage par un agent de programmation, les limites et la vérification de la consommation dans la Console. Pas de gestion d’abonnement ni de tableau de bord des quotas dans Maki.

## Contraintes

- Respecter les [exigences d’OpenCode Go](https://opencode.ai/docs/console/go/#where-can-i-use-it) : `User-Agent` propre à Maki et `x-opencode-session` stable pour toute la conversation, y compris lors d’un changement de modèle. Ne pas transmettre le chemin du projet comme identifiant.
- Ni recherche du modèle dans l’autre catalogue ni nouvelle tentative à l’usage. Si l’accès Go est refusé ou la limite atteinte, signaler le motif fourni par le service sans exposer de réponse brute. Ne pas déduire d’un simple HTTP 429 que le forfait est épuisé.
- Distinguer route demandée et débit réel. L’option [Use balance](https://opencode.ai/docs/console/go/#usage-beyond-limits) peut débiter les crédits après dépassement, même sur la route Go. Ne pas la modifier ni garantir l’absence de frais. Indiquer comment vérifier qu’elle est désactivée avant un essai limité au forfait.
- Ne pas modifier le comportement de `opencode` à l’usage. Ne pas déclencher de génération pour vérifier un abonnement.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), sans compte, clé réelle ni requête externe.

- Simuler deux catalogues avec un identifiant commun et un propre à chaque offre. Vérifier les chemins exacts de chaque requête, le modèle envoyé sans préfixe et l’absence de requête à l’usage pour `opencode-go`.
- Vérifier les en-têtes sur deux tours, un changement de modèle, un `/clear` et deux lignes indépendantes. Contrôler que les traces distinguent les routes sans exposer les en-têtes.
- Simuler un refus d’accès, une limite temporaire, un quota épuisé et une coupure après le premier fragment. Vérifier l’absence de renvoi et de tour incomplet dans le contexte. Un succès sur la route Go ne suffit pas à conclure que le forfait a été débité.

## Acceptation fonctionnelle — Auteur de Maki

- Avec un accès Go autorisé, lancer `maki -provider opencode-go -model '?'` : les modèles de conversation Go sont proposés sans génération.
- Vérifier le réglage **Use balance** dans la Console. Si tu veux exclure tout dépassement et que l’option est active, ne pas lancer l’essai suivant.
- Avec un identifiant proposé et si tu acceptes la consommation, lancer `maki -provider opencode-go -model IDENTIFIANT -debug` et poser une question de programmation non sensible : la trace montre un seul `POST` sur la route Go, sans clé ni appel à la route à l’usage.
- Consulter la consommation dans la Console : vérifier que la requête a bien été imputée au forfait. Si l’imputation est indéterminée, ne pas la déduire de l’URL.
