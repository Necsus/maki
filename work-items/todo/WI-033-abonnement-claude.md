# WI-033 — Utiliser Claude avec les limites de l’abonnement

## Objectif

Choisir explicitement le forfait Claude dans Maki et obtenir une réponse sans emprunter la voie « Anthropic (API) », même si une clé API est configurée.

## Périmètre

**Bloqué tant que le WI-030 n’a pas établi une voie compatible et que l’auteur ne l’a pas approuvée.** Obtenir séparément les accords nécessaires pour l’authentification et toute dépendance. Si seule une délégation à un agent autonome est possible, ne pas exécuter ce WI.

- Proposer `maki -provider claude -model IDENTIFIANT` et « Claude (abonnement) » dans les menus. Appliquer les règles de [sélection et de reprise](../../GUIDE.md#lancement) avec un choix distinct de `anthropic`, même pour un modèle de même nom.
- Utiliser uniquement le mécanisme retenu au WI-030. Vérifier l’accès et le modèle sans génération. Restituer progressivement le texte, les erreurs et les seules mesures attestées.
- Documenter le parcours autorisé, les prérequis, les limites, la déconnexion et le contrôle de l’imputation au forfait. Expliquer les éventuels frais d’usage supplémentaire et les conditions pour les éviter.

## Contraintes

- Ne jamais collecter, copier ou conserver les identifiants ou jetons Claude.ai. Ni connexion implicite à la reprise, ni lecture de secrets par une entrée redirigée. Ne pas modifier la configuration de Claude Code ou du compte.
- Si l’accès au forfait ne peut pas être établi avant l’envoi, arrêter sans transmettre le prompt. Aucun recours à une clé API, à un autre fournisseur ou à une relance automatique après refus ou épuisement.
- Préserver le [contexte de Maki](../../GUIDE.md#contexte-et-cache) : instructions et messages ordonnés, aucun historique parallèle, aucun outil ou accès implicite au projet. Ne pas mémoriser les réponses interrompues. Ne pas exposer de données d’authentification dans les traces.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec l’intégration simulée. Ne pas lancer un client authentifié ni consommer de forfait réel.

- Simuler accès valide, session expirée, clé API factice également présente, facturation indéterminée et quota atteint. Vérifier l’absence d’appel API direct ou de substitution, y compris à la reprise d’un choix mémorisé.
- Vérifier deux tours, `/clear`, deux lignes redirigées, l’écriture du premier fragment avant le suivant, la confirmation de fin, l’annulation et les erreurs après texte partiel. Contrôler que la sélection seule n’envoie aucun historique.

## Acceptation fonctionnelle — Auteur de Maki

- Sans accès au forfait, sélectionner « Claude (abonnement) » : Maki explique le prérequis sans basculer vers l’API ni solliciter de jeton.
- Avec un accès autorisé, choisir un modèle puis relancer sans argument : l’offre et le modèle sont restaurés sans génération ni ouverture de navigateur.
- Après vérification des conditions de dépassement, si tu acceptes la consommation, poser une question non sensible : le texte progresse et `/context` montre un unique tour terminé.
- Vérifier l’imputation avec le moyen établi au WI-030. Si la consommation du forfait ne peut pas être distinguée de celle de l’API, laisser ce critère en attente.
