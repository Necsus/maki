# WI-021 — Installer une distribution signée sur macOS, Linux et Windows

## Objectif

Permettre une première installation depuis le terminal, sans Go ni droits administrateur, avec une commande `maki` disponible au lancement suivant.

## Périmètre

Reprendre les modèles [Shell](../../scripts/install.sh) et [PowerShell](../../scripts/install.ps1), les installateurs générés au WI-020 et le [parcours d’installation](../../README.md#installer-une-version-publiée), y compris le téléchargement manuel. Corriger les écarts observés sur les trois systèmes. Les mises à jour d’une installation existante relèvent du WI-022.

Prérequis : comptes de recette isolés, artefacts signés et accessibles aux scripts par un parcours de recette autorisé. Un brouillon privé ne suffit pas. Si nécessaire, convenir du moyen de tester les URL de distribution sans toucher aux utilisateurs réels.

## Contraintes

- N’exécuter que les installateurs issus d’une origine de confiance. Vérifier la signature du manifeste puis le SHA-256 de l’archive correspondant au tag, au système et au processeur avant exécution.
- Installer uniquement dans le compte de recette. Ne pas écraser une installation existante, dupliquer le `PATH` ou altérer les préférences et données d’authentification de Maki. Aucune élévation de privilèges.
- Aucun changement de compte réel, publication ou manipulation de secrets sans autorisation spécifique. Hors périmètre : gestionnaires de paquets, installateurs graphiques, notarisation Apple et Authenticode.

## Validation technique — Agent

- Valider la syntaxe Shell et PowerShell des scripts générés. Vérifier la sélection `amd64` / `arm64` pour chacun des trois systèmes et le rejet d’une cible inconnue.
- Tester nativement les deux scripts sur leurs systèmes respectifs avec des comptes jetables. Vérifier le chemin, les droits, le `PATH` dans un nouveau terminal et le comportement lors d’une seconde installation. Indiquer les architectures réellement exécutées.
- Simuler un téléchargement incomplet, une mauvaise cible, une signature ou une archive altérée et deux installations simultanées. Vérifier qu’aucun binaire non vérifié n’est exécuté ni installé et que l’installation existante reste utilisable.
- Vérifier que la procédure manuelle permet de contrôler puis d’extraire une archive sans exécuter de script distant.

## Acceptation fonctionnelle — Auteur de Maki

- Sur macOS, exécuter l’installateur officiel de recette sans Go ni `sudo`, puis ouvrir un nouveau terminal : `maki --version` affiche le tag attendu et la cible `darwin`.
- Sur Linux, reproduire l’installation sans Go ni `sudo` : `maki --version` fonctionne depuis un nouveau terminal et indique la cible `linux`.
- Sur Windows, exécuter l’installateur PowerShell sans élévation : dans un nouveau terminal, `maki --version` indique la cible `windows` sans demander de fournisseur.
- Relancer l’installateur sur un compte déjà équipé : il conserve le binaire et le `PATH` et oriente vers `maki update`.
- Présenter une archive de recette altérée : l’installation échoue avant l’exécution du binaire.
- Suivre la procédure manuelle sur un compte vierge : après vérification et extraction, `maki --version` indique le tag et la plateforme attendus.
