# Recette du [WI-019](WI-019-archives-et-ci.md)

Sur la machine Windows de recette, les chemins ci-dessous sont relatifs à `$env:TEMP\maki-wi019.7ez0eIaj`. Ces fichiers sont temporaires. GoReleaser `v2.12.7` a produit les archives avec le tag local `v0.1.0` sur le commit `5ba1b0135e75`. Ne pas distribuer ces binaires non signés.

- [ ] Consulter la [CI du push sur `necsus/dev`](https://github.com/Necsus/maki/actions/runs/49920628747) : `go test ./...` réussit sur Linux, macOS et Windows. Aucune étape ne signe ni ne publie de fichier.
- [ ] Examiner `src\dist` et recalculer les SHA-256 avec `Get-FileHash` : les quatre `.tar.gz` (darwin et linux) et les deux `.zip` (windows) couvrent chacun des trois systèmes en `amd64` et `arm64`. Chaque nom et son empreinte figurent exactement une fois dans `checksums.txt`.
- [ ] Extraire `src\dist\maki_0.1.0_windows_amd64.zip` dans un dossier vide et y lancer `.\maki.exe --version` : la commande affiche `Maki v0.1.0 (5ba1b0135e75) windows/amd64` puis se termine sans démarrer de fournisseur.
- [ ] Examiner `retest.KcDPBRcl\corrupt\gate.log` : les empreintes du ZIP Windows ARM64 diffèrent. Le contrôle échoue (code 1) avant la création d’un brouillon. Vérifier dans le [workflow de release](../../.github/workflows/release.yml) que `draft` dépend de la réussite de `build`.

## Portée des essais

La CI du push a exécuté les tests natifs et les compilations des deux architectures par système. Elle n’exécute pas le workflow de release. Aucune exécution sur pull request n’a été observée.

L’étape corrigée de contrôle des archives a été rejouée sous WSL, sans tag distant, signature ni brouillon. Seuls les binaires Windows et Linux `amd64` ont été lancés. Un test volontairement en échec a fait échouer `go test` en copie isolée. Le blocage de `build` après un échec de `tests` a été vérifié par lecture de `needs: tests`, sans déclencher de release sur GitHub.
