# Recette du WI-018 — Version et vérification depuis les sources

Depuis la racine du dépôt, utilise un terminal d’au moins 80 × 24 avec les couleurs activées. Pour le plein écran, lance `go run ./cmd/maki -model NOM_DU_MODELE` avec un modèle Ollama local disponible. Pour le contrôle debug, ajoute `-debug` à cette commande sans rediriger `stderr`. Ne saisis aucune donnée sensible dans les traces.

Les deux vérifications explicites (`/update` et `update --check`) tentent de joindre GitHub. Sans release publique ou hors ligne, une erreur explicite est attendue. Aucune installation, signature ou publication n’est nécessaire. Seul l’auteur coche les cases.

- [ ] Exécuter `go run ./cmd/maki --version` : Maki affiche `dev`, le système et l’architecture, avec le commit si disponible, sans ouvrir de menu.
- [ ] Ouvrir Maki dans un terminal large : `dev` apparaît à droite de la dernière ligne du logo et dans le pied de page, sans astérisque.
- [ ] Réduire la largeur à 34 colonnes puis la rétablir : `Version` et `dev` s’alignent avec `Provider` et `Model` sous le logo, puis `dev` revient à droite du logo sans doublon.
- [ ] Lancer `-debug` avec un modèle local et les traces dans le même terminal : le résumé sans logo aligne `Version`, `Provider` et `Model`, avec les libellés gris et les valeurs vertes si les couleurs sont actives.
- [ ] Saisir `/u` puis appuyer sur `Échap` : la suggestion `/update` apparaît puis se ferme sans exécuter la commande ni effacer `/u`.
- [ ] Dans une conversation, comparer `/context` avant et après `/update` puis `Échap` : Maki indique la dernière version stable ou l’impossibilité de vérifier, sans proposer d’installation en `dev`. Le contexte est inchangé.
- [ ] Exécuter `go run ./cmd/maki update --check` : la commande indique la dernière version stable ou explique l’échec de la vérification, sans demander de modèle ni installer de binaire.
- [ ] Exécuter `go run ./cmd/maki update` puis `go run ./cmd/maki update --rollback` : les deux commandes refusent de remplacer le binaire de développement. `--version` affiche toujours `dev`.
