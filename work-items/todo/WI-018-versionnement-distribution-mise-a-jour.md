# WI-018 — Publier, installer et mettre à jour Maki

## Objectif

Permettre à l’auteur de préparer une version depuis un tag Git et à l’utilisateur de l’installer sans Go, puis de la mettre à jour depuis Maki ou le terminal sans interrompre sa conversation.

## Périmètre

1. **Version.** Le tag [SemVer](https://semver.org/lang/fr/) `vX.Y.Z` fait foi. Injecter la version et le commit à la compilation. Afficher la version à l’accueil et dans le pied de page. `maki --version` indique aussi le commit si disponible, le système et l’architecture. Un lancement depuis les sources affiche `dev`.
2. **Distribution.** Avec GitHub Actions et GoReleaser, vérifier les contributions sur push et pull request. Sur un tag de version, préparer un brouillon GitHub Releases avec notes, six archives (macOS, Linux et Windows, chacun en amd64 et arm64), manifeste SHA-256 et signature du manifeste. Fournir `install.sh` et `install.ps1` pour installer le bon binaire dans le compte utilisateur et le rendre accessible dans le `PATH`. Conserver le téléchargement manuel. Adapter le [README](../../README.md), le [guide](../../GUIDE.md) et la [procédure de publication](../../RELEASE.md) au parcours livré.
3. **Détection.** À chaque lancement interactif, vérifier une seule fois en arrière-plan si GitHub propose une version stable strictement plus récente. Ne pas conserver de cache entre les sessions ni programmer de vérification périodique. Afficher `vX.Y.Z*` pour la version en cours, avec un astérisque saumon, et indiquer la version proposée à l’accueil et dans le menu `/update`.
4. **Mise à jour.** Partager le même mécanisme entre `/update` et `maki update`. Dans la TUI, présenter les versions, les nouveautés et le lien vers les notes complètes. Permettre de différer ou de confirmer, puis afficher la progression. Après installation, proposer de continuer par défaut ou de redémarrer. En CLI, `maki update --check` vérifie sans installer et `maki update --rollback` restaure la version précédente.

**À confirmer avant exécution :**

- Les releases sont-elles accessibles sans authentification ? Proposition : GitHub Releases public, première version `v0.1.0`, publication manuelle du brouillon par l’auteur.
- Autoriser par défaut la vérification auprès de GitHub même avec un fournisseur local ?
- Valider les scripts d’installation plutôt que des installateurs graphiques, ainsi que l’origine de confiance des scripts et la gestion de la signature des versions avant toute distribution.

Hors périmètre : gestionnaires de paquets, installateurs graphiques, canal bêta, notarisation Apple, signature Authenticode et sauvegarde des conversations. Les changements de CI/CD, de permissions et de dépendances nécessitent un accord explicite. La gestion des clés et secrets, la création de tags distants et la publication réelle restent soumises à autorisation spécifique.

## Contraintes

- Les commandes de version et de mise à jour fonctionnent sans fournisseur ni modèle. Ne jamais remplacer un binaire de développement.
- Aucune vérification automatique en mode script, en développement ou avec `MAKI_NO_UPDATE_CHECK=1`. `/update` et `maki update --check` permettent toujours de lancer une nouvelle vérification explicite.
- Afficher la TUI sans attendre GitHub. Limiter la vérification automatique à 3 secondes. En cas d’échec, ne pas afficher d’erreur ni réessayer automatiquement. Une demande explicite distingue « déjà à jour » d’une vérification impossible. Ne transmettre ni contexte, ni profil, ni répertoire de travail. Ne pas proposer de brouillon, de préversion ou de retour à une version antérieure comme mise à jour.
- Ne jamais installer automatiquement. Ne pas confondre version en cours et version installée : après installation, remplacer l’astérisque par une indication de redémarrage nécessaire. Prévenir de la perte du contexte avant tout redémarrage demandé en cours de conversation.
- À l’installation comme à la mise à jour, vérifier avant exécution la signature du manifeste avec une clé publique de confiance, puis l’intégrité de l’archive correspondant à la version et à la plateforme attendues. Refuser toute incohérence. Ne pas demander d’élévation de privilèges.
- Empêcher les installations concurrentes, préserver le dernier binaire fonctionnel et prévoir la récupération après échec, y compris si Windows verrouille l’exécutable. Ne modifier ni les préférences ni les données d’authentification.

## Validation technique — Agent

- Suivre le [README](../../README.md#tests) : `go test ./...` doit réussir. Simuler les réponses GitHub, le temps et les événements de la TUI. Couvrir notamment `v0.9.0` face à `v0.10.0`, les préversions, le mode hors ligne, l’annulation et les terminaux étroits.
- Compter les requêtes simulées sur deux lancements interactifs rapprochés : une vérification automatique par lancement, aucune dans les modes exclus. Simuler une réponse lente : la TUI reste utilisable, la requête est annulée après 3 secondes et seule une demande explicite déclenche un nouvel essai pendant la session.
- Dans des répertoires temporaires, vérifier avec des données de test la sélection de l’archive, le rejet d’une signature invalide, d’un téléchargement incomplet et d’une mauvaise cible, la concurrence, les échecs de remplacement et la restauration. Le binaire précédent doit rester utilisable.
- Vérifier les six compilations, le contenu des archives et les métadonnées de version sans publier. Distinguer compilation croisée et exécution native. Vérifier les scripts et le remplacement sur les trois systèmes, notamment avec une session Windows ouverte.
- Vérifier que la CI des contributions ne peut pas publier et qu’un échec de contrôle empêche la préparation d’une release distribuable. Documenter les contrôles bloqués faute d’environnement ou d’autorisation, sans utiliser de clé réelle ni publier pour les contourner.

## Acceptation fonctionnelle — Auteur de Maki

- Lancer Maki depuis les sources : `dev` apparaît sans notification de mise à jour.
- Suivre `RELEASE.md` dans un environnement de recette autorisé : le tag produit un brouillon complet, invisible pour les clients tant que l’auteur ne le publie pas.
- Sur macOS, Linux et Windows, installer une version de recette sans Go ni droits administrateur. Dans un nouveau terminal, `maki --version` affiche la version et la cible attendues sans configuration de fournisseur.
- Lancer la version de recette, puis la relancer dès qu’une nouvelle version stable est disponible : sans délai d’attente entre les sessions, l’accueil et le pied de page affichent la version courante avec `*` après la vérification. `/update` présente la nouvelle version. Différer conserve le binaire et la conversation.
- Relancer l’ancienne version avec `MAKI_NO_UPDATE_CHECK=1` : aucun astérisque n’apparaît au démarrage. `/update` détecte la nouvelle version sur demande.
- Confirmer `/update` pendant une session avec du contexte : la progression puis la demande de redémarrage apparaissent. Continuer conserve le contexte. Au prochain lancement, la nouvelle version apparaît sans astérisque.
- Sur une autre installation de test, enchaîner `maki update --check`, `maki update` puis `maki update --rollback`. Vérifier avec `maki --version` que la version reste inchangée, avance puis revient à la précédente.
- Hors ligne, démarrer Maki avec un fournisseur local disponible : la saisie reste utilisable. `maki update --check` explique que la vérification a échoué sans annoncer que Maki est à jour.
- Présenter une archive de recette altérée : l’installation est refusée et la version précédente démarre toujours.
