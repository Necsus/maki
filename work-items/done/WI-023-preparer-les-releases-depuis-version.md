# WI-023 — Automatiser la préparation des releases depuis le fichier VERSION

## Objectif

Permettre à l’auteur de choisir la prochaine version dans une PR. Après fusion dans `main`, préparer le brouillon pour le commit fusionné sans demander à l’auteur de créer ni de pousser un tag. L’approbation de la signature et la publication restent deux décisions manuelles distinctes.

## Périmètre

Après validation du WI-020 et avant la première publication stable, adapter la [chaîne de release](../../.github/workflows/release.yml) et la [procédure de l’auteur](../../RELEASE.md). Le fichier `VERSION` à la racine contient une seule version stable sans préfixe, par exemple `0.1.0` pour le tag `v0.1.0`. Seul l’auteur choisit quand et comment l’incrémenter.

L’ajout initial de `VERSION` vaut demande de release au même titre qu’un changement de numéro. Ne pas introduire `0.1.0` comme simple valeur d’exemple sur `main`. Les compilations depuis les sources restent en mode `dev`.

## Contraintes

- Une fusion sans changement de `VERSION` ne prépare rien. Refuser un fichier supprimé, vide, ambigu ou incompatible avec le [format stable de Maki](../../internal/version/version.go). Comparer les composantes numériquement. Toute nouvelle version doit dépasser la précédente et les tags stables existants, même non publiés.
- Attendre la réussite des tests multiplateformes avant de créer le tag annoté sur le commit exact de la fusion. Utiliser ce même commit et ce même tag pour la construction, les installateurs et le brouillon, même si `main` avance entre-temps.
- Ne jamais déplacer ni supprimer un tag. En cas de relance, reprendre uniquement si le tag correspond au même commit. Éviter les doublons, y compris lors d’exécutions concurrentes. Ne jamais écraser un brouillon ou une release publiée.
- Conserver les protections des tags `v*` et de l’environnement `release`. Isoler le droit de créer le tag de l’accès à la clé de signature. La construction reste en lecture seule et la signature attend l’approbation humaine.
- Avant mise en œuvre, faire approuver l’identité autorisée à créer le tag et l’enchaînement des workflows. Un tag poussé avec `GITHUB_TOKEN` [ne déclenche pas le workflow `push` suivant](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/trigger-a-workflow#triggering-a-workflow-from-a-workflow). Ce WI n’autorise aucune modification de CI/CD, de permissions ou de secrets, ni envoi de tag ou publication sans accord spécifique.

## Validation technique — Agent

- Tester l’ajout initial, l’absence de changement, les entrées invalides, une régression, la réutilisation d’un numéro et le passage de `0.9.0` à `0.10.0`. Vérifier qu’un échec des tests empêche la création du tag.
- Simuler une interruption après création du tag, une relance après création du brouillon, deux exécutions concurrentes et un tag associé à un autre commit. Vérifier la reprise sans doublon ou l’arrêt explicite sans écriture en cas de conflit.
- En recette autorisée, vérifier les permissions effectives, la correspondance entre commit, tag et artefacts, l’attente avant signature et l’absence de publication automatique. Utiliser uniquement des données de recette. Suivre le [README](../../README.md#tests) si du code Go change.

## Acceptation fonctionnelle — Auteur de Maki

- Fusionner une PR sans modifier `VERSION` : aucun tag ni brouillon supplémentaire n’apparaît.
- Proposer une version invalide ou inférieure à la précédente : le contrôle explique le refus et aucun tag n’est créé.
- Fusionner une PR avec une nouvelle version de recette : après les tests, le tag correspondant pointe sur le commit fusionné et le workflow attend mon approbation avant signature.
- Approuver la signature : un seul brouillon contient les notes et les fichiers attendus pour cette version. Il reste non publié.
- Relancer la préparation de cette même version : le tag reste sur le même commit et le brouillon existant reste intact.
