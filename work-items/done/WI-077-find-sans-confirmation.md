# WI-077 — Exécuter `find` sans confirmation par appel

## Objectif

Retrouver des chemins par nom dans le même tour, sans interrompre la conversation pour confirmer le parcours.

## Périmètre

Retirer la confirmation propre à `find`, introduite par le [WI-043](../done/WI-043-outil-find.md). Un appel valide à l’outil proposé déclenche le parcours et la transmission du résultat sans confirmation, comme pour `ls`. Ne changer ni les fournisseurs, ni le choix initial des outils, ni le mécanisme de confirmation des autres actions.

## Contraintes

- Conserver la validation du motif et du départ avant parcours, le périmètre, les plafonds, les protections du disque, la trace locale et la conservation du résultat dans le contexte.
- Indiquer que `find` reste activé par défaut et peut transmettre des chemins, y compris masqués ou ignorés par Git, sans accord par appel. Il n’ouvre pas les fichiers. `/tools disable find` bloque les nouveaux parcours sans effacer les résultats précédents.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Avec un fournisseur simulé, vérifier le parcours et la relance sans confirmation, la transmission des seuls chemins, et l’absence de relance si l’appel est invalide ou si `find` est désactivé. Conserver les tests de parcours et de réutilisation du contexte du WI-043.

## Acceptation fonctionnelle — Auteur de Maki

- Demander à `find` de chercher un fichier dans un dossier fictif. Sans pression de touche intermédiaire, le fil affiche la trace et `/context` montre le chemin, sans contenu de fichier.
- Désactiver `find`, puis demander une nouvelle recherche. `find` n’est plus proposé et aucun nouveau résultat de recherche n’apparaît ; le précédent reste dans `/context`.
