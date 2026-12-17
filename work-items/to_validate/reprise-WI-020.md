# Reprise du WI-020

## Recette sur `Necsus/maki`

L’auteur a configuré la signature de test, envoyé les tags, approuvé la signature et téléchargé les fichiers du brouillon. Le certificat public `CN=Maki Release TEST` a été conservé localement avant la signature, indépendamment du téléchargement. Son empreinte SHA-256 est `c9bf3bad8dd5f27c451c3ac39d0fef020e1502f1e723e8dde98d7991fdebb31b`.

- [v0.0.0-rc.1](https://github.com/Necsus/maki/actions/runs/50071334981) : refus du tag non stable après les tests, job `draft` ignoré.
- [v0.0.0](https://github.com/Necsus/maki/actions/runs/50072979226) : archive attendue absente, `draft` ignoré. La [PR #5](https://github.com/Necsus/maki/pull/5) impose depuis le tag déclencheur à GoReleaser.
- [v0.0.1](https://github.com/Necsus/maki/actions/runs/50084001078) sur `02d1f28697e20d60e9a2df864ef656574b748473` : trois plateformes et construction au vert. Attente de l’approbation de `release` observée avant la signature. Les captures des journaux montrent `Contents: read` pour `build` et `Contents: write` pour `draft`. La capture du brouillon montre le tag, les notes et les dix fichiers attendus, en plus des deux archives de sources de GitHub.

## Vérification indépendante des fichiers de `v0.0.1`

- `openssl dgst -sha256 -verify` accepte le manifeste signé en RSA-3072 et refuse un manifeste ou une signature dont un bit a changé, ainsi qu’une autre clé publique. Les six empreintes SHA-256 recalculées correspondent exactement au manifeste.
- Un test temporaire `go test -overlay` a exercé `internal/update` avec ces mêmes fichiers et un transport HTTP simulé. Le chemin de téléchargement accepte l’archive authentifiée et s’arrête avant la requête d’archive si le manifeste ou la signature est altéré, ou si le certificat est absent ou différent.
- Les six archives ont été décompactées avec le code de Maki. Chaque binaire contient le tag, le commit et le certificat attendus, et ses métadonnées Go correspondent à la plateforme. Seul le binaire Windows amd64 a été lancé : `Maki v0.0.1 (02d1f28697e2) windows/amd64`.
- Les installateurs ne figurent pas dans le manifeste signé. Ils correspondent octet pour octet aux modèles du commit vérifié après substitution du tag et du certificat local. Aucun marqueur restant. Syntaxe contrôlée sans exécution.
- Après création du brouillon, les requêtes anonymes `/releases/latest` et `/releases/tags/v0.0.1` renvoient `404`. Le binaire extrait répond à `update --check` par `GitHub : HTTP 404` (code 1), sans proposer de version. Ce contrôle ne démontre pas une mise à jour entre deux versions publiées.

Prochain point : [recette de l’auteur](controles-WI-020-signature-et-brouillon-github.md). Ne pas publier ce brouillon signé avec une clé de test. La configuration de recette ne doit pas servir à la première distribution publique.
