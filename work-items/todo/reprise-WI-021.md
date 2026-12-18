# Reprise du WI-021

## Décision de recette

- Recette locale avec les vraies archives signées du brouillon `v0.0.1` et le certificat public local `maki-release.der` (empreinte `c9bf3bad8dd5f27c451c3ac39d0fef020e1502f1e723e8dde98d7991fdebb31b`), sans publication GitHub. Le téléchargement est intercepté localement tout en contrôlant les URL officielles exactes.
- Le téléchargement HTTPS réel depuis `github.com/necsus/maki/releases/latest/download/...` n’est pas couvert par cette recette locale et restera à vérifier lors de la première publication stable (`v0.1.0`).

## Vérifié nativement

### Linux (`linux/amd64` via WSL 2 Ubuntu, `HOME` jetable, sans Go ni `sudo`)

- `scripts/install.sh` rendu avec `v0.0.1` et le certificat local : `sh -n` OK, installation dans `$HOME/.local/bin/maki` (droits `700`), aucun dossier temporaire résiduel.
- Nouveau shell `bash -i` sans Go : `maki --version` renvoie `Maki v0.0.1 (02d1f28697e2) linux/amd64`. Recharger `.bashrc` ne duplique pas `$HOME/.local/bin` dans `PATH`.
- Seconde installation refusée (`Already installed. Use .../maki update.`), binaire et `.bashrc` inchangés.
- Cas d’erreur tous refusés sans installation ni écriture de `.bashrc` : signature altérée (arrêt après 2 requêtes), manifeste altéré (2 requêtes), archive altérée, téléchargement tronqué, archive d’une autre plateforme.
- Deux installations simultanées : un seul succès, binaire intact et une seule ligne dans `.bashrc`.
- Procédure manuelle (`README.md` + `RELEASE.md`) : vérification OpenSSL (`Verified OK`), empreinte SHA-256, `tar -tf` (`maki` uniquement), `tar -xf` et `./maki --version` OK.

### Windows (`windows/amd64` sur `necsus` sans élévation, avec nettoyage vérifié)

- `scripts/install.ps1` rendu avec `v0.0.1` et le certificat local : syntaxe OK (PowerShell 5.1 et 7.6.11). Installation réelle dans `%LOCALAPPDATA%\Programs\Maki\maki.exe`, sans droits administrateur.
- Nouveau processus `pwsh` avec le `Path` registre rafraîchi (sans Go) : `maki --version` renvoie `Maki v0.0.1 (02d1f28697e2) windows/amd64`.
- Seconde installation refusée (`Already installed. Use ...\maki.exe update.`), binaire, `Path` et `%APPDATA%\maki` inchangés.
- Simulations hors ligne sous PowerShell 7 : cibles `amd64` / `arm64` / inconnue, signature altérée, manifeste/archive altérés, téléchargement tronqué, mauvaise cible, doublon `PATH` avec séparateur final et deux installations simultanées.
- Procédure manuelle avec `tar.exe` Windows : vérification OpenSSL, empreinte SHA-256, extraction et `.\maki.exe --version` OK.
- Nettoyage vérifié : `%LOCALAPPDATA%\Programs\Maki` supprimé et `HKCU\Environment\Path` restauré à l’identique (`ExpandString`, 1296 car.).
- Limite observée : `[Environment]::SetEnvironmentVariable` dans `install.ps1` réécrit `HKCU\Environment\Path` en `REG_SZ` (variables expansées) en échange de la notification `WM_SETTINGCHANGE`. La politique locale PowerShell 5.1 bloque l’exécution du script de test (non contournée).

## Restant avant passage en `to_validate/`

- **macOS (`darwin`)** : exécuter nativement `scripts/install.sh` (rendu avec `v0.0.1` et le certificat local) et la procédure manuelle sur le Mac, dans un compte ou `HOME` jetable sans Go ni `sudo`, puis noter l’architecture réellement exécutée (`arm64` ou `amd64`).
- Vérifier que les architectures non exécutées (`linux/arm64`, `windows/arm64` et l’autre architecture macOS) restent explicitement mentionnées comme non exécutées nativement.
