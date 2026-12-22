# WI-042 — Lister un répertoire avec `ls`

## Objectif

Permettre au modèle de découvrir les entrées immédiates d’un répertoire autorisé sans lire le contenu des fichiers.

## Périmètre

Après le WI-071, ajouter `ls` au [catalogue natif](../../DEVELOPPEMENT.md#ajouter-un-outil-natif) sans modifier les fournisseurs. Accepter un répertoire relatif à la racine fixée au lancement, dont `.` pour cette racine. Retourner les noms et types d’entrées permis, sans récursion, métadonnées supplémentaires ni commande système. Faire valider le traitement des entrées masquées et les plafonds de parcours et de sortie avant réalisation.

## Contraintes

- Sur toute route compatible, annoncer le répertoire, le destinataire et la réutilisation possible des noms avant de demander l’accord pour inspecter le répertoire et transmettre la liste. La lecture automatique de `read` ne vaut pas accord pour `ls`. Une seule opération par tour à cette étape.
- Afficher l’appel et son statut dans le fil. Comme pour `read`, le prochain envoi reprend les résultats déjà en contexte, même après un changement de fournisseur, sans nouvel accès au disque. `/clear` retire cet historique.
- Refuser une cible hors périmètre, exclue ou autre qu’un répertoire. Ne pas suivre les liens ni exposer de noms exclus dans les résultats, erreurs ou compteurs. Maintenir le confinement si la cible change.
- Borner le nombre d’entrées examinées, les entrées retournées et les octets transmis. Trier les entrées retenues, distinguer une liste complète sans entrée visible d’un parcours interrompu ou tronqué. Neutraliser les séquences de terminal dans les noms.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) sur une arborescence temporaire et un fournisseur simulé. Vérifier la liste transmise, l’absence de lecture de contenu et de descente dans les sous-répertoires. Changer de fournisseur simulé et vérifier que l’historique suit sans nouvelle inspection du répertoire. Couvrir refus, cible remplacée, lien sortant, noms exclus ou trompeurs, répertoire vide, erreur et limites atteintes.

## Acceptation fonctionnelle — Auteur de Maki

- Dans une arborescence d’essai contenant `a.txt` et `src/b.txt`, autoriser `ls` sur `.` : retrouver `a.txt` et `src` avec leur type dans `/context`, sans `b.txt` ni contenu de fichier.
- Autoriser la liste d’un répertoire vide puis d’un répertoire dépassant la limite : distinguer l’absence d’entrées visibles de la troncature.
- Refuser la liste d’un autre répertoire : aucun résultat n’apparaît et le contexte précédent reste intact.
