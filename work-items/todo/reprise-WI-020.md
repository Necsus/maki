# Reprise du WI-020

## Observé localement

Contrôles effectués sur `73cce2dd1b62`, sous Windows, sans clé privée, sans installation et sans action sur GitHub.

- `go test -count=1 ./...` passe. Un test Go temporaire chargé avec `go test -overlay` a exercé le vérificateur de Maki avec un vecteur public RSA/SHA-256 : les champs `RawTBSCertificate` et `Signature` de `gtsIntermediate`, vérifiés avec `gtsRoot` (fixtures `src/crypto/x509/verify_test.go` de Go 1.27.2). `openssl dgst -sha256 -verify` accepte aussi ce vecteur et le refuse après modification des octets ou remplacement du certificat. Ce sont des octets déjà signés, pas un vrai `checksums.txt`.
- Avec un transport HTTP simulé, `Install` refuse les octets modifiés, la signature altérée malgré un certificat valide, le certificat absent ou remplacé par `digicertRoot`, et le tag `v0.2.0-rc.1`. Aucun de ces cas ne télécharge d’archive ni ne remplace le binaire. Les tests existants couvrent aussi le refus d’un brouillon renvoyé par l’API simulée.
- Les commandes de contrôle et de rendu extraites de `release.yml` acceptent `v0.1.0` et le certificat public de test, puis refusent préversion, zéro de tête, tag trop long, certificat absent et base64 sans X.509. Le pipeline DER a été exécuté avec OpenSSL MSYS : l’OpenSSL MinGW de Git Bash échouait à lire ce même DER depuis un tube sous Windows. Les deux installateurs rendus ont le tag et le certificat exacts, sans marqueur restant ; `sh -n` et le parseur PowerShell les acceptent. Ils n’ont pas été exécutés.
- Six compilations directes `go build`, avec les champs injectés par GoReleaser, contiennent le certificat de test. Le binaire Windows amd64 affiche `Maki v0.1.0 (73cce2dd1b62) windows/amd64`. Cela ne valide pas les artefacts produits par le workflow distant.

## Bloqué : recette GitHub

La lecture de `release.yml` confirme `tests` → `build` → `draft`, sans condition qui ignore un échec amont, et `contents: write` déclaré uniquement pour `draft`. Restent à observer sur GitHub : échec amont qui saute effectivement `draft`, permissions effectives, attente de l’approbation, manifeste réel signé et vérifié, contenu du brouillon et exclusion par la requête publique `/releases/latest` du dépôt de recette. Le client Maki cible le dépôt officiel en dur ; le test simulé du client ne remplace pas la requête publique au dépôt de recette.

L’auteur a choisi le dépôt officiel `Necsus/maki` pour la recette et prend en charge la configuration de signature et l’envoi du tag. Avant l’essai, une requête anonyme confirme que le dépôt est public et `/releases/latest` renvoie `404`. Les tags proposés `v0.0.0-rc.1` (échec du contrôle amont) et `v0.0.0` (brouillon) n’existent pas, ni `v0.1.0`, à réserver pour la première publication. Les tags de recette seront publics même si le brouillon ne l’est pas.

Prochain point : vérifier que les tags sont protégés, que l’environnement `release` exige une [approbation](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments#required-reviewers) et que le certificat public de recette est disponible par un canal indépendant du brouillon. Suivre [`RELEASE.md`](../../RELEASE.md) jusqu’aux contrôles du brouillon, sans cliquer sur **Publish release**. Cette note n’autorise ni configuration distante, ni manipulation de clé privée, ni envoi de tag par l’agent.
