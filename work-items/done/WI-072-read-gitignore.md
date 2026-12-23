# WI-072 — Refuser la lecture des chemins ignorés par `.gitignore`

## Objectif

Empêcher `read` de transmettre le contenu d’un fichier ignoré par `.gitignore`, même si son nom a été communiqué au modèle par un futur `ls`. Ce WI est un prérequis du [WI-042](../todo/WI-042-outil-ls.md).

## Périmètre

Appliquer à `read` les règles des `.gitignore` situés entre la racine fixée au lancement et le dossier de la cible. Un chemin correspondant à une règle d’exclusion est refusé, même si Git le suit. Ne pas consulter l’index Git, les exclusions globales ni `.git/info/exclude`. Ne pas modifier le catalogue ni implémenter `ls` ici.

Avant réalisation, faire valider les limites de lecture des règles et le comportement si elles ne peuvent pas être évaluées. La proposition est de refuser la lecture dans ce cas, plutôt que d’ignorer des règles potentiellement applicables.

## Contraintes

- Conserver les restrictions actuelles de `read`, notamment le filtre de noms, le confinement au lancement et le refus des liens. Un appel autrement valide reste automatique ; aucune nouvelle confirmation ni modification des fournisseurs.
- Refuser avant de lire le contenu de la cible. Ne transmettre ni le contenu des `.gitignore` ni le motif d’exclusion applicable. Si un changement des règles ou de la cible est détecté pendant l’opération, ne transmettre aucun extrait.
- Respecter la portée des règles dans les sous-dossiers, leur ordre, les négations et le fait qu’une négation ne réinclut pas un fichier dont un dossier parent reste exclu. Ne pas suivre de lien pour charger un `.gitignore` et ne pas parcourir d’autres arborescences.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) sur des arborescences temporaires. Couvrir un fichier autorisé, un fichier ignoré, l’absence de `.gitignore`, les règles imbriquées, les négations, un parent exclu, un fichier de règles lié, inaccessible ou hors limite, et une substitution détectée pendant l’opération. Avec un fournisseur simulé, vérifier que ni l’extrait interdit ni les règles ne sont transmis.

## Acceptation fonctionnelle — Auteur de Maki

- Dans une arborescence d’essai, créer `visible.txt` et `cache.txt` avec des textes fictifs distincts, puis inscrire `cache.txt` dans `.gitignore`. Demander à `read` de lire chaque fichier dans un tour distinct : l’extrait de `visible.txt` est visible dans `/context`, tandis que `cache.txt` est refusé sans exposer son texte ni la règle.
- Déplacer la règle dans `docs/.gitignore`, avec un `cache.txt` à la racine et un dans `docs/`. Répéter les lectures : seul `docs/cache.txt` est refusé.
