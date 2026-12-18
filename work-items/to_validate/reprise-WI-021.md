# Reprise du WI-021

Note conservée pour la recette : elle précise le protocole de recette locale convenu sans publication GitHub, l’empreinte du certificat de test, les architectures exécutées ou non exécutées nativement et les limites observées.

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

### macOS (`darwin/arm64` sur Mac Apple Silicon M5, LibreSSL 3.3.6 et bsdtar 3.5.3, `HOME` jetable, sans Go ni `sudo`)

- `scripts/install.sh` rendu avec `v0.0.1` et `MAKI_RELEASE_CERT` (`c9bf3bad8dd5f27c451c3ac39d0fef020e1502f1e723e8dde98d7991fdebb31b`) : `sh -n` OK, installation dans `$HOME/.local/bin/maki` (droits `0700`), aucun dossier temporaire résiduel, préférences existantes dans `$HOME/Library/Application Support/maki` préservées.
- Profils shell vérifiés sans Go : `zsh` (`~/.zshrc` et `ZDOTDIR/.zshrc`, `zsh -i` et `zsh -l -i`), `bash` (`~/.bash_profile`, `bash -l`), shell inconnu (`SHELL=/bin/sh` sans modification de profil) et motif `printf '%s\n' "$script" | sh` du `README.md`. Dans chaque nouveau shell, `maki --version` renvoie `Maki v0.0.1 (02d1f28697e2) darwin/arm64`. Recharger `.zshrc` (y compris avec `$HOME/.local/bin/` déjà dans `PATH`) ne duplique pas l’entrée.
- Seconde installation et lien symbolique cassé à `~/.local/bin/maki` refusés (`Already installed. Use .../maki update.`), sans requête réseau, binaire et `.zshrc` inchangés.
- Sélection de cible vérifiée par `uname` simulé (`darwin/arm64`, `darwin/amd64`, `linux/amd64`, `linux/arm64`) et rejet du modèle brut (`@TAG@`), d’un OS inconnu (`FreeBSD`) et d’un CPU inconnu (`i386`).
- Cas d’erreur tous refusés sans installation, sans écriture de `.zshrc` ni dossier temporaire résiduel : signature altérée par octet modifié ou tronquée à 383 octets (arrêt après 2 requêtes), manifeste altéré (2 requêtes), archive altérée, téléchargement interrompu (`curl` code 18) ou tronqué, archive d’une autre cible (`linux/amd64` ou `darwin/amd64`).
- Deux installations simultanées : un seul succès, second refusé par `ln`, binaire intact, aucun résidu et une seule ligne dans `.zshrc`.
- Écart trouvé et corrigé : sous macOS LibreSSL 3.3.6, `openssl x509 ... -pubkey -noout -out public.pem` écrit la clé publique sur stdout sans créer `public.pem`. `RELEASE.md` rétablit `> public.pem` dans le bloc `sh` et indique `-out public.pem` pour Windows PowerShell. Procédure manuelle ensuite vérifiée à l’identique (`Verified OK`, SHA-256, `tar -tf` = `maki`, `tar -xf`, `./maki --version` = `Maki v0.0.1 (02d1f28697e2) darwin/arm64`).
- Remarque LibreSSL 3.3.6 : `openssl dgst -verify` lit exactement la taille du module RSA (384 octets pour RSA-3072) dans `-signature` et ignore d’éventuels octets ajoutés après le 384e octet. Une signature tronquée ou dont un octet est modifié échoue bien (`Verification Failure`).

## Architectures non exécutées nativement

- `darwin/amd64` (sélection d’archive et vérification de signature/SHA-256 contrôlées par simulation de `uname`, exécution du binaire refusée sur ARM64 sans Rosetta) ;
- `linux/arm64` (sélection d’URL contrôlée par simulation de `uname`, binaire non exécuté nativement) ;
- `windows/arm64` (sélection de cible contrôlée hors ligne sous PowerShell 7, binaire non exécuté nativement).

Prochain point : [recette fonctionnelle de l’auteur](controles-WI-021-installation-multiplateforme.md). Ne pas publier le brouillon `v0.0.1` signé avec la clé de test.
