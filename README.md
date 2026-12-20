# Maki

Maki est un client de conversation en Go pour le terminal. Discute avec un modèle local via **Ollama** ou **oMLX**, ou utilise **OpenAI** avec un forfait ChatGPT éligible.

Que reçoit le modèle quand tu poses une deuxième question ? Maki te permet d’inspecter les messages envoyés à chaque tour, de suivre les tokens réutilisés et de voir les requêtes HTTP.

Le projet sert à comprendre comment fonctionne un agent de programmation. Avec un modèle Ollama compatible, tu peux suivre une [lecture d’essai autorisée](GUIDE.md#autoriser-une-lecture-dessai), de la demande du modèle à sa réponse finale.

[Guide d’utilisation](GUIDE.md) · [Cadrage du projet](CADRAGE.md) · [Licence MIT](LICENSE)

## Démarrage

Il te faut un terminal sous Windows, Linux ou macOS et un fournisseur accessible. Pour un modèle local, démarre le serveur avec au moins un modèle disponible. Pour OpenAI, tu peux te connecter avec ChatGPT depuis Maki.

### Installer une version publiée

Ces commandes nécessitent une [version stable publiée sur GitHub](https://github.com/necsus/maki/releases/latest). Avant la première publication, utilise les sources. Les installateurs pour x64 et ARM64 vérifient la signature du manifeste puis l’archive. Ils installent Maki pour ton compte, sans Go ni droits administrateur.

**macOS et Linux** (curl, OpenSSL, tar) :

```sh
script=$(curl -fsSL --proto '=https' --proto-redir '=https' https://github.com/necsus/maki/releases/latest/download/install.sh) &&
  printf '%s\n' "$script" | sh
```

**Windows** (PowerShell) :

```powershell
irm https://github.com/necsus/maki/releases/latest/download/install.ps1 | iex
```

Ces commandes exécutent un script distant. Utilise uniquement le dépôt officiel. Tu peux aussi télécharger et lire le script de la release avant de le lancer. Le script ajoute le dossier d’installation au `PATH` utilisateur si nécessaire (Bash, Zsh ou Windows). Ouvre un nouveau terminal, vérifie `maki --version`, puis lance `maki`.

**Installation manuelle, sans script distant.** Dans un dossier vide, télécharge `checksums.txt`, `checksums.txt.sig` et une seule archive de la même release : `darwin` pour macOS, `linux` ou `windows`, puis `amd64` pour x64 ou `arm64` pour ARM64. Obtiens le certificat public `maki-release.der` par un canal de confiance indépendant du téléchargement.

1. [Vérifie la signature et l’empreinte de l’archive](RELEASE.md#vérifier-une-archive). Arrête-toi au moindre écart.
2. Remplace `ARCHIVE` par le nom du fichier. `tar -tf ARCHIVE` doit afficher uniquement `maki` ou, sous Windows, `maki.exe`. Extrais-le avec `tar -xf ARCHIVE`.
3. Lance `./maki --version` ou `.\maki.exe --version` sous Windows. Vérifie le tag et la plateforme, puis place le binaire dans un dossier de ton `PATH` utilisateur sans écraser d’installation existante.

La version distribuée vérifie GitHub à chaque lancement plein écran, même avec un modèle local. Pour désactiver cette requête, définis `MAKI_NO_UPDATE_CHECK=1`. [Mettre à jour ou revenir à la version précédente](GUIDE.md#mises-à-jour).

### Lancer depuis les sources

Avec **Go 1.24 ou plus récent**, depuis la racine du dépôt :

```sh
go run ./cmd/maki
```

Au premier lancement, choisis un fournisseur puis un modèle. Ensuite, Maki ouvre directement l’éditeur avec ton dernier choix si celui-ci est disponible. **Chaque nouvelle session commence sans historique de conversation.**

[Configurer un fournisseur](GUIDE.md#fournisseurs) · [Choisir le modèle en ligne de commande](GUIDE.md#lancement) · [Utiliser un script](GUIDE.md#mode-texte-et-scripts)

## Conversation

Pour voir la différence entre ce qui reste à l’écran et ce que le modèle recevra :

1. Envoie `Retiens le mot coquelicot.` et attends la fin de la réponse.
2. Tape `/context` pour voir l’instruction de Maki, puis la question et la réponse qui accompagneront ton prochain envoi. Reviens avec `Échap`.
3. Tape `/clear`, puis `/context`. L’instruction reste applicable et les échanges restent visibles dans le terminal, mais ils ne seront plus envoyés.

Pour changer de modèle, utilise `/model`. Pour changer de fournisseur, utilise `/provider`. Le changement efface le contexte s’il contient un extrait lu par `read`. Sinon, **avant de passer d’un modèle local à OpenAI, utilise `/clear` si tu ne veux pas transmettre les échanges précédents**.

Le [guide](GUIDE.md#commandes) répertorie les commandes, les raccourcis et les options de lancement.

## Organisation du code

| Répertoire | Rôle |
| --- | --- |
| [`cmd/maki`](cmd/maki) | Lit les arguments et assemble le fournisseur, le moteur et le terminal. |
| [`internal/version`](internal/version) | Identifie le binaire et compare les versions stables. |
| [`internal/update`](internal/update) | Vérifie les releases, installe une version signée et restaure le binaire précédent. |
| [`internal/agent`](internal/agent) | Prépare les messages et construit le contexte suivant après une réponse réussie. |
| [`internal/provider`](internal/provider) | Adapte les appels à Ollama, oMLX et OpenAI et décode les réponses en flux. |
| [`internal/ui`](internal/ui) | Gère le mode texte et l’interface plein écran avec Bubble Tea, Bubbles et Lip Gloss. |

### Ajouter un fournisseur

Implémente [`provider.Catalog`](internal/provider/provider.go), qui étend [`agent.Provider`](internal/agent/agent.go) avec `ListModels`. Raccorde le fournisseur dans `provider.New`, puis complète les [arguments](cmd/maki/main.go) et les [choix du menu](internal/ui/selection.go). Le fournisseur vérifie le modèle, gère son authentification et traduit ses erreurs.

Pour le protocole Responses, réutilise [`responses.NewRequest` et `responses.ReadStream`](internal/provider/responses/responses.go) comme dans [Ollama](internal/provider/ollama.go). Pour un autre protocole, adapte séparément les instructions et les messages du `Prompt`, puis décode le flux dans `Chat` et écris les fragments dans l’`io.Writer` reçu. Propage les erreurs d’écriture et attends la confirmation de fin du protocole avant de signaler le succès. Dans `agent.Usage`, laisse à `nil` les mesures absentes.

## Tests

```sh
go test ./...
```

Les tests simulent les fournisseurs et les événements du terminal. Ils couvrent le contexte, les statistiques, les protocoles HTTP et l’interface, sans serveur d’inférence, clé réelle ni terminal interactif. Pour un nouveau fournisseur, vérifie avec un transport simulé que le premier fragment est écrit avant la livraison du suivant.

Si tu modifies les dépendances, synchronise `go.mod` et `go.sum` avec `go mod tidy`.
