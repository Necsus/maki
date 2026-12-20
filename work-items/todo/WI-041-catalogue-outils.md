# WI-041 — Gérer le catalogue des outils du harnais

## Objectif

Pouvoir expliquer pourquoi un outil est proposé au modèle et vérifier que Maki applique le contrat annoncé lorsqu’il reçoit une demande.

## Périmètre

Après les WI-013 à WI-015, partir de `read`, seul outil disponible à cette étape. Décrire dans le guide comment ajouter un outil natif et vérifier sa disponibilité. Exclure les plugins, MCP, la configuration par projet et tout nouvel outil exécutable.

## Contraintes

- Pour chaque outil, faire correspondre un nom unique, une description, un contrat d’arguments et le traitement de l’appel. Refuser les définitions ambiguës avant tout envoi. Ne pas imposer de mécanisme de chargement dynamique.
- Présenter dans `/context` les définitions effectivement proposées pour le prochain envoi. À capacités identiques, garder leur ordre et leur contenu stables, y compris à la relance. Ne transmettre ni chemins locaux ni décisions de permission dans les définitions.
- Vérifier chaque appel structuré contre les outils proposés pour cette inférence. Avant tout accès, refuser l’appel si l’outil est inconnu, indisponible ou si les arguments sont non conformes. Une définition ne vaut jamais permission.
- Conserver les protections et la borne du WI-014. Garder la conversation sans outils en entrée redirigée ou sur un couple fournisseur/modèle non retenu. Ne pas exécuter d’outil pendant un compactage.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Avec un fournisseur simulé et un deuxième outil fictif réservé aux tests, comparer `/context` et les requêtes, vérifier l’ordre, l’absence de doublon et le choix du bon traitement. Simuler un nom dupliqué, un appel non annoncé et des arguments invalides : aucun outil ne s’exécute. Rejouer le tour avec `read` et les mesures du WI-015.

## Acceptation fonctionnelle — Auteur de Maki

- Sur un couple compatible, comparer `/context` avant et après une lecture synthétique autorisée : `read` apparaît une seule fois, avec le même contrat, séparé du résultat.
- Sur un couple sans outils, ouvrir `/context` puis poser une question ordinaire : aucune définition active, la conversation reste utilisable.
- Refuser une demande de `read` : malgré sa présence au catalogue, l’outil ne renvoie aucun extrait et le tour ne rejoint pas le contexte.
