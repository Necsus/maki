# WI-041 — Gérer le catalogue des outils du harnais

## Objectif

Choisir les outils proposés au modèle, comprendre pourquoi ils sont disponibles et vérifier que Maki applique le contrat annoncé lorsqu’il reçoit une demande.

## Périmètre

Après les WI-013 à WI-015, partir de `read`, seul outil disponible à cette étape. Ajouter une sélection au lancement et une commande locale pour la modifier pendant la session. Décrire dans le guide comment ajouter un outil natif et vérifier sa disponibilité. Exclure la persistance des choix, les plugins, MCP, la configuration par projet, l’extension de la compatibilité des fournisseurs et tout nouvel outil exécutable.

## Contraintes

- Pour chaque outil, faire correspondre un nom unique, une description, un contrat d’arguments et le traitement de l’appel. Refuser les définitions ambiguës avant tout envoi. Ne pas imposer de mécanisme de chargement dynamique.
- `-tools` fixe uniquement l’état initial. Sans l’option, tous les outils natifs sont initialement activés. Si elle est présente, seuls les outils nommés dans la liste séparée par des virgules sont initialement activés. `-tools=` les désactive tous au démarrage. Un nom inconnu provoque une erreur au démarrage avant toute requête fournisseur.
- `/tools` affiche les outils activés, désactivés ou indisponibles pour le fournisseur, le modèle ou le mode actif. La commande est locale et disponible en session interactive, y compris en `-debug`. Elle peut activer ou désactiver tout outil natif, même s’il ne figurait pas dans la liste de lancement. Activer un outil ne le rend pas disponible si le fournisseur, le modèle ou le mode ne le permet pas. Les choix s’appliquent au prochain envoi, survivent à `/clear` et au changement de destinataire, et ne sont pas sauvegardés.
- Présenter dans `/context` les définitions effectivement proposées : les outils activés, pour autant que le fournisseur, le modèle et le mode les permettent. À activation et capacités identiques, garder leur ordre et leur contenu stables, y compris à la relance. Ne transmettre ni chemins locaux ni décisions de permission dans les définitions.
- Désactiver un outil bloque les nouveaux appels, sans effacer ses résultats déjà présents dans le contexte. `/clear` retire ces résultats des envois suivants, sans annuler les envois déjà effectués.
- Vérifier chaque appel structuré contre les outils proposés pour cette inférence. Avant tout accès, refuser l’appel si l’outil est inconnu, indisponible ou si les arguments sont non conformes. Une définition ne vaut jamais permission.
- Conserver les protections et la borne du WI-014. Garder la conversation sans outils en entrée redirigée ou sur un couple fournisseur/modèle non retenu. Ne pas exécuter d’outil pendant un compactage.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Avec un fournisseur simulé et un deuxième outil fictif réservé aux tests, comparer `/context` et les requêtes, vérifier l’ordre, l’absence de doublon et le choix du bon traitement. Vérifier l’option absente, la liste partielle, la liste vide et le rejet d’un nom inconnu sans requête fournisseur. Vérifier les bascules de `/tools`, dont l’activation d’un outil omis d’une liste partielle ou vide, le maintien des choix après `/clear` et un changement de destinataire, ainsi que l’accès à la commande en `-debug`. Simuler un nom dupliqué, un appel non annoncé ou désactivé et des arguments invalides : aucun outil ne s’exécute. Rejouer le tour avec `read` et les mesures du WI-015.

## Acceptation fonctionnelle — Auteur de Maki

- Sur un couple compatible, comparer `/context` avant et après une lecture synthétique autorisée : `read` apparaît une seule fois, avec le même contrat, séparé du résultat.
- Sur un couple compatible, lancer sans `-tools`, désactiver `read` dans `/tools`, puis ouvrir `/context` : sa définition disparaît. Réactiver `read` dans `/tools` : sa définition réapparaît.
- Sur un couple compatible, relancer avec `-tools=` : `/tools` indique que `read` est désactivé et `/context` ne montre aucune définition active. Saisir `/tools enable read`, puis rouvrir `/context` : la définition de `read` apparaît sans relancer Maki.
- Sur un couple sans outils, ouvrir `/context` puis poser une question ordinaire : aucune définition active, la conversation reste utilisable.
- Refuser une demande de `read` : malgré sa présence au catalogue, l’outil ne renvoie aucun extrait et le tour ne rejoint pas le contexte.
