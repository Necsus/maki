<h1 align="center">
  <img src="https://maki.necsus.dev/maki.svg" width="96" height="96" alt="">
  <br>
  Maki
</h1>

<p align="center">
  Discute avec une IA dans ton terminal et vois ce que ton modèle reçoit.
  <br>
  <a href="https://maki.necsus.dev/">Site officiel</a> ·
  <a href="https://maki.necsus.dev/telecharger.html">Téléchargement</a> ·
  <a href="https://maki.necsus.dev/documentation.html">Documentation</a> ·
  <a href="DEVELOPPEMENT.md">Développement</a>
</p>

## À propos

Maki est un client de conversation écrit en Go. Il fonctionne avec **Ollama** et **oMLX** pour les modèles locaux, et avec **OpenAI** via un forfait ChatGPT éligible. [GitHub Copilot](GUIDE.md#github-copilot-expérimental) est également proposé dans les menus en plein écran. Cet accès expérimental nécessite une application GitHub propre à Maki. Les menus proposent aussi [OpenCode (pay as you go)](GUIDE.md#opencode-à-lusage) et [OpenCode Go](GUIDE.md#opencode-go-forfait). Les deux nécessitent une clé Console dans `OPENCODE_API_KEY` et un espace autorisé pour l’offre choisie. Tu peux inspecter le contexte du prochain envoi, voir combien de tokens le fournisseur déclare avoir réutilisés et consulter les [traces HTTP](GUIDE.md#traces-http).

Maki est aussi un [projet d’apprentissage](CADRAGE.md) : comprendre ce qu’un agent de programmation transmet au modèle et ce qu’il fait des réponses. Depuis les sources, tu peux suivre une [lecture d’essai](GUIDE.md#observer-une-lecture) ou [observer une liste de répertoire](GUIDE.md#observer-une-liste-de-répertoire), puis inspecter le résultat transmis.

## Démarrage

### Installer une version publiée

Maki est disponible pour **macOS, Linux et Windows** sur x64 et ARM64. La [page de téléchargement](https://maki.necsus.dev/telecharger.html) décrit l’installation, avec ou sans script. Les [versions publiées](https://github.com/necsus/maki/releases) et leurs installateurs sont aussi disponibles sur GitHub.

Le binaire publié vérifie les mises à jour sur GitHub au démarrage en plein écran, même avec un modèle local. Pour éviter cette requête, définis `MAKI_NO_UPDATE_CHECK=1`. [Gérer les mises à jour](GUIDE.md#mises-à-jour).

### Lancer depuis les sources

**En mode interactif, Maki transmet automatiquement les [consignes `AGENTS.md`](GUIDE.md#consignes-agentsmd) au modèle sélectionné.** Il lit `~/.maki/AGENTS.md` puis `./AGENTS.md` au lancement, même sans outils. Dans un projet inconnu, inspecte `/context` avant le premier envoi. `/clear` conserve les consignes.

**En plein écran, Maki sélectionne par défaut `read`, le shell natif, `edit` et `write` et ne propose au modèle que les outils disponibles.** Dans le dossier de lancement, `read` peut transmettre sans confirmation tout fichier texte non exclu par [`.agentignore`](GUIDE.md#exclusions-avec-agentignore), même caché ou sensible et même à un modèle distant. **Maki n’utilise pas `.gitignore`, même en l’absence de `.agentignore`.** [`edit` peut modifier un passage](GUIDE.md#modifier-un-passage) et [`write` peut créer ou réécrire un fichier texte](GUIDE.md#creer-ou-reecrire-un-fichier), sans confirmation dans le même périmètre (sauf pour créer ou modifier `.agentignore`). Maki demande un [accord ponctuel pour chaque exception des outils de fichiers](GUIDE.md#autoriser-un-accès-hors-périmètre).

**Chaque lancement de [`bash` (macOS/Linux) ou `powershell` (Windows)](GUIDE.md#exécuter-une-commande-shell) exige ton accord.** Pour `pwd` et, sous PowerShell, `Get-Location`, Maki renvoie directement au modèle le chemin du dossier de lancement, sans confirmation ni processus. Une commande approuvée s’exécute avec tes droits et sa sortie est transmise au modèle. Elle peut accéder au réseau, à l’environnement et aux fichiers hors projet ou exclus par `.agentignore`. En plein écran, `/yolo` permet de basculer temporairement vers le [mode `YOLO`](GUIDE.md#mode-dautorisation-normal-et-yolo) (non mémorisé, recommandé uniquement dans un environnement isolé sans secrets).

Ajoute `-tools=` pour démarrer sans outils. [Les outils facultatifs](GUIDE.md#choisir-les-outils-proposés) `ls` et `find` peuvent transmettre des noms cachés ou ignorés, et `grep` des lignes de fichiers admissibles, sans confirmation.

Avec **Go 1.24 ou plus récent**, à la racine du dépôt :

```sh
go run ./cmd/maki
```

Au premier lancement, choisis [un fournisseur](GUIDE.md#fournisseurs), puis un modèle. Pour Ollama ou oMLX, démarre d’abord le serveur avec un modèle disponible. Les lancements suivants reprennent le [dernier choix](GUIDE.md#choix-mémorisé) enregistré dans `~/.maki/state.json` s’il est disponible, mais la conversation repart de zéro. En plein écran, `-provider opencode` et `-provider opencode-go` ouvrent directement le catalogue de l’offre demandée. Hors plein écran, précise également `-model IDENTIFIANT`.

## Conversation

En plein écran, compare ce que tu vois dans le terminal avec ce que Maki enverra au modèle :

1. Envoie `Retiens le mot coquelicot.` et attends la réponse.
2. Tape `/context` pour voir l’instruction de Maki et les échanges prêts à être renvoyés. Reviens avec `Échap`.
3. Tape `/clear` : les échanges disparaissent et Maki revient à l’accueil. Rouvre `/context` : l’instruction reste, mais il n’y a plus d’échanges à envoyer.

Changer de modèle ou de fournisseur conserve le contexte, même après une lecture d’essai. Avant d’envoyer une question à un fournisseur distant après une conversation locale, utilise `/clear` si tu ne veux pas transmettre les échanges précédents. Le [guide du dépôt](GUIDE.md) décrit les commandes et les comportements de cette branche ; la [documentation en ligne](https://maki.necsus.dev/documentation.html) accompagne la version publiée.

## Tests

```sh
go test ./...
```

Les tests utilisent des fournisseurs et des événements du terminal simulés. Ils ne nécessitent ni serveur d’inférence, ni clé réelle, ni terminal interactif.

[Organisation du code et ajout d’un fournisseur](DEVELOPPEMENT.md) · [Licence MIT + NO CLAUDE (MITNC-1.0)](LICENSE)
