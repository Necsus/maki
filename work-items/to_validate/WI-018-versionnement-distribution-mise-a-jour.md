# WI-018 — Identifier la version de Maki et vérifier les mises à jour depuis les sources

## Objectif

Reconnaître le binaire en cours et pouvoir vérifier les mises à jour sans risquer de remplacer une version de développement ni de perdre sa conversation.

## Périmètre

- `--version`, accueil, pied de page et résumé `-debug`. Depuis les sources, la version est `dev`. Un binaire compilé peut recevoir un tag stable `vX.Y.Z` et un commit.
- Commandes `/update` et `update --check`, annulation et refus de l’installation ou de la restauration en développement.
- Tests locaux du comportement d’une version stable, avec GitHub simulé et fichiers temporaires. Ces tests ne prouvent pas le fonctionnement d’une distribution signée.

Les archives et la CI relèvent du WI-019, la signature et le brouillon GitHub du WI-020, l’installation du WI-021 et la mise à jour entre deux versions distribuées du WI-022.

## Contraintes

- Ne pas contacter automatiquement GitHub en développement, en mode texte ou avec `MAKI_NO_UPDATE_CHECK=1`. Une vérification explicite reste possible, sans transmettre de conversation, de modèle, de profil ni de répertoire de travail.
- Les commandes CLI de maintenance ne doivent exiger ni modèle ni fournisseur. Une vérification impossible doit se distinguer d’une version à jour.
- En plein écran, ne pas envoyer `/update` au modèle. Ne jamais remplacer un binaire `dev`.

## Validation technique — Agent

- Suivre le [README](../../README.md#tests) : `go test ./...` doit réussir. Vérifier la sortie de `--version` depuis les sources et les métadonnées d’un [binaire local de test](../../RELEASE.md#contrôles-locaux-sans-publication).
- Vérifier le positionnement de la version, les couleurs du résumé `-debug`, l’astérisque et le redimensionnement. Simuler l’offre de mise à jour, son annulation et l’état en attente de redémarrage.
- Avec un transport simulé, couvrir deux démarrages rapprochés, la désactivation, le délai de trois secondes sans relance, les erreurs réseau, les brouillons, les préversions et l’ordre `v0.9.0` / `v0.10.0`.
- Vérifier le refus de remplacement en `dev`. Sur fichiers temporaires, contrôler le refus sans certificat de confiance, les archives incorrectes, le verrouillage, l’échec de remplacement et la restauration locale.

## Acceptation fonctionnelle — Auteur de Maki

- Exécuter `go run ./cmd/maki --version` : Maki affiche `dev`, le système et l’architecture, avec le commit si disponible, sans ouvrir de menu.
- Ouvrir Maki dans un terminal large : `dev` apparaît à droite de la dernière ligne du logo et dans le pied de page, sans astérisque.
- Réduire la largeur à 34 colonnes puis la rétablir : `Version` et `dev` s’alignent avec `Provider` et `Model` sous le logo, puis `dev` revient à droite du logo sans doublon.
- Lancer `-debug` avec un modèle local et les traces dans le même terminal : le résumé sans logo aligne `Version`, `Provider` et `Model`, avec les libellés gris et les valeurs vertes si les couleurs sont actives.
- Saisir `/u` puis appuyer sur `Échap` : la suggestion `/update` apparaît puis se ferme sans exécuter la commande ni effacer `/u`.
- Dans une conversation, comparer `/context` avant et après `/update` puis `Échap` : Maki indique la dernière version stable ou l’impossibilité de vérifier, sans proposer d’installation en `dev`. Le contexte est inchangé.
- Exécuter `go run ./cmd/maki update --check` : la commande indique la dernière version stable ou explique l’échec de la vérification, sans demander de modèle ni installer de binaire.
- Exécuter `go run ./cmd/maki update` puis `go run ./cmd/maki update --rollback` : les deux commandes refusent de remplacer le binaire de développement. `--version` affiche toujours `dev`.
