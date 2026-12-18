# Publier une version de Maki

> **Avant le premier tag :** vérifie que les releases de `github.com/necsus/maki` sont publiques, que les tags `v*` sont protégés et que la [signature est configurée](#configuration-unique). Ne publie pas de version non signée.

## 1. Choisir la version

Consulte la dernière version stable dans **GitHub → Releases**. Pour la première édition, utilise `v0.1.0`. Ensuite, par exemple, à partir de `v0.1.0` :

- `v0.1.1` pour un correctif ;
- `v0.2.0` pour une nouvelle fonctionnalité.

Remplace `v0.1.0` dans les commandes ci-dessous par la version choisie.

## 2. Vérifier le code à publier

À la racine du dépôt, sur le commit que tu veux publier :

```sh
git status --short
git log -1 --oneline
go test ./...
```

Continue uniquement si la première commande n’affiche rien, si le commit est bien celui validé sur GitHub et si tous les tests passent.

## 3. Créer et pousser le tag

```sh
git tag -a v0.1.0 -m "Maki v0.1.0"
git push origin refs/tags/v0.1.0
```

Si le tag existe déjà, arrête-toi et vérifie le commit associé. Ne déplace pas le tag.

## 4. Relire le brouillon sur GitHub

- [ ] Dans **Actions**, contrôle le commit, le tag et les résultats des tests avant d’approuver la signature dans l’environnement `release`. Attends la réussite du workflow.
- [ ] Dans **Releases**, ouvre le brouillon correspondant et relis les nouveautés, les correctifs et les éventuelles actions requises pour les utilisateurs.
- [ ] Vérifie la présence des six archives (macOS, Linux et Windows, chacun en x64 et ARM64), de `checksums.txt`, de `checksums.txt.sig`, de `install.sh` et de `install.ps1`.
- [ ] Télécharge une archive du brouillon et [vérifie sa signature et son empreinte](#vérifier-une-archive). Extrais-la dans un dossier de recette et lance le binaire avec `--version`. Le tag et le commit doivent correspondre. Les installateurs utilisent des URL publiques : ils ne fonctionneront qu’après publication.
- [ ] Vérifie que le brouillon est marqué comme dernière version stable et que **Set as a pre-release** est décoché.

Si un contrôle échoue, laisse la publication en brouillon. Sinon, clique sur **Publish release**. C’est cette action qui rend la version disponible aux utilisateurs.

## 5. Vérifier la mise à jour

Sur une installation de test de la version précédente, lance :

```sh
maki update --check
maki update
maki --version
```

La première commande doit annoncer la nouvelle version sans l’installer. Après la mise à jour, la dernière doit afficher la version publiée.

Pour la toute première publication, teste les [installateurs publiés](README.md#installer-une-version-publiée) dans des comptes de recette et vérifie `maki --version`. Les fichiers de `scripts/` sont des modèles, pas les installateurs générés.

## Configuration unique

Réserve l’environnement GitHub `release` aux tags protégés et exige une approbation avant signature. Dans les paramètres Actions, configure :

- la variable de dépôt `MAKI_RELEASE_CERT` : certificat public X.509 RSA (2048, 3072 ou 4096 bits), DER en base64 sur une ligne ;
- le secret d’environnement `MAKI_SIGNING_KEY` : clé privée PEM correspondante utilisable par OpenSSL sans interaction. Ne la place jamais dans le dépôt ou les journaux.

Publie le certificat public par un canal de confiance indépendant. Le binaire et les installateurs épinglent ce certificat. Changer de clé sans transition empêcherait les versions déjà distribuées de vérifier les suivantes. N’autorise pas un tag dont le code ou le workflow n’a pas été relu.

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
