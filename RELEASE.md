# Publier une version de Maki

> **Avant la première version :** vérifie que les releases de `github.com/necsus/maki` sont publiques et applique la [configuration GitHub](#configuration-unique). Ne publie pas de version non signée.

## 1. Choisir la version dans une PR

Ajoute `VERSION` à la racine lorsque tu veux préparer la première version. Mets-y une seule ligne, par exemple `0.1.0` pour le tag `v0.1.0`, sans `v`, suffixe, espace ni zéro initial superflu. Pour une version suivante, modifie cette ligne. Le numéro doit dépasser la version précédente et tous les tags stables, même non publiés. Le contrôle **Check VERSION in the proposed merge** explique les refus avant fusion.

N’ajoute pas `VERSION` comme exemple : sa première fusion dans `main` déclenche la préparation. Une fusion qui ne modifie pas le fichier ne crée rien. Un binaire compilé localement reste en mode `dev`.

## 2. Suivre la préparation sur GitHub

Après fusion, ouvre **Actions → Prepare release** et vérifie que le SHA correspond au commit résultant de la fusion dans `main`. Après réussite des tests sur Linux, macOS et Windows, l’App crée un tag annoté sur ce commit. Tu n’as pas de tag à créer ni à pousser. **Release** démarre sur ce tag, reteste le code, construit les archives et attend l’approbation de la signature.

### Reprendre après un échec

- Si le tag n’existe pas, corrige le problème de configuration si nécessaire puis relance **Prepare release** sur le **même run**. Si c’est le code ou le numéro qui est à corriger, passe par une PR. Si un numéro plus élevé a déjà été tagué, l’ancien numéro ne pourra plus être créé.
- Si le tag existe et pointe sur le bon commit, relance **Release** sur ce tag. Si aucun run n’a démarré, déclenche-le explicitement avec `gh workflow run release.yml --ref <tag>`, après avoir remplacé `<tag>` par le tag exact. N’utilise pas `main`. Si le tag pointe ailleurs, arrête-toi : ne le déplace pas et ne le supprime pas.
- Si un brouillon ou une release existe déjà, la relance n’y touche pas. Après une interruption pendant l’envoi des fichiers, un brouillon peut être incomplet : laisse-le non publié et vérifie ce qui manque avant de décider de la suite. Ne crée pas de deuxième brouillon manuellement.

## 3. Relire le brouillon sur GitHub

- [ ] Dans **Actions**, contrôle le commit, le tag et les résultats des tests avant d’approuver la signature dans l’environnement `release`. Attends la réussite du workflow.
- [ ] Dans **Releases**, ouvre le brouillon correspondant et relis les nouveautés, les correctifs et les éventuelles actions requises pour les utilisateurs.
- [ ] Vérifie la présence des six archives (macOS, Linux et Windows, chacun en x64 et ARM64), de `checksums.txt`, de `checksums.txt.sig`, de `install.sh` et de `install.ps1`.
- [ ] Télécharge une archive du brouillon et [vérifie sa signature et son empreinte](#vérifier-une-archive). Extrais-la dans un dossier de recette et lance le binaire avec `--version`. Le tag et le commit doivent correspondre. Les installateurs utilisent des URL publiques : ils ne fonctionneront qu’après publication.
- [ ] Vérifie que le brouillon est marqué comme dernière version stable et que **Set as a pre-release** est décoché.

Si un contrôle échoue, laisse la publication en brouillon. Sinon, clique sur **Publish release**. C’est cette action qui rend la version disponible aux utilisateurs.

## 4. Vérifier la mise à jour

Sur une installation de test de la version précédente, lance :

```sh
maki update --check
maki update
maki --version
```

La première commande doit annoncer la nouvelle version sans l’installer. Après la mise à jour, la dernière doit afficher la version publiée.

Pour la toute première publication, teste les [installateurs publiés](README.md#installer-une-version-publiée) dans des comptes de recette et vérifie `maki --version`. Les fichiers de `scripts/` sont des modèles, pas les installateurs générés.

## Configuration unique

1. Protège `main` : exige une PR relue et le contrôle `version` avant fusion. **Prepare release** fait confiance au contenu fusionné ; n’autorise pas les pushes directs ou forcés.
2. Installe une [GitHub App](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/registering-a-github-app) dédiée, uniquement sur Maki, avec `Contents: Read and write` et aucune autre permission optionnelle. GitHub ne propose pas de permission limitée à la création des tags. Pour `v*`, utilise deux règles actives : une règle qui restreint la [création](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/creating-rulesets-for-a-repository), avec l’App comme seule exception, et une qui interdit les mises à jour et suppressions, sans exception pour l’App. Vérifie les règles qui se recouvrent avant toute recette.
3. Réserve l’environnement GitHub `release-tag` à la branche `main` uniquement. Configure la variable d’environnement Actions `MAKI_TAG_APP_CLIENT_ID` (Client ID de l’App) et le secret d’environnement `MAKI_TAG_APP_PRIVATE_KEY` (clé privée de l’App au format PEM). Ces identifiants ne servent qu’au job qui pousse le tag. Le jeton de l’App permet de déclencher **Release**, contrairement au `GITHUB_TOKEN`.
4. Garde l’environnement GitHub `release` réservé aux tags `v*` protégés, sans branche autorisée, avec une approbation humaine avant signature. Conserve dans cet environnement le secret `MAKI_SIGNING_KEY` : clé privée PEM de signature utilisable par OpenSSL sans interaction. La variable de dépôt `MAKI_RELEASE_CERT` contient le certificat public X.509 RSA correspondant (2048, 3072 ou 4096 bits), DER en base64 sur une ligne. Ne rends aucune des deux clés privées accessible à l’autre workflow, au dépôt ou aux journaux.

Vérifie cette configuration sur un dépôt de recette, pas en ajoutant une version factice dans `main`. Fais notamment avancer `main` pendant les tests, y compris avec une modification de `.github/workflows/` : des [refus de GitHub](https://github.com/orgs/community/discussions/109715) ont été signalés lorsqu’un jeton sans permission `Workflows: write` tague un ancien commit. En cas de refus, garde le SHA initial et décide séparément s’il faut élargir les permissions de l’App. Ne retague pas la nouvelle tête de `main` pour contourner l’erreur.

Crée les brouillons par **Release** uniquement : la mise en file sérialise ses exécutions, pas les écritures effectuées ailleurs.

Publie le certificat public par un canal de confiance indépendant. Le binaire et les installateurs épinglent ce certificat. Changer de clé sans transition empêcherait les versions déjà distribuées de vérifier les suivantes.

## Vérifier une archive

Avec le certificat public de confiance `maki-release.der` et les fichiers de la release dans le même dossier :

```sh
openssl x509 -inform DER -in maki-release.der -pubkey -noout > public.pem
openssl dgst -sha256 -verify public.pem -signature checksums.txt.sig checksums.txt
openssl dgst -sha256 maki_0.1.0_darwin_arm64.tar.gz
```

Sous Windows PowerShell avec OpenSSL, utilise `-out public.pem` à la place de `> public.pem` pour éviter l’encodage UTF-16 de la redirection. Adapte le nom de l’archive. Arrête-toi si la signature n’affiche pas `Verified OK` ou si le SHA-256 ne correspond pas à la ligne du même nom dans `checksums.txt`.

## Contrôles locaux sans publication

Pour contrôler la compilation sans clé de signature, dans un répertoire temporaire de sortie, depuis la racine du dépôt :

```sh
out=$(mktemp -d)
for os in darwin linux windows; do
  for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "$out/maki-$os-$arch" ./cmd/maki || exit 1
  done
done
```

Ces binaires restent en mode `dev`. Pour contrôler localement la version injectée, sans signature ni requête réseau :

```sh
go build -trimpath -ldflags "-X github.com/necsus/maki/internal/version.Tag=v0.1.0 -X github.com/necsus/maki/internal/version.commit=$(git rev-parse HEAD)" -o "$out/maki-test" ./cmd/maki
"$out/maki-test" --version
```

Ce dernier binaire doit afficher `v0.1.0`, le début du commit et la cible locale. Ne le distribue pas. Une compilation croisée ne valide ni une installation native ni la signature.
