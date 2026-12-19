# Recette du WI-021

Recette locale effectuée avec les archives signées du brouillon `v0.0.1` et le certificat public de recette `maki-release.der` (`c9bf3bad8dd5f27c451c3ac39d0fef020e1502f1e723e8dde98d7991fdebb31b`), sans publication GitHub. Voir [reprise-WI-021.md](reprise-WI-021.md) pour le détail des architectures testées et des limites.

- [ ] Sur macOS (`darwin/arm64`), exécuter `install.sh` de recette sans Go ni `sudo` dans un `HOME` isolé, puis ouvrir un nouveau terminal : `maki --version` affiche `Maki v0.0.1 (02d1f28697e2) darwin/arm64`.
- [x] Sur Linux (`linux/amd64`), reproduire l’installation sans Go ni `sudo` dans un `HOME` isolé : `maki --version` fonctionne depuis un nouveau terminal et affiche `Maki v0.0.1 (02d1f28697e2) linux/amd64`.
- [ ] Sur Windows (`windows/amd64`), exécuter `install.ps1` de recette sans élévation : dans un nouveau terminal, `maki --version` affiche `Maki v0.0.1 (02d1f28697e2) windows/amd64` sans demander de fournisseur.
- [ ] Relancer l’installateur sur un compte déjà équipé : il échoue en conservant le binaire et le `PATH`, et oriente vers `maki update`.
- [ ] Présenter une archive de recette altérée à l’installateur : l’installation échoue avant l’extraction et l’exécution du binaire, sans installer de fichier.
- [ ] Suivre la [procédure manuelle](../../README.md#installer-une-version-publiée) et [RELEASE.md](../../RELEASE.md#vérifier-une-archive) dans un dossier vierge : après vérification de la signature (`Verified OK`), du SHA-256 et de `tar -tf`, l’extraction puis `maki --version` affichent `v0.0.1` et la plateforme attendue.
