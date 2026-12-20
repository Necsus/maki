# WI-038 — Utiliser Gemini sur le quota d’un abonnement Google AI

## Objectif

Permettre à un abonné éligible de choisir explicitement le quota Google AI destiné aux agents de programmation tiers, sans clé Gemini ni débit du projet API.

## Périmètre

**Prérequis non satisfait : Maki ne figure pas parmi les [applications autorisées par Google](https://aistudio.google.com/docs/google-ai-plan-in-other-apps).** Le pilote documenté concerne les gestionnaires d’un abonnement personnel [Google AI Ultra](https://support.google.com/googleone/answer/16286513?hl=en) et prévoit un quota mensuel distinct partagé entre agents participants. Ne pas en déduire un accès pour Google AI Pro. Les [crédits utilisables avec une clé API](https://aistudio.google.com/docs/google-ai-plans#claim-api-credits) relèvent du WI-036.

Ne commencer que si Google autorise explicitement Maki ou publie un mécanisme ouvert applicable à Maki. Vérifier alors les offres, comptes, régions, modèles, conditions de traitement des données et limites en vigueur. Soumettre le parcours à l’auteur avant toute modification d’authentification ou ajout de dépendance. Aucune inscription auprès de Google n’est autorisée par ce WI.

Sous ces conditions, proposer `maki -provider google-ai -model IDENTIFIANT` et « Gemini (abonnement) » dans les menus. Couvrir connexion officielle, déconnexion, catalogue, conversation en flux et reprise du choix. Documenter les conditions de consommation et le contrôle du quota.

## Contraintes

- Tant que le prérequis manque, ne publier aucun choix, argument ou parcours de connexion pour l’abonnement. Ne pas réutiliser l’identité d’un autre client, une session Antigravity ou l’[ancienne connexion grand public de Gemini CLI](https://developers.google.com/gemini-code-assist/docs/deprecations/code-assist-individuals).
- Séparer l’abonnement de `gemini` même si une clé API est configurée. En cas d’inéligibilité, de session expirée ou de quota atteint, arrêter sans renvoi payant. Aucune connexion interactive à la reprise ou en entrée redirigée.
- Préserver le [contexte de Maki](../../GUIDE.md#contexte-et-cache) sans historique parallèle ni outil autonome. Si le mécanisme officiel impose de déléguer la boucle à un autre agent, suspendre pour arbitrage.
- Expliquer avant l’envoi quelles données peuvent être utilisées par Google. Le pilote décrit des conditions de service non payant malgré l’abonnement. Ne jamais exposer de jeton dans le choix mémorisé, les traces ou les erreurs.

## Validation technique — Agent

- Avant tout développement, fournir la référence officielle établissant l’éligibilité de Maki et l’offre couverte. En son absence, signaler le blocage et ne pas poursuivre.
- Après autorisation, exécuter `go test ./...` selon le [README](../../README.md#tests), avec authentification et transport simulés. Couvrir refus, expiration, déconnexion, quota épuisé et coexistence avec une clé API factice. Vérifier qu’aucun appel ne consomme le projet API.
- Vérifier la distinction des deux choix mémorisés, les envois avant et après `/clear`, les lignes indépendantes, le premier fragment avant le suivant, la confirmation de fin et l’annulation sans mémoriser de tour incomplet.

## Acceptation fonctionnelle — Auteur de Maki

Recette uniquement après autorisation de Maki par Google, avec un compte éligible et des données non sensibles.

- Choisir « Gemini (abonnement) » : le consentement officiel identifie Maki et le catalogue ne nécessite pas de clé Gemini.
- Choisir un modèle puis relancer sans argument : la même offre et le même modèle sont restaurés sans génération ni ouverture de navigateur.
- Si tu acceptes la consommation et les conditions de confidentialité, poser une question : la réponse progresse et `/context` montre le tour terminé. Vérifier l’imputation au quota des agents tiers avec le moyen officiel, sans la déduire du libellé affiché.
- Se déconnecter puis tenter de réutiliser l’abonnement : Maki signale que la connexion est nécessaire, sans basculer sur la clé API.
