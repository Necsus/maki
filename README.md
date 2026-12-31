<h1 align="center">
  <img src="https://maki.necsus.dev/assets/maki.svg" width="96" height="96" alt="">
  <br>
  Maki
</h1>

<p align="center">
  Reprends le contrôle sur ton contexte, tes outils et tes permissions.
  <br>
  <a href="https://maki.necsus.dev/">Site officiel</a> ·
  <a href="https://maki.necsus.dev/telecharger.html">Téléchargement</a> ·
  <a href="https://maki.necsus.dev/documentation.html">Documentation</a> ·
  <a href="DEVELOPPEMENT.md">Développement</a>
</p>

## À propos

**Maki est un harnais d’agent de programmation écrit en Go, directement dans ton terminal.** Il travaille avec un modèle local (**Ollama**, **oMLX**, **llama.cpp** via `llama-server`) ou distant (**Ollama Cloud** en accès direct, **OpenAI** via un forfait ChatGPT éligible, [OpenCode (pay as you go)](GUIDE.md#opencode-à-lusage) et [OpenCode Go](GUIDE.md#opencode-go-forfait) avec une clé API enregistrée dans `~/.maki/settings.json`, [GitHub Copilot expérimental](GUIDE.md#github-copilot-expérimental) avec une application GitHub propre à Maki déclarée dans `~/.maki/settings.json`), exécute des outils natifs sous ton contrôle et rend chaque étape observable : ce que le modèle reçoit, ce qu’il demande et ce que le harnais décide.

- **Outils natifs et permissions explicites.** Par défaut, `read`, `edit` et `write` opèrent dans le dossier de lancement, borné par [`.agentignore`](GUIDE.md#exclusions-avec-agentignore) (sans lire `.gitignore`). Chaque exception de fichier, ainsi que la création ou modification de `.agentignore`, demande un accord ponctuel. Chaque lancement du shell natif ([`bash`](GUIDE.md#exécuter-une-commande-shell) ou `powershell`) attend aussi ton accord, hors `pwd` et `Get-Location`. Les outils facultatifs `ls`, `find` et `grep` s’ajoutent à la demande, et jusqu’à huit appels de lecture ou de shell d’une même inférence sont vérifiés avant tout accès puis exécutés séquentiellement dans l’ordre. Le [mode `YOLO`](GUIDE.md#mode-dautorisation-normal-et-yolo) temporaire (`/yolo`) lève les confirmations du shell et des chemins extérieurs pour une session isolée.
- **Contexte sous contrôle.** Maki transmet les [consignes `AGENTS.md`](GUIDE.md#consignes-agentsmd), montre le prochain envoi avec [`/context`](GUIDE.md#contexte-et-cache), résume l’historique avec `/compact` ou le [compactage automatique](GUIDE.md#activer-le-compactage-automatique), choisit les outils proposés avec `/tools` et repart à zéro avec `/clear`.
- **Observation mesurée.** Tokens et cache déclarés par le fournisseur, [mesures des tours](GUIDE.md#lire-les-mesures-des-tours) dans `/stats`, [coût estimé](GUIDE.md#lire-le-coût-estimé) de la session (`/cost`), volume des outils et [traces HTTP](GUIDE.md#traces-http) avec `-debug`.
- **Fournisseurs et harnais interchangeables.** Changer de fournisseur ou de modèle conserve la conversation ; [`/harness`](GUIDE.md#choisir-un-harnais-avec-harness) bascule la session vers Antigravity (ACP) et retour.
- **Un binaire pour macOS, Linux et Windows** (x64 et ARM64), avec [mises à jour signées](GUIDE.md#mises-à-jour) et retour arrière (`maki update --rollback`).

Maki est aussi un [projet d’apprentissage](CADRAGE.md) : chaque mécanisme du harnais (contexte, boucle agentique, permissions, observation) reste visible et modifiable pour comprendre ce qu’un agent transmet au modèle et ce qu’il fait de ses réponses.

## Démarrage

### Installer une version publiée

Maki est disponible pour **macOS, Linux et Windows** sur x64 et ARM64. La [page de téléchargement](https://maki.necsus.dev/telecharger.html) décrit l’installation, avec ou sans script. Les [versions publiées](https://github.com/necsus/maki/releases) et leurs installateurs sont aussi disponibles sur GitHub. Le script d’installation crée aussi `~/.maki`, un `AGENTS.md` vide et un `settings.json` contenant `{}` s’ils n’existent pas (`%USERPROFILE%\.maki\` sous Windows), sans jamais écraser un fichier existant.

Le binaire publié vérifie les mises à jour sur GitHub au démarrage en plein écran, même avec un modèle local. Pour éviter cette requête, ajoute `"no_update_check":true` dans `~/.maki/settings.json`. [Gérer les mises à jour](GUIDE.md#mises-à-jour).

### Lancer depuis les sources

**En mode interactif, Maki transmet automatiquement les [consignes `AGENTS.md`](GUIDE.md#consignes-agentsmd) au modèle sélectionné.** Il lit `~/.maki/AGENTS.md` puis `./AGENTS.md` au lancement, même sans outils. Dans un projet inconnu, inspecte `/context` avant le premier envoi. `/clear` conserve les consignes.

**En plein écran, Maki sélectionne par défaut `read`, le shell natif, `edit` et `write` et ne propose au modèle que les outils disponibles.** Dans le dossier de lancement, `read` peut transmettre sans confirmation tout fichier texte non exclu par [`.agentignore`](GUIDE.md#exclusions-avec-agentignore), même caché ou sensible et même à un modèle distant. **Maki n’utilise pas `.gitignore`, même en l’absence de `.agentignore`.** [`edit` peut modifier un passage](GUIDE.md#modifier-un-passage) et [`write` peut créer ou réécrire un fichier texte](GUIDE.md#creer-ou-reecrire-un-fichier), sans confirmation dans le même périmètre (sauf pour créer ou modifier `.agentignore`). Maki demande un [accord ponctuel pour chaque exception des outils de fichiers](GUIDE.md#autoriser-un-accès-hors-périmètre).

**Chaque lancement de [`bash` (macOS/Linux) ou `powershell` (Windows)](GUIDE.md#exécuter-une-commande-shell) exige ton accord.** Sans démarrer d’interpréteur, Maki répond directement pour `pwd` et `Get-Location` (PowerShell), ainsi que pour des formes simples de lecture et de listage confinées au dossier de lancement et non exclues par `.agentignore` (`Get-Content <chemin> [-TotalCount N]` et `Get-ChildItem [chemin]` sur PowerShell ; `cat <chemin>`, `head -n N <chemin>` et `ls [chemin]` sur Bash). Toute autre commande approuvée s’exécute avec tes droits et sa sortie est transmise au modèle. Elle peut accéder au réseau, à l’environnement et aux fichiers hors projet ou exclus par `.agentignore`. En plein écran, `/yolo` permet de basculer temporairement vers le [mode `YOLO`](GUIDE.md#mode-dautorisation-normal-et-yolo) (non mémorisé, recommandé uniquement dans un environnement isolé sans secrets).

Ajoute `-tools=` pour démarrer sans outils. [Les outils facultatifs](GUIDE.md#choisir-les-outils-proposés) `ls` et `find` peuvent transmettre des noms cachés ou ignorés, et `grep` des lignes de fichiers admissibles, sans confirmation.

Avec **Go 1.24 ou plus récent**, à la racine du dépôt :

```sh
go run ./cmd/maki
```

Au premier lancement, choisis [un fournisseur](GUIDE.md#fournisseurs), puis un modèle. Pour Ollama ou oMLX, démarre d’abord le serveur avec un modèle disponible. Si le fournisseur choisi exige une clé API, Maki la demande dans un panneau masqué et l’enregistre par fournisseur dans `~/.maki/settings.json` ; aucune variable d’environnement n’est lue pour ces clés. La clé d’**Ollama Cloud** s’enregistre sous l’entrée `ollama-cloud` du même fichier ; en plein écran, Maki la demande dans un panneau masqué si elle manque. Un modèle `:cloud` reste servi par ton installation locale connectée et passe par `ollama`, alors que `ollama-cloud` contacte directement `https://ollama.com` sans serveur local ; Maki ne bascule jamais de l’une à l’autre route. En plein écran, `-provider ollama-cloud` ouvre le catalogue distant ; hors plein écran, précise `-model IDENTIFIANT` (ou `-model '?'` pour lister les identifiants). Ollama Cloud transmet le [contexte actif](GUIDE.md#contexte-et-cache) et ne suit pas ton solde : consulte l’[usage Ollama](https://docs.ollama.com/cloud/usage) pour vérifier l’imputation aux crédits inclus ou achetés. Voir [Ollama Cloud](GUIDE.md#ollama-cloud-accès-direct). Les lancements suivants reprennent le [dernier choix](GUIDE.md#choix-mémorisé) enregistré dans `~/.maki/state.json` s’il est disponible, mais la conversation repart de zéro. En plein écran, `-provider opencode` et `-provider opencode-go` ouvrent directement le catalogue de l’offre demandée. Hors plein écran, précise également `-model IDENTIFIANT`.

Pour **llama.cpp**, démarre toi-même `llama-server` sur `http://127.0.0.1:8080` avec un modèle dont le gabarit de chat convient aux échanges (`llama-server -m MODELE.gguf --port 8080 --alias mon-alias`). Liste les identifiants exacts servis avec `go run ./cmd/maki -provider llama-cpp -model '?'`, puis lance `go run ./cmd/maki -provider llama-cpp -model IDENTIFIANT` : un alias déclaré par le serveur est accepté tel quel. `-model` reste obligatoire pour `llama-cpp` (y compris en plein écran) et l’entrée n’apparaît pas encore dans les menus. Si `llama-server` exige une clé, ajoute-la manuellement sous l’entrée `"llama-cpp"` de `~/.maki/settings.json` ; sans entrée, aucun en-tête `Authorization` n’est envoyé et aucune variable d’environnement n’est lue. Maki n’ouvre que `/v1/models`, `/props` pour les capacités du gabarit et `/v1/chat/completions` : il ne lance pas `llama-server`, ne télécharge aucun GGUF et ne change ni port ni fournisseur en cas d’échec. Si le gabarit expose des niveaux `reasoning_effort`, `Maj+Tab` permet de les choisir, avec `none` pour désactiver la réflexion. Voir [llama.cpp dans le guide](GUIDE.md#llamacpp).

## Conversation

En plein écran, compare ce que tu vois dans le terminal avec ce que Maki enverra au modèle :

1. Envoie `Retiens le mot coquelicot.` et attends la réponse.
2. Tape `/context` pour voir l’instruction de Maki et les échanges prêts à être renvoyés. Reviens avec `Échap`.
3. Tape `/clear` : les échanges disparaissent et Maki revient à l’accueil. Rouvre `/context` : l’instruction reste, mais il n’y a plus d’échanges à envoyer.

Changer de modèle ou de fournisseur conserve le contexte, même après une lecture d’essai. Avant d’envoyer une question à un fournisseur distant après une conversation locale, utilise `/clear` si tu ne veux pas transmettre les échanges précédents. Le [guide du dépôt](GUIDE.md) décrit les commandes et les comportements de cette branche ; la [documentation en ligne](https://maki.necsus.dev/documentation.html) accompagne la version publiée.

## Sessions enregistrées

Par défaut, Maki garde la conversation uniquement en mémoire : rien n’est écrit sur disque et un lancement suivant repart de zéro. En plein écran, `-record` active l’enregistrement explicite d’une nouvelle session sous un identifiant UUID aléatoire, indépendant du dossier, du fournisseur et du modèle. L’identifiant et l’état de sauvegarde sont consultables avec `/session` ; le mode actif est annoncé avant le premier échange.

Le journal est un fichier JSONL versionné dans `~/.maki/sessions/<uuid>.jsonl` (répertoire `0700`, fichier `0600` lorsque la plateforme le permet). Il contient dans l’ordre les tours adoptés après affichage (question, lots d’appels et résultats d’outils, réponse finale), le fournisseur, le modèle et l’effort de raisonnement du tour, les mesures brutes disponibles, un instantané des consignes `AGENTS.md` et les noms des outils proposés. Chaque compactage réussi y figure avec son résumé et la limite des échanges remplacés ; un contexte retenu après une mutation déjà exécutée y figure séparément comme non confirmé. Les fragments de réponse, les appels non exécutés, le raisonnement affiché, les identifiants d’accès, les enveloppes HTTP, les traces et l’identifiant de transport n’y sont jamais écrits. Le fichier peut néanmoins contenir des messages, des consignes et des résultats d’outils sensibles : il est stocké en clair.

Le rattachement au dossier de lancement est conservé à part dans `~/.maki/sessions/<uuid>.project`, jamais dans le journal portable. Le format v1 est un en-tête versionné suivi d’enregistrements `turn`, `compact` et `retained` portant `seq`, `prev`, `type`, `time`, `checksum` et `data`. Le `checksum` est le SHA-256 hexadécimal de `seq + "\n" + prev + "\n" + type + "\n" + time + "\n" + dataJSON` ; `prev` reprend le `checksum` précédent, ou le SHA-256 de la ligne d’en-tête sans saut de ligne pour le premier. Une ligne tronquée, une lacune, une divergence ou un doublon d’identifiant sont détectés sans réécriture automatique. Un enregistrement est limité à 4 Mio ; un dépassement échoue explicitement sans troncature. Aucune purge ni rotation automatique n’est effectuée : supprimer le fichier du journal, son rattachement local et son verrou éventuel retire la session.

`-record` est refusé hors plein écran, en mode texte, avec une entrée ou une sortie redirigée, lors d’une liste de modèles (`-model '?'`) et sous Antigravity ; aucun fichier n’est créé. Un seul écrivain détient un verrou exclusif par session ; après une panne ou un refus d’écriture, le dernier état confirmé est préservé, `/session` signale la divergence et aucun tour n’est ajouté au-delà d’une lacune. `/clear` ne supprime pas le journal précédent : en mode enregistré, il clôt la session, annonce son identifiant et en démarre une nouvelle sous un nouvel identifiant ; en mode mémoire, il rappelle qu’aucune reprise sur disque n’est possible. Le [guide](GUIDE.md#enregistrer-une-session-avec--record) détaille ce cycle de vie et le format.

## Tests

```sh
go test ./...
```

Les tests utilisent des fournisseurs et des événements du terminal simulés. Ils ne nécessitent ni serveur d’inférence, ni clé réelle, ni terminal interactif.

[Organisation du code et ajout d’un fournisseur](DEVELOPPEMENT.md) · [Licence MIT + NO CLAUDE (MITNC-1.0)](LICENSE)
