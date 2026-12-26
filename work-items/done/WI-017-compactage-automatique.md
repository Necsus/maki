# WI-017 — Déclencher le compactage avant saturation

## Objectif

Réutiliser le compactage manuel quand le contexte approche de sa limite, sans multiplier les inférences ni interrompre un échange avec un outil.

## Périmètre

Après le WI-016, proposer un déclenchement automatique en conversation interactive, désactivé sans accord explicite. Avant réalisation, faire valider le mode d’activation, le seuil, la marge pour la consigne et le résumé, et la portée de l’accord pour les envois supplémentaires. S’appuyer sur les mesures du WI-011 et les observations du WI-016 pour choisir ces valeurs.

Exclure les scripts, les tentatives répétées et toute promesse d’éviter chaque dépassement : la taille de la prochaine question reste inconnue.

## Contraintes

- Évaluer le seuil après un tour utilisateur réussi et complet, jamais entre une demande d’outil et son résultat. Comparer l’occupation estimée non arrondie au seuil retenu, cache inclus. À égalité, déclencher si la marge est suffisante.
- Si l’automatisme est désactivé, la mesure incompatible ou absente, la fenêtre inconnue, la marge insuffisante ou le destinataire non autorisé, ne rien envoyer automatiquement. Indiquer pourquoi le compactage n’a pas pu avoir lieu lorsqu’il était activé.
- Annoncer le déclenchement et permettre l’interruption. Appliquer les mêmes garanties que `/compact`. Un échec conserve le tour qui vient de réussir. Ne pas réévaluer le seuil sur le résumé lui-même : une seule tentative automatique par tour utilisateur.
- Ne pas transférer un accord à un nouveau fournisseur. Garder `/compact` et `/clear` utilisables indépendamment de l’automatisme.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler des occupations juste sous le seuil, au seuil et au-dessus, avec et sans marge. Vérifier le nombre exact d’inférences, y compris avec `read`, un taux de cache élevé, des mesures manquantes, une interruption, un changement de fournisseur et un résumé encore volumineux.

## Acceptation fonctionnelle — Auteur de Maki

- Automatisme désactivé, franchir le seuil sur un scénario synthétique : aucune demande de résumé ne part.
- Avec accord et marge suffisante, atteindre le seuil : le tour se termine avant l’annonce du compactage. Un seul résumé remplace les échanges dans `/context`.
- Interrompre le compactage automatique : le dernier tour reste inspectable et Maki ne relance pas le compactage de lui-même.
