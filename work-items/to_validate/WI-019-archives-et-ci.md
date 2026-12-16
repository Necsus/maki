# WI-019 — Vérifier les six archives de Maki et la CI sans publier

## Objectif

Savoir si un même commit produit les six archives attendues et si les contributions sont contrôlées sans droit de publication.

## Périmètre

Reprendre [la CI](../../.github/workflows/ci.yml), [la configuration GoReleaser](../../.goreleaser.yaml) et la préparation des archives du [workflow de release](../../.github/workflows/release.yml). Les six compilations locales du WI-018 ont réussi. Il reste à exécuter la CI, à vérifier les archives réellement produites par GoReleaser et à corriger les écarts constatés. Mettre à jour les [contrôles locaux](../../RELEASE.md#contrôles-locaux-sans-publication) si nécessaire.

## Contraintes

- Cibles : macOS, Linux et Windows, chacune en `amd64` et `arm64`. Utiliser le même tag stable `vX.Y.Z` et le même commit pour toutes les cibles.
- Utiliser une copie de travail isolée pour les essais de version. Aucun tag distant, secret de signature, brouillon ni publication. Ne pas assouplir les protections du workflow de production pour effectuer un essai.
- La CI des push de branche et des pull requests doit rester en lecture seule, sans accès à la signature. Toute modification de CI/CD, de permissions ou de dépendances demande un accord explicite.

## Validation technique — Agent

- Suivre le [README](../../README.md#tests). Vérifier sur des exécutions autorisées que les tests passent sur les trois systèmes et que la CI des contributions ne peut pas publier. Distinguer les tests natifs des compilations croisées.
- Valider la configuration avec la version de GoReleaser du workflow. Produire les archives sans publication, avec des données de test non sensibles. Vérifier les six noms, le format, la cible de chaque exécutable et les permissions Unix.
- Vérifier que chaque archive ne contient que `maki` ou `maki.exe`, que `checksums.txt` comporte une entrée SHA-256 exacte par archive et qu’une archive altérée échoue au contrôle. Vérifier le tag et le commit injectés sur les cibles exécutables.
- Vérifier qu’un test en échec ou une cible manquante bloque la préparation de la distribution. Consigner ce qui ne peut pas être exécuté faute d’outils ou de runners.

## Acceptation fonctionnelle — Auteur de Maki

- Consulter une exécution de CI sur une contribution de recette : les trois systèmes sont testés, sans étape de signature ni de publication.
- Examiner la sortie GoReleaser de recette : quatre archives `.tar.gz` et deux `.zip` couvrent exactement les six cibles. Le manifeste permet de vérifier chacune.
- Extraire l’archive de la machine de recette et lancer `maki --version` : le tag, le commit et la cible correspondent au build, sans démarrage d’un fournisseur.
- Examiner un essai avec une archive manquante ou corrompue : le contrôle échoue et aucun brouillon n’est créé.
