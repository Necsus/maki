# Reprise WI-018

Choix validés : GitHub Releases public, `v0.1.0`, brouillon publié manuellement, GoReleaser et scripts Shell/PowerShell. Contrôle automatique aussi avec un fournisseur local. Pas d’autorisation de créer ou manipuler des clés, configurer les secrets, pousser un tag ou publier.

Vérifié localement : `go test ./...` (dont remplacement d’une copie en cours d’exécution sur macOS ARM64), diagnostics Go, six compilations croisées sans CGO et `--version` avec injection du tag et du commit. Syntaxe YAML et Bash des workflows et `sh -n scripts/install.sh` vérifiées. Les tests simulent GitHub et couvrent le refus sans certificat de confiance, pas une signature de release valide.

À reprendre avant recette : valider la configuration avec GoReleaser et les six archives produites, exécuter les contrôles natifs Windows/Linux et tester les installateurs et la chaîne de signature sur deux versions de recette autorisées. GoReleaser, PowerShell, actionlint et ShellCheck étaient absents. Aucune exécution de GitHub Actions, aucun tag ni publication. Le WI reste dans `todo/`.
