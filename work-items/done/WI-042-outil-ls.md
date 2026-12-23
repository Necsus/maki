# WI-042 — Lister un répertoire avec `ls`

## Objectif

Permettre au modèle de découvrir les entrées immédiates d’un répertoire autorisé sans lire le contenu des fichiers.

## Périmètre

Après le WI-071, ajouter `ls` au [catalogue natif](../../DEVELOPPEMENT.md#ajouter-un-outil-natif) sans modifier les fournisseurs. Accepter un répertoire relatif à la racine fixée au lancement, dont `.` pour cette racine. Retourner les noms et types des entrées immédiates, sans récursion, métadonnées supplémentaires ni commande système.

## Contraintes

- Si `ls` est proposé et l’appel valide, exécuter la liste sans confirmation, même avec un fournisseur distant. Une seule opération par tour. `-tools` et `/tools` permettent de désactiver l’outil.
- Afficher l’appel et son statut dans le fil. Le prochain envoi reprend les résultats déjà en contexte, même après un changement de fournisseur, sans nouvel accès au disque. `/clear` retire cet historique.
- Refuser une cible hors périmètre ou autre qu’un répertoire. Ne pas suivre les liens et maintenir le confinement si la cible change. Inclure les noms masqués et ignorés par Git sans modifier les restrictions de `read` sur ces chemins.
- Examiner au plus 501 entrées et renvoyer au plus 500 noms triés dans 50 Kio. Distinguer une liste complète sans entrée visible d’un parcours interrompu ou tronqué. Neutraliser les séquences de terminal dans les noms.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) sur une arborescence temporaire et un fournisseur simulé. Vérifier que la liste est transmise sans confirmation, sans lecture de contenu ni descente dans les sous-répertoires. Changer de fournisseur simulé et vérifier que l’historique suit sans nouvelle inspection du répertoire. Couvrir le rejet d’une cible invalide ou remplacée, les liens sortants, les noms masqués, ignorés ou trompeurs, les répertoires vides, les erreurs et les limites atteintes.

## Acceptation fonctionnelle — Auteur de Maki

- Dans une arborescence d’essai contenant `a.txt`, `src/b.txt`, `.cache.txt` et un `ignore.txt` ignoré par Git, demander `ls` sur `.`. Sans dialogue de confirmation, retrouver dans `/context` `a.txt`, `src`, `.cache.txt` et `ignore.txt` avec leur type, sans `b.txt` ni contenu de fichier.
- Demander la liste d’un répertoire vide puis d’un répertoire dépassant la limite : distinguer l’absence d’entrées visibles de la troncature.
- Demander `ls` sur un lien vers un répertoire extérieur : la trace signale le refus, sans nouveau résultat dans `/context`.
