# Reprise du WI-022

## Vérifié

- Sur macOS `darwin/arm64`, deux binaires natifs de recette (`v0.0.1`, `v0.0.2`) construits à partir du dépôt, avec des manifestes signés par une clé de test créée en mémoire. Ce ne sont pas les artefacts du brouillon GitHub. Un transport Go temporaire a simulé GitHub et oMLX sans ouvrir de port. Les fichiers de recette et le `HOME` isolé ont été nettoyés ; aucune publication.
- `maki update --check` a proposé la seconde version sans l’installer. `maki update` a remplacé le binaire pendant qu’une session en mode texte répondait ; la même session a répondu après le remplacement sans vérification automatique. `maki update --rollback` a rétabli la version initiale sans requête. Une signature invalide et une archive tronquée ont laissé le binaire intact. Hors ligne, la vérification explicite a signalé l’échec.
- Le test de régression a reproduit la perte de l’empreinte de la sauvegarde après un blocage avant remplacement. La correction maintient la sauvegarde restaurable dans ce cas. `go test -count=1 ./...` passe sur macOS ; le test compile pour Linux et Windows (`amd64`, `arm64`), sans exécution native sur ces deux systèmes.

## Reprise

Vérifier ensuite le parcours plein écran sur macOS, dont le contrôle automatique sur deux démarrages, le report de `/update`, le maintien du contexte et le redémarrage. Restent aussi les essais natifs Linux et Windows et les cas d’échec du WI non encore exercés avec des binaires signés. La simulation locale ne couvre pas le téléchargement HTTPS réel depuis GitHub.
