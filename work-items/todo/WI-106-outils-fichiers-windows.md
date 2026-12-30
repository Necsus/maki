# WI-106 — Supporter les outils de fichiers en lecture sous Windows

## Objectif

Rendre `read`, `ls`, `find` et `grep` disponibles et confinés sous Windows avec les mêmes garanties de sécurité que sur Unix (refus des symlinks et jonctions, `.agentignore`, exactitude de casse, double vérification avant/après lecture), sans dépendance supplémentaire.

## Périmètre

Lot 1 (ce WI) :
- Socle de confinement Windows dans `internal/agent/` fondé sur `golang.org/x/sys/windows` (déjà dans `go.mod`) : `tool_root_windows.go`, `read_ignore_windows.go`, `read_windows.go`, `ls_windows.go`, `find_windows.go`, `grep_windows.go`.
- Validation et normalisation des chemins Windows dans `tool_scope_windows.go` (lettres de lecteur `C:\`/`C:/`, refus des chemins UNC, périphériques `\\?\`/`\\.\`, flux alternatifs `:`, noms réservés Windows, points ou espaces finaux, `..`).
- Tests natifs Windows dans `internal/agent/tool_scope_windows_test.go`.

Exclu (Lot 2 séparé) : `edit` et `write` (écritures atomiques sous Windows), qui conservent `edit_unsupported.go`. Les chemins UNC restent refusés.

## Contraintes

- Ouvrir chaque composant relativement à son dossier parent avec `NtCreateFile` et `FILE_OPEN_REPARSE_POINT`, sans suivre aucun lien symbolique ni aucune jonction NTFS.
- Vérifier l’identité des fichiers et dossiers par handle (`VolumeSerialNumber`, `FileIndexHigh/Low`, `NumberOfLinks == 1`, attributs, taille, `LastWriteTime`, `ChangeTime`) avec double vérification avant et après lecture.
- Collecter et revérifier les règles `.agentignore` sur chaque dossier traversé ; contrôler la casse exacte des noms malgré NTFS insensible à la casse.
- Conserver les mêmes règles par défaut pour tous les fournisseurs et les mêmes limites, budgets et messages que sur Unix.
- Conserver les stubs `*_unsupported.go` pour les plateformes autres que Darwin, Linux et Windows.

## Validation technique — Agent

- Exécuter `go test ./...` sur Windows (sans serveur ni clé réelle).
- Tester nativement sous Windows : `read` dans le scope, découpage par lignes, `.agentignore` et exception, alias de casse refusé, lien dur (`Nlink > 1`) refusé, jonction/lien symbolique refusé lorsque le système autorise leur création, `ls`, `find`, `grep`, chemins extérieurs refusés sans accord et acceptés avec accord, chemins UNC/ADS/noms réservés/`..` refusés.
- Vérifier la compilation croisée Linux et macOS (`GOOS=linux go test -c` / `GOOS=darwin go build ./...` sans laisser de binaire).

## Acceptation fonctionnelle — Auteur de Maki

- Lancer Maki sous Windows dans un dossier de données fictives : `/tools` montre `read`, `ls`, `find` et `grep` comme disponibles (et `edit`/`write` toujours indisponibles).
- Demander de trouver un fichier fictif avec `find` puis de le lire avec `read` : les deux outils s’exécutent sans confirmation `powershell` dans le dossier de lancement, et `/stats` affiche des colonnes stables.
- Demander la lecture d’un fichier exclu par `.agentignore` ou hors dossier de lancement : Maki demande un accord ponctuel (ou refuse sans accord).
