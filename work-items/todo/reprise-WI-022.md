# Reprise du WI-022

## Vérifié

### macOS

- Sur macOS `darwin/arm64`, deux binaires natifs de recette (`v0.0.1`, `v0.0.2`) construits à partir du dépôt, avec des manifestes signés par une clé de test créée en mémoire. Ce ne sont pas les artefacts du brouillon GitHub. Un transport Go temporaire a simulé GitHub et oMLX sans ouvrir de port. Les fichiers de recette et le `HOME` isolé ont été nettoyés ; aucune publication.
- `maki update --check` a proposé la seconde version sans l’installer. `maki update` a remplacé le binaire pendant qu’une session en mode texte répondait ; la même session a répondu après le remplacement sans vérification automatique. `maki update --rollback` a rétabli la version initiale sans requête. Une signature invalide et une archive tronquée ont laissé le binaire intact. Hors ligne, la vérification explicite a signalé l’échec.
- Le test de régression a reproduit la perte de l’empreinte de la sauvegarde après un blocage avant remplacement. La correction maintient la sauvegarde restaurable dans ce cas. `go test -count=1 ./...` passe sur macOS ; le test compile pour Linux et Windows (`amd64`, `arm64`), sans exécution native sur ces deux systèmes.
- En plein écran sur macOS, dans des pseudo-terminaux isolés : un GET à chacun de deux démarrages, sans astérisque pour une version identique puis avec un astérisque saumon à l’accueil et au pied de page pour `v0.0.2`. Avec `MAKI_NO_UPDATE_CHECK=1`, aucun GET avant `/update` ; la vérification manuelle a affiché les versions, les notes et le lien. « Later » a laissé le binaire intact et le message précédent a été transmis au tour suivant. Hors ligne simulé, la conversation a répondu avant le délai de 3 s, sans erreur visible ni relance. Aucun port ouvert ; dossiers temporaires nettoyés.
- Installation signée via `/update` sur macOS : aucun téléchargement d’archive avant confirmation, puis progression visible et `v0.0.2` installée avec `v0.0.1` sauvegardée. « Continue session » a gardé `v0.0.1` en cours et transmis le tour précédent au fournisseur simulé. Après avertissement de perte de contexte et confirmation du redémarrage, `v0.0.2` a démarré sans astérisque, avec un seul GET et un contexte vide. Clé de recette en mémoire uniquement ; pseudo-terminal et fichiers temporaires nettoyés.

### Windows

- Deux binaires Maki natifs `windows/amd64` (`v0.0.1`, `v0.0.2`), manifeste signé avec une clé de recette en mémoire, GitHub et Ollama simulés par un transport Go sans port ouvert. Installation et préférences temporaires, sans publication.
- `maki update --check` a annoncé `v0.0.2` sans installer. Un handle Windows ouvert sans partage de suppression a bloqué une tentative signée ; `maki.exe` est resté intact et aucune sauvegarde n’a été créée. Après libération du handle, `maki update` a installé `v0.0.2` et sauvegardé `v0.0.1`. Le même processus en mode texte (entrée redirigée) a répondu avant et après le remplacement, sans requête GitHub. Cet essai ne vérifie pas la conservation du contexte en plein écran.
- Hors ligne simulé, `maki update --check` a signalé l’échec. `maki update --rollback` a restauré `v0.0.1` à l’identique sans requête et sans modifier les préférences de recette. Le dossier d’installation temporaire a été supprimé.
- Les tests Go passent en natif, notamment le remplacement d’un exécutable en cours, la conservation d’une sauvegarde existante sous verrou et le refus d’une sauvegarde altérée.
- Dans un pseudo-terminal natif Windows (ConPTY), avec `MAKI_NO_UPDATE_CHECK=1`, aucune requête GitHub au démarrage. `/update` a affiché `v0.0.2` et ses notes. « Later » n’a déclenché aucun téléchargement et le binaire est resté inchangé. Le fournisseur simulé a reçu la première question et sa réponse avec la seconde question. Cet essai n’a utilisé aucune clé et n’a installé aucune mise à jour.
- Installation signée via `/update` sous ConPTY : aucun téléchargement avant confirmation, puis progression visible, `v0.0.2` installée et `v0.0.1` sauvegardée à l’identique. Le choix par défaut « Continue session » a gardé `v0.0.1` en cours avec l’indication de redémarrage. Le fournisseur simulé a reçu le premier échange avec la deuxième question.
- Après l’avertissement de perte de contexte et la confirmation de « Restart Maki », `v0.0.2` a démarré sans astérisque avec une seule vérification GitHub simulée. `/context` a affiché « Contexte vide. » et le fournisseur n’a reçu que la nouvelle question. Clé de recette en mémoire uniquement, pseudo-terminal fermé et installation temporaire supprimée.

## Reprise

Poursuivre les essais natifs sur Linux, puis couvrir les cas d’échec du WI non encore exercés entre deux versions signées. La simulation locale ne couvre pas le téléchargement HTTPS réel depuis GitHub.
