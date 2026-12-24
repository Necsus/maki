# WI-048 — Créer ou réécrire un fichier avec `write`

## Objectif

Distinguer la création d’un fichier de son remplacement intégral et empêcher qu’une création approuvée se transforme en écrasement.

## Périmètre

Après le WI-047, ajouter `write` au catalogue commun et l’activer par défaut sur les mêmes plateformes et routes qu’`edit`. Le contrat approuvé est `write(path, operation, content)`. `operation` vaut obligatoirement `create` ou `replace`. `content` est le fichier entier, en UTF-8 sans octet NUL, avec ou sans extension. Le fichier avant et après l’opération ne peut dépasser 1 Mio et l’aperçu local complet ne peut dépasser 16 Kio. Un contenu vide est autorisé et signalé. Créer les fichiers avec les permissions `0600`. Exclure l’ajout en fin de fichier, la création de répertoires, les fichiers binaires et les opérations par lot.

## Contraintes

- Appliquer sur toute route compatible les protections de lecture, d’écriture et de fin de tour du WI-047, y compris au répertoire parent. Contrôler la cible avant tout accès et au moment de l’écriture. Ne pas déduire une permission d’écraser d’un accord de création.
- Reprendre le périmètre et les permissions d’`edit` : exécuter sans confirmation dans le périmètre automatique ; hors périmètre, demander avant l’accès un accord ponctuel ou de session sur le chemin, l’opération et le contenu exacts. Le dialogue montre ces arguments, la taille et le destinataire. Un accord `create` ne vaut jamais pour `replace`.
- Préparer l’aperçu local complet avant écriture et afficher dans le fil l’opération, la taille, le contenu créé ou la différence appliquée. Signaler explicitement un contenu vide. Refuser si l’aperçu dépasse la limite.
- En création, publier atomiquement sans jamais remplacer une entrée existante, même apparue entre le dernier contrôle et la publication. En remplacement, refuser si la cible a disparu ou changé, avec la même limite de concurrence qu’`edit`. Ne pas basculer automatiquement d’un mode à l’autre.
- En cas d’échec avant application, ne laisser ni fichier partiel ni altération de l’original. Annoncer dans le fil l’effet réel indépendamment du succès de la réponse finale. Ne pas renvoyer l’ancien contenu au modèle. Un changement de fournisseur conserve l’historique sans réécriture ni réutilisation de l’accord.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) en répertoire temporaire avec un fournisseur simulé. Vérifier les octets, les permissions et le statut transmis dans les deux modes. Simuler refus, contenu vide ou trop grand, création concurrente, disparition de cible, substitution du parent, panne avant application et interruption après écriture. Vérifier l’absence de seconde mutation.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un répertoire jetable du périmètre automatique, demander une création : aucun dialogue ne s’ouvre et le fichier obtenu correspond au contenu affiché, avec les permissions `0600`. Demander une seconde création au même chemin : Maki refuse et le premier contenu reste intact.
- Demander une création dans un dossier jetable extérieur. Pendant la confirmation, créer soi-même le fichier d’essai, puis autoriser l’appel : Maki signale le conflit et conserve le fichier créé manuellement.
- Sur un fichier jetable ignoré par `.gitignore`, refuser une réécriture complète : l’original reste intact. Répéter puis autoriser l’appel : la différence affichée correspond au résultat sur disque, sans ajout à l’ancien contenu.
