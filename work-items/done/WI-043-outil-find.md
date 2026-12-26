# WI-043 — Rechercher des fichiers par nom avec `find`

Ce WI décrit la version validée avec confirmation par appel. Le WI-077 traite sa suppression ; les critères ci-dessous restent ceux de la recette du WI-043.

## Objectif

Retrouver les chemins utiles dans une arborescence sans transmettre son inventaire complet ni ouvrir les fichiers.

## Périmètre

Après le WI-042, ajouter `find` au catalogue commun sans modifier les fournisseurs. Rechercher récursivement des fichiers ordinaires par motif de nom à partir du dossier de lancement ou d’un de ses sous-dossiers, désigné par chemin relatif. Avant réalisation, faire valider la syntaxe des motifs, la sensibilité à la casse, les exclusions et les plafonds. Documenter un exemple de motif et ses limites. Exclure recherche de contenu, shell et index persistant.

## Contraintes

- Sur toute route compatible, montrer le point de départ, le motif, la portée récursive, les bornes et le destinataire avant l’accord de parcours et de transmission. Ni `read` automatique ni un accord pour `ls` ne couvrent `find`.
- Reprendre la trace locale et la conservation du contexte du WI-042. Un changement de fournisseur ne déclenche pas de nouveau parcours.
- Valider le motif avant tout accès. Ne jamais l’interpréter comme un chemin de départ ou une commande. À chaque niveau, appliquer les protections du WI-042, écarter les sous-arbres exclus avant d’y descendre et ne pas suivre les liens.
- Borner profondeur, entrées examinées, résultats et octets, même sans correspondance. Renvoyer des chemins relatifs non ambigus. Signaler un parcours incomplet sans révéler de cible exclue. Ne conclure à l’absence de résultat que pour une recherche complète dans le périmètre autorisé.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec un fournisseur simulé et des répertoires temporaires. Couvrir homonymes, motif invalide, départ hors de la racine, liens cycliques ou sortants, exclusions imbriquées, refus, erreur de parcours et annulation. Vérifier les bornes sur un arbre sans correspondance, l’absence de lecture de contenu et les seuls chemins transmis.

## Acceptation fonctionnelle — Auteur de Maki

- Autoriser la recherche d’un nom présent dans deux sous-répertoires d’essai : retrouver les deux chemins distincts dans `/context`, sans contenu ni fichier voisin.
- Rechercher un nom absent dans une petite arborescence puis dans une autre dépassant le plafond de parcours : seule la première recherche permet de conclure à l’absence de correspondance.
- Refuser le parcours récursif demandé : aucune liste ni relance du modèle ne suit.
