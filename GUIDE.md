# Guide d’utilisation de Maki

[Présentation et prérequis](README.md#démarrage) · [Lancement](#lancement) · [Fournisseurs](#fournisseurs) · [Commandes](#commandes) · [Raccourcis](#raccourcis) · [Contexte et cache](#contexte-et-cache) · [Scripts](#mode-texte-et-scripts) · [Traces HTTP](#traces-http)

## Lancement

**En plein écran, le [shell](#exécuter-une-commande-shell) est activé par défaut quand il est disponible.** Maki te demande un accord avant chaque lancement du shell. Les commandes approuvées s’exécutent avec tes droits et leur sortie est transmise au modèle. Pour commencer sans outils, utilise `go run ./cmd/maki -tools=`.

Les exemples utilisent les sources depuis la racine du dépôt. Avec une version installée, remplace `go run ./cmd/maki` par `maki`. Remplace `qwen3:4b` par le nom d’un modèle installé chez toi.

| Pour… | Commande |
| --- | --- |
| Utiliser le dernier choix ou ouvrir les menus | `go run ./cmd/maki` |
| Ouvrir le catalogue d’un fournisseur en plein écran | `go run ./cmd/maki -provider omlx`, `-provider ollama-cloud` ou `-provider opencode-go` |
| Ouvrir directement un modèle Ollama | `go run ./cmd/maki -model qwen3:4b` |
| Utiliser Ollama Cloud sans serveur local | `go run ./cmd/maki -provider ollama-cloud -model IDENTIFIANT` |
| Converser avec un `llama-server` local | `go run ./cmd/maki -provider llama-cpp -model IDENTIFIANT` |
| Spécifier le fournisseur et le modèle | `go run ./cmd/maki -provider omlx -model NOM_DU_MODELE` |
| Enregistrer la conversation en plein écran | `go run ./cmd/maki -record` |
| Afficher la syntaxe des arguments | `go run ./cmd/maki -help` |

Sans argument, Maki vérifie ton dernier choix avant d’ouvrir l’éditeur. Appuie sur `Échap` pendant cette vérification pour revenir au choix du fournisseur.

- Sans choix mémorisé ou si le fournisseur est inaccessible, Maki affiche le menu des fournisseurs.
- Si le catalogue contient encore des modèles mais que celui mémorisé a disparu, Maki propose le catalogue de la même offre sans choisir de remplaçant. Pour Copilot, Ollama Cloud et les deux offres OpenCode, un accès refusé ou un délai dépassé pendant la vérification ramène au menu des fournisseurs. Un catalogue OpenCode sans modèle utilisable ramène aussi à ce menu.
- Avec `-provider` seul, Maki ouvre le catalogue demandé en plein écran, sauf pour `llama-cpp` qui exige toujours `-model` et n’apparaît pas dans les menus. Il surligne le modèle mémorisé si le fournisseur et l’identifiant exact correspondent. `-model` est obligatoire hors plein écran.
- Avec `-model`, Maki utilise le fournisseur indiqué ou Ollama par défaut. Si le modèle demandé est indisponible, Maki quitte avec une erreur. Un lancement avec `-model` seul reste sur Ollama local, même si une clé Ollama Cloud est enregistrée.

Le chargement du catalogue et la vérification du modèle ont chacun un délai de cinq secondes, hors connexion OAuth. La reprise et le lancement avec `-model` vérifient le modèle au démarrage. Après une validation dans un menu, la vérification est reportée au premier envoi. Maki ne démarre pas de serveur d’inférence et ne télécharge pas de modèle.

### Choix mémorisé

Dès que tu valides un modèle dans un menu, même sans poser de question, Maki enregistre `provider` et `model` dans `~/.maki/state.json`, avec l'effort de raisonnement courant sous `reasoning` lorsqu'il n'est pas `default`. `~` désigne ton [dossier personnel](https://pkg.go.dev/os#UserHomeDir) (`%USERPROFILE%` sous Windows). Maki ne consulte plus l’ancien emplacement et ne déplace pas l’ancien fichier. Sélectionne à nouveau ton modèle pour enregistrer le choix au nouvel emplacement.

Ce choix est commun à tous les dossiers de lancement. `opencode` et `opencode-go` restent deux valeurs distinctes de `provider`, même si elles proposent le même identifiant de modèle. `ollama` et `ollama-cloud` restent également deux valeurs distinctes : un ancien choix `ollama` continue de désigner le serveur local. Le niveau `reasoning` est lié à ce couple : il n'est restauré au lancement que si le même fournisseur et le même modèle sont repris et si le niveau est encore proposé pour ce modèle ; sinon, Maki repart sur `default`. Changer effectivement de modèle ou de fournisseur remet le niveau à `default` et efface le champ.

Annuler une sélection, lancer Maki avec `-model`, utiliser un script, taper `/clear` ou se déconnecter ne remplace pas ce choix. Si le fichier est absent ou invalide, les menus restent disponibles. Si l’écriture échoue, Maki te prévient et tu peux continuer la conversation.

## Fournisseurs

Pour Ollama et oMLX, démarre le serveur local avant Maki. Il doit prendre en charge `POST /v1/responses` en flux SSE (*Server-Sent Events*), y compris l’événement `response.completed`. Pour [llama.cpp](#llamacpp), Maki appelle `POST /v1/chat/completions` sur `http://127.0.0.1:8080`. En cas d’échec, Maki ne renvoie pas ta question sur une autre route ni un autre protocole. Ollama Cloud n’a besoin d’aucun serveur local.

### Ollama

Maki contacte `127.0.0.1:11434` et envoie `think: false`. Ollama prend en charge [Responses depuis la version 0.13.3](https://docs.ollama.com/api/openai-compatibility#responses-api). Si nécessaire, lance `ollama serve` dans un terminal séparé.

```sh
ollama list
go run ./cmd/maki -provider ollama
```

Si tu veux installer le modèle des exemples, utilise `ollama pull qwen3:4b`.

### Ollama Cloud (accès direct)

`ollama-cloud` contacte directement `https://ollama.com` avec une clé API, sans installer Ollama ni démarrer de serveur local. Un modèle `:cloud` utilisé avec `-provider ollama` ou `-model` seul reste servi par ton installation locale connectée : Maki conserve `ollama` sur `127.0.0.1:11434`, n’envoie jamais la clé Cloud au serveur local et ne bascule pas automatiquement entre les deux routes.

Crée une [clé API Ollama](https://ollama.com/settings/keys), puis enregistre-la sous l’entrée `ollama-cloud` de `~/.maki/settings.json`, au même format que les autres fournisseurs. Maki lit cette clé uniquement pour `ollama-cloud`, l’envoie seulement à `https://ollama.com` dans `Authorization: Bearer`, refuse les redirections et ne l’expose ni dans `state.json`, ni dans les arguments, erreurs ou traces `-debug`. Sans clé, Maki ne contacte pas Ollama Cloud : en plein écran, il la demande dans un panneau masqué ; hors plein écran ou avec `-model`, l’erreur indique le fichier à renseigner. Aucune variable d’environnement n’est lue.

```sh
go run ./cmd/maki -provider ollama-cloud
go run ./cmd/maki -provider ollama-cloud -model '?'
go run ./cmd/maki -provider ollama-cloud -model IDENTIFIANT
```

En plein écran, la première commande ouvre le même catalogue distant que la ligne **Ollama Cloud** dans `/provider` ; hors plein écran, `-model` reste obligatoire. Utilise l’identifiant tel quel depuis `GET https://ollama.com/api/tags`, sans suffixe `:cloud`. Maki affiche le fournisseur sous le nom **Ollama Cloud**. `-model '?'` liste les identifiants sans génération. Avec `-model IDENTIFIANT` ou lors de la validation dans un menu, Maki interroge `POST https://ollama.com/api/show` pour vérifier les capacités annoncées (`tools` et niveaux de raisonnement `thinking.values`) sans lancer de génération. La présence au catalogue ne garantit pas que ton compte peut utiliser le modèle ou dispose de crédits : un HTTP 402 ou 403 peut encore refuser l’envoi.

Chaque tour utilise `POST https://ollama.com/v1/responses` en flux sans état. Maki n’active aucun outil distant, comme la recherche web d’Ollama. Il transmet l’instruction de Maki, la question et le contexte actif, ou seulement ta question en mode redirigé. Inspecte `/context` et tape `/clear` avant un envoi si tu ne veux pas transmettre les échanges précédents, notamment après une conversation locale. Les compteurs de tokens viennent du flux Responses et restent absents quand le fournisseur ne les déclare pas. La fenêtre de contexte reste inconnue : Maki n’appelle pas `/api/ps` ni de service supplémentaire.

Ollama applique ses [règles de consommation](https://ollama.com/pricing) et utilise les crédits inclus avant les crédits achetés. Maki ne peut pas garantir un usage limité au forfait, ne déduit pas ton solde des compteurs de tokens et n’interroge pas ton compte à chaque tour. Vérifie ton usage et tes soldes via l’[API d’usage](https://docs.ollama.com/cloud/usage) ou la page Ollama après actualisation. Une génération échouée n’est pas rejouée automatiquement. Les erreurs distinguent une clé refusée (401), un paiement ou des crédits insuffisants (402), un accès interdit (403), un modèle absent (404) et une limite de requêtes (429) ; une erreur Cloud ne demande jamais de lancer `ollama serve` ou `ollama pull`.

### oMLX

Sur Mac Apple Silicon, lance `go run ./cmd/maki -provider omlx`. Pour passer un modèle avec `-model`, utilise l’identifiant exact (`data[].id`) annoncé par `http://127.0.0.1:8000/v1/models`.

Maki demande à oMLX de ne pas stocker la réponse (`store: false`). Si le serveur exige une clé, Maki la demande lors de la sélection explicite d’oMLX après un refus d’accès (401 ou 403) et l’enregistre dans `~/.maki/settings.json` sous l’entrée `omlx`. Il l’envoie uniquement à oMLX dans l’en-tête `Authorization: Bearer`. Sans clé enregistrée, Maki n’envoie pas d’en-tête et ne demande rien à la reprise ni à l’ouverture du menu `/provider`. Supprimer l’entrée en éditant `~/.maki/settings.json` arrête l’envoi de la clé sans la révoquer sur le serveur. Maki ne lit aucune variable d’environnement pour cette clé.

<a id="llamacpp"></a>

### llama.cpp (llama-server)

Maki contacte un `llama-server` **déjà en cours d’exécution** sur `http://127.0.0.1:8080`. Il ne lance pas `llama-server`, ne télécharge aucun fichier GGUF et ne pilote ni le chargement ni le déchargement des modèles. Selon sa version, `llama-server` peut démarrer sur un autre port par défaut (par exemple `9931`) : précise `--port 8080` à son lancement. Maki ne cherche jamais un autre port et ne contacte ni Ollama ni oMLX.

Le modèle servi doit avoir un **gabarit de conversation compatible** avec Chat Completions (gabarit intégré du GGUF, ou `--chat-template` et `--jinja` configurés sur `llama-server`). La présence du modèle dans `/v1/models` ne prouve pas ce gabarit : si `llama-server` refuse le formatage, Maki le signale sans renvoyer la question sur une autre route.

```sh
# Terminal séparé, lancé par toi (exemple avec un alias court) :
# llama-server -m /chemin/vers/modele.gguf --port 8080 --alias mon-alias

go run ./cmd/maki -provider llama-cpp -model '?'
go run ./cmd/maki -provider llama-cpp -model mon-alias
```

- **Identifiants exacts et alias** : `-model '?'` appelle uniquement `GET /v1/models` et affiche chaque `data[].id` tel quel, sans lancer de génération. Avec `-model IDENTIFIANT`, Maki relit une fois `/v1/models` au lancement et exige une correspondance exacte (`-model` est obligatoire, y compris en plein écran, et `llama-cpp` n’apparaît pas encore dans les menus). Quand `--alias` définit `id`, l’alias est utilisé directement ; sans alias, `id` peut être le chemin du GGUF annoncé par le serveur, repris à l’identique sans lecture du disque. Un identifiant inconnu ou un catalogue vide arrête le lancement avec une erreur : Maki ne choisit pas le premier modèle, ne bascule pas sur un autre service et ne télécharge rien. `meta` peut être absent (`null` pendant le chargement) sans empêcher la vérification de l’identifiant.
- **Clé facultative dédiée** : par défaut, Maki omet `Authorization`. Pour un serveur lancé avec `--api-key`, édite `~/.maki/settings.json` pour ajouter `"llama-cpp": "ta-clé"` (en conservant les autres entrées). Maki envoie cette seule clé en `Authorization: Bearer` uniquement vers `http://127.0.0.1:8080`. Il refuse toute redirection (et ne suit donc pas une `Location` vers un autre hôte), n’utilise aucun cookie et n’emprunte jamais une clé OpenAI, Ollama Cloud, oMLX, vLLM ou autre. Maki ne lit **aucune variable d’environnement**, y compris `LLAMA_CPP_API_KEY`. Si le serveur répond 401 ou 403, Maki s’arrête en nommant `settings.json` à corriger (le panneau masqué est réservé aux menus, ajoutés par un lot ultérieur). Supprime l’entrée `"llama-cpp"` puis relance pour revenir à un appel sans clé. Avec `-debug`, la trace montre la destination, le JSON des messages et les étapes du flux sans en-têtes, sans corps d’erreur brut et avec la clé masquée si elle apparaît dans un texte.
- **Flux et contexte** : chaque tour envoie `POST /v1/chat/completions` avec `model`, `stream: true`, `stream_options.include_usage: true` et `messages`. L’instruction de Maki (consignes `AGENTS.md` comprises) forme un unique message `system` placé en tête, puis les rôles et l’ordre du contexte actif sont conservés. Comme ailleurs, inspecte `/context` et tape `/clear` avant un envoi si tu ne veux pas transmettre l’historique ; en entrée redirigée, chaque ligne part seule sans historique. En plein écran, la réflexion diffusée par le serveur s’affiche progressivement en gris au-dessus de la réponse, sans titre, et sans rejoindre le contexte ni les traces `-debug` ; avec `"no_color":true` dans `~/.maki/settings.json`, deux lignes fines l’encadrent. En mode texte et en entrée redirigée, elle n’est pas affichée. Les appels d’outil inattendus et les réponses tronquées (`finish_reason: length`) échouent, et seuls `finish_reason: "stop"` suivi de `data: [DONE]` valident un tour texte. Une interruption (`Échap`), une coupure ou une erreur d’écriture laisse le dernier contexte réussi intact. Les compteurs `usage` sont facultatifs : leur absence ne rend pas une réponse complète invalide, et les valeurs déclarées ne sont pas additionnées entre événements. Une génération locale longue n’est pas coupée par un délai total côté Maki : `Échap` ou `Ctrl+C` l’annule. Maki ne propose pas ses outils natifs sur cette route ; d’anciens résultats d’outils déjà présents dans le contexte sont transmis en texte ordinaire, sans être rejoués.
- **Effort de raisonnement** : lors de la vérification du modèle, Maki lit `GET /props?model=…&autoload=false` et exploite `chat_template_caps.reasoning_effort_levels` lorsque `supports_reasoning_effort` est vrai. Les niveaux reconnus sont proposés avec `Maj+Tab` par effort croissant, avec `none` en plus pour désactiver la réflexion côté serveur (`reasoning_effort: "none"`). `default` laisse la requête inchangée et le niveau choisi part dans le champ `reasoning_effort` de chaque requête du tour. Si les métadonnées sont absentes, si le gabarit ne déclare pas le raisonnement, ou si un modèle routé n’est pas déjà chargé, le réglage reste indisponible sans déclencher de chargement. Un refus du gabarit est signalé sans nouvel essai automatique. En attendant le menu de sélection, le niveau choisi vaut pour la session et n’est pas mémorisé dans `state.json`.
- **Fenêtre et erreurs** : la fenêtre de contexte reste inconnue. `meta.n_ctx_train` est la limite d’entraînement du modèle, pas la fenêtre allouée par `--ctx-size` et la mémoire disponible ; Maki n’en déduit aucune fenêtre et n’appelle ni `/props` ni `/slots` après un tour pour la fenêtre. Sans mesure, `/stats` affiche l’occupation connue sans taux de remplissage (comme `/context` en mode texte interactif), et une réponse complète sans statistiques reste valide. Les erreurs distinguent sans reprendre le corps brut : serveur inaccessible sur `127.0.0.1:8080`, modèle en cours de chargement (HTTP 503 annonçant `Loading model`), clé absente ou refusée (401/403), modèle absent, gabarit de chat incompatible (erreur de template ou Jinja identifiée par le serveur), effort de raisonnement refusé par le gabarit et contexte dépassé lorsque `llama-server` l’indique (`exceed_context_size_error` ou équivalent).

### OpenAI avec ChatGPT

Utilise un compte éligible à [Sign in with ChatGPT](https://developers.openai.com/siwc/token-sharing-open-source) et un trousseau système accessible. Maki ne demande pas de clé API et ne bascule pas vers la facturation API. Les requêtes utilisent les [limites du forfait et les crédits disponibles](https://chatgpt.com/settings/usage).

```sh
go run ./cmd/maki -provider openai
```

Si ChatGPT le demande, autorise Maki dans le navigateur. Le retour OAuth écoute sur un port libre de `127.0.0.1` pendant trois minutes au maximum. Après connexion, choisis un modèle dans le catalogue. Hors plein écran, `-provider openai -model '?'` liste les identifiants accessibles dans l’erreur de vérification, sans lancer de génération.

**Sans argument, Maki utilise le profil `default`**, même si le dernier modèle a été choisi avec un autre profil. Si une reconnexion est nécessaire, Maki revient au sélecteur de fournisseurs sans ouvrir le navigateur. Sélectionne OpenAI pour te reconnecter.

Pour un autre profil, précise son nom avec `-account` à chaque lancement, y compris pour le déconnecter avec `-logout`.

| Action | Commande |
| --- | --- |
| Choisir un modèle avec le profil `travail` | `go run ./cmd/maki -provider openai -account travail` |
| Déconnecter `travail` | `go run ./cmd/maki -provider openai -account travail -logout` |
| Déconnecter `default` | `go run ./cmd/maki -provider openai -logout` |

Maki transmet ta question et le [contexte de la session](#contexte-et-cache) à OpenAI avec `store: false`. Il renouvelle automatiquement la session. Le fichier `maki/openai.enc` du répertoire de configuration utilisateur est chiffré avec une clé conservée dans le trousseau système.

La déconnexion retire les jetons du profil et conserve son enregistrement. Si Maki ne peut pas confirmer la révocation distante, déconnecte l’application dans les réglages ChatGPT.

### GitHub Copilot (expérimental)

Maki utilise l’échange de jetons interne de Copilot, sans CLI ni SDK. La présence d’un modèle dans le catalogue ne garantit pas qu’il acceptera une question. GitHub peut refuser l’application même si tu as autorisé la connexion GitHub. Comme Pi 1.11.0, Maki déclare `Editor-Version: vscode/1.107.0` sur les requêtes Copilot. Le `User-Agent` identifie Maki. Maki ne modifie pas les politiques du compte.

Il faut un compte Copilot sur GitHub.com, un trousseau système accessible et une [application OAuth de Maki avec le flux par code d’appareil activé](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#device-flow). Enregistre son **identifiant public** sous l’entrée `copilot-client-id` de `~/.maki/settings.json`, par exemple `{"copilot-client-id":"ton-identifiant"}`, jamais un secret ni un jeton. Garde le même identifiant pour les commandes suivantes ; Maki ne lit aucune variable d’environnement pour cet identifiant.

1. En plein écran, choisis GitHub Copilot dans le menu des fournisseurs ou lance `go run ./cmd/maki -provider copilot`. Si Maki affiche un code, saisis-le sur `https://github.com/login/device` et vérifie l’application et le compte avant d’autoriser `read:user`. Ne partage pas le code. `Échap` annule l’attente dans Maki. Le code n’est ni tracé ni mémorisé.
2. Si GitHub accepte l’échange, Maki conserve le jeton GitHub dans le trousseau et renouvelle le jeton Copilot temporaire en mémoire. Choisis un identifiant dans les modèles de conversation accessibles. Pour les lister hors plein écran, utilise `-provider copilot -model '?'` : l’erreur liste les identifiants sans générer de réponse. Pour ouvrir un modèle directement, utilise `-provider copilot -model IDENTIFIANT` avec l’identifiant exact.
3. Avant d’envoyer une question, consulte `/context` et tape `/clear` si tu ne veux pas transmettre les échanges précédents. Maki envoie le contexte actif à Copilot et propose les outils activés si le catalogue du modèle annonce `tool_calls`. L’usage peut consommer le forfait et entraîner des frais selon le budget du compte. Maki n’envoie pas la requête une seconde fois en cas d’échec.

Maki ne propose de code que si tu choisis explicitement Copilot dans le menu des fournisseurs ou avec `-provider copilot`, et seulement si l’entrée et `stderr` sont des terminaux. `/model` et la reprise sans argument utilisent l’accès existant. Si la reprise échoue, sélectionne GitHub Copilot dans le menu pour réessayer. Si GitHub refuse le jeton mémorisé, déconnecte-toi localement avant de réessayer.

Pour retirer l’accès local, confirme `Ctrl+D` sur la ligne GitHub Copilot du menu des fournisseurs, ou lance `go run ./cmd/maki -provider copilot -logout`. Ferme séparément les autres sessions Maki déjà ouvertes. Pour révoquer l’autorisation côté GitHub, consulte les [applications OAuth autorisées](https://docs.github.com/en/apps/oauth-apps/using-oauth-apps/reviewing-your-authorized-oauth-apps).

Maki choisit automatiquement le protocole annoncé par le catalogue du compte : Responses (`/responses`), puis Anthropic Messages (`/v1/messages`), puis Chat Completions (`/chat/completions`). Seul Responses reçoit `store: false`. Messages exige un plafond de sortie : Maki utilise celui du modèle ou, à défaut, 8 192 tokens. `-debug` montre les messages et le flux, pas les jetons d’accès.

### OpenCode (à l’usage)

Utilise une [clé de la Console](https://opencode.ai/docs/console/api/#personal-api-keys). En plein écran, quand aucune clé n’est enregistrée pour `opencode`, Maki la demande dans un panneau masqué et l’enregistre dans `~/.maki/settings.json`. Pour lister et appeler des modèles, le droit **Models only** suffit ; avec une clé personnalisée, **Models › Read** permet le catalogue et **Models › Request** permet aussi la génération. L’espace doit donner accès au modèle et disposer de crédits. Maki n’ouvre pas le navigateur et n’utilise ni l’installation locale d’OpenCode ni ses fichiers d’authentification.

`~/.maki/settings.json` est la seule source des clés API, de l’identifiant public `copilot-client-id` et des réglages `no_color` et `no_update_check` : Maki ne lit aucune variable d’environnement pour ces valeurs. Le fichier est un objet JSON `{"fournisseur":"clé"}`, lisible uniquement par ton compte (`0600` dans un répertoire `0700`). Les deux booléens facultatifs sont `"no_color":true`, qui désactive les couleurs, et `"no_update_check":true`, qui désactive la vérification automatique des mises à jour. Les installateurs le créent avec `{}` s’il n’existe pas, sans jamais écraser un fichier existant ; après une installation manuelle du binaire, Maki le crée à la première clé enregistrée. Pour supprimer ou remplacer manuellement une clé, édite `~/.maki/settings.json` en conservant les autres entrées, puis relance Maki. Si un fournisseur refuse une clé enregistrée (401 ou 403) à l’ouverture du catalogue, Maki redemande la clé pour ce fournisseur et ne remplace l’ancienne qu’après validation de la nouvelle. `opencode` et `opencode-go` restent deux entrées distinctes, de même qu’`ollama` et `ollama-cloud`.

```sh
go run ./cmd/maki -provider opencode
go run ./cmd/maki -provider opencode -model '?'
go run ./cmd/maki -provider opencode -model IDENTIFIANT
```

En plein écran, la première commande ouvre le même catalogue que la ligne **OpenCode (pay as you go)** dans `/provider`. `-model '?'` liste sans génération les identifiants de conversation texte dont le [catalogue](https://opencode.ai/docs/console/api/models/#inference-model-lists) établit le caractère payant. Les modèles gratuits réservés au client OpenCode et les entrées ambiguës sont exclus. Avec `-model IDENTIFIANT`, utilise l’identifiant exact. Maki ne remplace pas un modèle indisponible et n’essaie pas la route Go.

Chaque génération, y compris un compactage autorisé, peut débiter les crédits de l’espace. Maki envoie au [point d’accès Responses](https://opencode.ai/docs/console/harnesses/#base-urls) le modèle, la question et, en mode interactif, l’instruction de Maki et le contexte actif. Inspecte `/context` et tape `/clear` si tu ne veux pas transmettre les échanges précédents. Si le modèle annonce `capabilities.tools.supported: true`, Maki propose les outils activés en plein écran (y compris avec `-debug 2>traces.log`). La clé n’est envoyée qu’en `Authorization: Bearer` à `https://opencode.ai`, sans suivre les redirections. Un identifiant aléatoire de conversation sert au routage et au cache : il change après `/clear`, au relancement et pour chaque ligne d’une entrée redirigée. Il reste en mémoire uniquement.

`-debug` montre le JSON des requêtes et les fragments reçus, pas la clé, les en-têtes ni les erreurs brutes. Les [compteurs de contexte](#lire-les-compteurs) ne mesurent pas la facturation. Pour vérifier le débit, consulte l’historique d’utilisation de la Console.

### OpenCode Go (forfait)

Choisis `opencode-go` pour la route du [forfait OpenCode Go](https://opencode.ai/docs/console/go/) ou `opencode` pour [payer à l’usage](#opencode-à-lusage), même si un modèle figure dans les deux catalogues. Pour Go, la clé enregistrée sous `opencode-go` doit donner accès à un espace abonné ; configurer `opencode` ne configure pas cette route, et inversement. La présence d’une clé ou le succès du catalogue ne confirme pas l’abonnement.

```sh
go run ./cmd/maki -provider opencode-go
go run ./cmd/maki -provider opencode-go -model '?'
go run ./cmd/maki -provider opencode-go -model IDENTIFIANT
```

En plein écran, la première commande ouvre le même catalogue que la ligne **OpenCode Go** dans `/provider`. `-model '?'` liste sans génération les modèles de conversation texte du catalogue Go. Avec `-model IDENTIFIANT`, utilise l’identifiant exact, sans préfixe `opencode-go/`. Maki affiche **OpenCode Go** et n’essaie jamais l’autre route.

Réserve Go aux [requêtes typiques d’un agent de programmation](https://opencode.ai/docs/console/go/#where-can-i-use-it). Maki s’identifie avec son propre `User-Agent` et transmet un identifiant de conversation aléatoire dans `x-opencode-session`, jamais le chemin du projet. Cet identifiant reste stable lors d’un changement de modèle ; `/clear`, un nouveau lancement et chaque ligne redirigée démarrent une nouvelle conversation.

Les modèles payants de Go partagent des [limites sur cinq heures, à la semaine et au mois](https://opencode.ai/docs/console/go/#usage-limits). Changer de modèle ne les réinitialise pas. Si Go refuse une requête, Maki ne la renvoie pas. Un HTTP 429 seul ne dit pas si le forfait est épuisé.

**La route Go ne garantit pas une imputation au forfait.** Dans la [Console](https://opencode.ai/console), ouvre **Go subscription** et vérifie que **Use balance** est désactivée avant un essai que tu veux limiter au forfait. Si l’option est active, n’envoie pas la question pour cet essai : après dépassement, OpenCode peut débiter le solde de l’espace [même sur la route Go](https://opencode.ai/docs/console/go/#usage-beyond-limits). Maki ne modifie pas ce réglage. Après l’essai, consulte la consommation du forfait dans **Go subscription** et l’historique d’utilisation de l’espace pour vérifier l’imputation. Si elle reste indéterminée, ne la déduis pas de la trace `-debug`.

## Commandes

En plein écran, tape `/` au début du brouillon pour afficher les commandes. Continue à taper pour filtrer, puis utilise `↑` et `↓` pour naviguer. `Tab` complète sans exécuter. `Entrée` exécute la commande surlignée, même si tu n’as pas fini de la taper. `Échap` ferme les suggestions sans effacer le brouillon. Un texte sans commande correspondante, comme `/tmp/maki`, reste une question ordinaire.

| Commande | Effet |
| --- | --- |
| `/provider` | Choisir un fournisseur et recharger son catalogue de modèles. |
| `/model` | Changer de modèle dans le catalogue du fournisseur actif. |
| `/context` | Inspecter le contenu du prochain envoi : instruction de Maki, [consignes `AGENTS.md`](#consignes-agentsmd), outils proposés et échanges. En plein écran, `Ctrl+S` exporte ce contenu en [JSON dans le dossier de téléchargement](#exporter-le-contexte-en-json). En mode texte interactif, inclut aussi les mesures du dernier tour réussi. |
| `/stats` | Inspecter l’[utilisation du contexte et de la session, les octets du prompt structuré, la grille du préfixe encodé et du cache, puis le bilan du dernier essai et du dernier tour réussi](#lire-les-mesures-des-tours) sans contacter le fournisseur. Disponible en plein écran. |
| `/cost` | [Consulter le coût estimé de la session](#lire-le-coût-estimé), sans envoi. Disponible en plein écran. |
| `/session` | Inspecter l’identifiant, le mode d’enregistrement, le chemin du journal, le dernier tour confirmé et une éventuelle divergence, sans envoi. Disponible en plein écran. |
| `/tools` | Afficher ou [modifier la sélection d’outils](#choisir-les-outils-proposés) sans contacter le fournisseur. |
| `/permissions` | Consulter les règles d’accord des [outils de fichiers](#autoriser-un-accès-hors-périmètre) et du [shell](#exécuter-une-commande-shell) en plein écran, sans contacter le fournisseur. |
| `/yolo` | Basculer le [mode d’autorisation](#mode-dautorisation-normal-et-yolo) (`Normal` ou `YOLO`) pour la session en cours, en plein écran. |
| `/harness` | [Choisir le harnais actif](#choisir-un-harnais-avec-harness) (`Maki` ou `Antigravity`) pour la session en cours, en plein écran. |
| `/clear` | Vider le contexte, l’occupation, le pic et les bilans de tour, puis revenir à l’accueil en plein écran. En mode enregistré, clore la session courante sans supprimer son journal et en démarrer une nouvelle sous un autre identifiant ; en mode mémoire, rappeler qu’aucune reprise sur disque n’est possible. Le cumul de session de `/stats` et `/cost` reste conservé ; la grille du préfixe reste disponible avec un marqueur de nouvelle chaîne. |
| `/compact` | Demander au modèle de remplacer les échanges en mémoire par un résumé, après confirmation. |
| `/autocompact` | Activer le compactage automatique après confirmation, ou le désactiver. |
| `/update` | Vérifier les mises à jour et proposer l’installation. |
| `/quit` | Quitter Maki. |

### Enregistrer une session avec `-record`

Par défaut, la conversation reste en mémoire : Maki ne crée ni répertoire `sessions` ni fichier. En plein écran, `-record` active l’enregistrement explicite d’une nouvelle session sous un identifiant UUID aléatoire. L’identifiant et le mode sont annoncés avant le premier échange ; `/session` les rappelle et indique le chemin, le dernier tour confirmé et une divergence éventuelle. L’option n’est pas mémorisée. Elle est refusée hors plein écran, en mode texte, avec une entrée ou une sortie redirigée, avec `-model '?'`, avec `-logout` et sous Antigravity, sans créer de fichier.

Le journal JSONL est écrit dans `~/.maki/sessions/<uuid>.jsonl` avec un répertoire `0700` et un fichier `0600` lorsque la plateforme le permet. Le rattachement au dossier de lancement vit dans un fichier voisin `<uuid>.project`, remplaçable et séparé : le journal portable ne contient aucun chemin absolu de projet. Chaque tour adopté après affichage est ajouté dans l’ordre avec sa question, ses lots d’appels et résultats indivisibles, sa réponse finale, le fournisseur, le modèle, le profil et l’effort de raisonnement, les mesures brutes disponibles (absence et zéro distingués), l’instantané des consignes globales et locales et les noms des outils proposés. Un compactage réussi est enregistré avec son résumé et le nombre de messages remplacés ; un contexte retenu après une mutation déjà exécutée est enregistré à part comme non confirmé. Les fragments de réponse, les appels non exécutés, le raisonnement affiché, les identifiants d’accès et de transport, les enveloppes HTTP et les traces ne sont jamais enregistrés.

Format v1 : une ligne d’en-tête JSON (`format` valant `maki-session`, `version` valant `1`, `id` UUID, `created` RFC 3339) puis des enregistrements `turn`, `compact` ou `retained`, chacun avec `seq` croissant à partir de 1, `prev` (empreinte du journal précédent, ou SHA-256 de la ligne d’en-tête sans saut de ligne pour le premier), `type`, `time` RFC 3339, `checksum` et `data`. Le `checksum` est le SHA-256 hexadécimal de `seq + "\n" + prev + "\n" + type + "\n" + time + "\n" + dataJSON`, où `dataJSON` désigne exactement les octets du champ `data` encodés en JSON compact sans échappement HTML. Le contrôle vérifie le format, la version, l’identité, l’ordre, la chaîne des empreintes, le schéma strict et des bornes de 4 Mio ; une ligne tronquée, une lacune, un doublon d’identifiant ou une divergence sont signalés sans réécriture automatique. Un seul écrivain tient un verrou exclusif par session. Une écriture refusée ou interrompue préserve le dernier état confirmé, marque la session divergente dans `/session` et empêche tout ajout ultérieur au-delà de la lacune. Aucune purge ni rotation automatique n’est faite ; supprimer le `<uuid>.jsonl`, son fichier `.project` et son verrou `.lock` éventuel retire la session.

Le journal est stocké en clair et peut contenir des messages, des consignes et des résultats d’outils sensibles. Un accord d’enregistrement ne vaut pas autorisation d’envoi. `/clear` ne supprime pas le journal précédent : en mode enregistré, il libère le verrou, clôt la session, annonce son identifiant resté sur disque et crée une nouvelle session avec un nouvel identifiant ; en mode mémoire, il indique qu’aucune reprise sur disque n’est possible. Sous Antigravity, `/session` reste une commande propre à Maki qui explique comment revenir sur Maki et ne modifie ni n’enregistre la session ACP.

### Choisir un harnais avec `/harness`

En plein écran, `/harness` choisit l’agent qui conduit la conversation entre **Maki** (actif au démarrage) et **Antigravity**. `/provider` reste dédié au fournisseur d’inférence du harnais Maki. Le choix de `/harness` n’est pas mémorisé d’un lancement à l’autre et n’existe pas en mode texte. Parcourir le menu ou l’annuler avec `Échap` ne lance aucun processus et ne modifie pas la conversation.

**Prérequis pour Antigravity.** Installe le [CLI officiel `agy`](https://antigravity.google/docs/cli/acp/) et connecte-toi au préalable avec ton compte **Google AI Pro** (`agy login`). Avant de lancer `agy acp --sandbox`, Maki affiche le dossier de travail, le périmètre d’accès du CLI et les conditions de consommation, puis attend ta confirmation.

**Vérifications et limites du forfait.** Avant tout envoi, Maki retire les variables d’environnement susceptibles de basculer vers une clé API ou un projet Google Cloud (`GEMINI_API_KEY`, `AGY_ADC_AUTH`, `GOOGLE_CLOUD_*`), vérifie `~/.gemini/antigravity-cli/settings.json` (blocage si `modelProvider`, `gcp.project`, `useG1Credits: true`, `toolPermission: "always-proceed"`, `allowNonWorkspaceAccess: true` ou des règles `permissions.allow` sont présents), puis contrôle dans ACP le forfait `g1-pro-tier` (`Google AI Pro`) et le mode de revue `default`. Si l’une de ces conditions manque, l’activation est bloquée sans rediriger le message vers Maki. Comme `agy acp` n’expose pas le réglage serveur des crédits IA, vérifie dans Antigravity que le dépassement payant par crédits reste désactivé sur ton compte et compare ton relevé si besoin.

**Commandes disponibles et isolation.** Sous Antigravity, son nom, son forfait et son modèle actif apparaissent près de l’éditeur, et les compteurs de Maki sont masqués. Les messages ordinaires vont à la même session Antigravity, avec réponses au fil de l’eau, actions et demandes de permission ACP que Maki n’approuve jamais automatiquement (`Échap` interrompt le tour en cours). Antigravity conserve sa propre boucle, ses outils, ses appels au modèle, ses hooks et ses serveurs MCP, et ne suit pas `.agentignore` pour les lectures dans le dossier de travail. `/model` permet de changer de modèle Antigravity dans la session en cours (`session/set_model`) sans modifier le modèle Maki ni le mode de revue `default`. `/harness` et `/quit` restent locales ; les commandes propres à Maki (`/provider`, `/context`, `/stats`, `/tools`, `/permissions`, `/yolo`, `/clear`, `/compact`, `/cost`, `/session`, `/autocompact`, `/update`) expliquent comment revenir sur Maki sans modifier sa session ni rien envoyer au CLI.

**Retour sur Maki.** Les conversations et le rappel de saisie restent isolés dans les deux sens, mais le dossier de travail est partagé : changer de harnais n’annule aucune modification de fichier. Revenir sur Maki via `/harness` demande confirmation, ferme le processus Antigravity et restaure la conversation, le fournisseur et le modèle de Maki. Une nouvelle activation d’Antigravity ouvre toujours une session vierge.

### Mises à jour

`maki --version` affiche la version du processus lancé, son commit si disponible et sa plateforme. Un binaire publié vérifie GitHub une fois au démarrage en plein écran, y compris avec un fournisseur local. GitHub reçoit une requête HTTPS (notamment ton adresse IP), sans profil, modèle, répertoire ni conversation. Après trois secondes ou en cas d’erreur, Maki abandonne silencieusement. Aucun cache entre les lancements, aucune relance périodique.

Pour éviter cette connexion automatique, ajoute `"no_update_check":true` dans `~/.maki/settings.json`. Un fichier de réglages illisible ou invalide laisse aussi la vérification automatique désactivée. Le mode texte, les scripts et les versions `dev` ne vérifient jamais automatiquement. Les vérifications manuelles restent possibles.

Un `*` à côté de la version indique une nouvelle version stable. `/update` vérifie à nouveau, affiche les nouveautés et demande confirmation. `Échap` revient à la conversation avant l’installation. Une fois la mise à jour installée, `Continue session` garde le contexte et la version en cours. `Restart Maki` démarre une session vide : la conversation en mémoire sera perdue.

Depuis le terminal, sans fournisseur configuré :

- `maki update --check` : interroger GitHub sans installer ;
- `maki update` : installer directement la dernière version stable si elle est plus récente ;
- `maki update --rollback` : restaurer hors ligne le binaire précédent, puis vérifier avec `maki --version`.

Une installation vérifie la signature du manifeste, l’archive et le démarrage du nouveau binaire. Elle nécessite un dossier accessible en écriture. Si le binaire est verrouillé, ferme les autres sessions avant de réessayer. Sous Windows, si une interruption a laissé `maki.exe` absent, vérifie le fichier de secours indiqué dans le dossier d’installation (`maki.exe.previous` pour une mise à jour, `maki.exe.replaced` pour une restauration) avant de le renommer en `maki.exe`. En cas de doute, réinstalle depuis la release officielle. Une version `dev` ne peut pas se remplacer.

### Changer de modèle ou de fournisseur

**Changer de fournisseur ou de modèle conserve tout le contexte**, y compris les résultats d’outils, les réponses et les résumés qui en dérivent. Les compteurs restent, mais l’estimation d’occupation disparaît jusqu’à ce que le nouveau modèle fournisse ses propres mesures. Le prochain envoi transmettra le contexte au modèle actif, sans autre confirmation pour une question. Cela inclut les échanges d’une conversation locale si tu passes à OpenCode, à Ollama Cloud ou à un autre fournisseur distant. Au prochain envoi, Ollama Cloud reçoit donc aussi l’historique précédent, sauf après `/clear`. Vérifie `/context` et tape `/clear` avant l’envoi si tu ne veux pas partager cet historique. Si aucun outil n’est proposé au nouveau modèle, les anciens appels et résultats sont transmis en texte, sans exécuter d’outil.

Dans le catalogue, tape du texte pour filtrer les modèles sans nouvelle requête. Utilise les flèches et `Entrée` pour choisir, ou `Échap` pour annuler. **Valider un modèle affiché ne lance aucune génération** : si le catalogue contient déjà ses capacités, aucune requête n’est envoyée avant le premier tour ; sinon (par exemple avec Ollama), Maki interroge uniquement ses métadonnées afin de connaître immédiatement ses niveaux de raisonnement. Maki surligne le modèle actif s’il figure dans le catalogue de l’offre active. Un modèle présent dans une autre offre n’est pas présélectionné, même si son identifiant est identique, notamment entre Ollama et Ollama Cloud. Pour actualiser la liste de `/model`, repasse par `/provider`. Choisir la ligne GitHub Copilot vérifie l’accès et charge le catalogue. Valider un modèle de ce catalogue, même le modèle actif, met fin à l’accord de compactage automatique.

Dans le menu `/provider` :

- Une coche verte indique qu’une entrée non vide correspondante existe dans `~/.maki/settings.json` : `ollama-cloud`, `omlx`, `opencode`, `opencode-go`, ou `copilot-client-id` pour GitHub Copilot. OpenAI et Ollama n’ont pas d’entrée dédiée et n’affichent jamais de coche. Ouvrir le menu ne contacte aucun fournisseur et ne valide pas l’accès. Sur une ligne locale, `F1` ouvre la documentation officielle. Une déconnexion ne supprime pas l’entrée de configuration et laisse donc la coche en place.
- Sur OpenAI, `Entrée` utilise directement le profil choisi avec `-account` ou `default`. Une autorisation dans le navigateur peut être nécessaire.
- Sur GitHub Copilot, `Entrée` vérifie l’accès et charge le catalogue. Si aucune session n’est mémorisée, Maki peut afficher le [code d’appareil](#github-copilot-expérimental). Ouvrir le menu ou déplacer le curseur ne contacte pas Copilot.
- Sur **OpenCode (pay as you go)** ou **OpenCode Go**, `Entrée` charge uniquement le catalogue de l’offre choisie. Ouvrir le menu ou déplacer le curseur ne contacte pas OpenCode. Maki ne lance pas de connexion par navigateur. Le libellé près du modèle indique la route, pas la provenance du paiement.
- Sur **Ollama Cloud**, `Entrée` charge le catalogue distant. Ouvrir le menu ou déplacer le curseur ne contacte aucun fournisseur. Maki n’y propose ni connexion par navigateur ni déconnexion. Un 401 rouvre le panneau de clé ; un 402 ou 403 s’affiche comme erreur du catalogue sans demander de nouvelle clé. Le libellé « Ollama » indique le serveur contacté par Maki (`127.0.0.1:11434`), pas une garantie d’inférence sur la machine.
- Si aucune clé n’est enregistrée pour le fournisseur choisi, ou si le serveur refuse la clé enregistrée (401 ou 403), un panneau de saisie masquée indique le fournisseur et le chemin de `~/.maki/settings.json`. `Entrée` valide la saisie puis charge le catalogue sans envoyer d’échange au modèle. `Échap` revient au menu sans créer ni modifier le fichier et sans changer la session active ni le choix mémorisé. Une saisie vide, espacée ou de format invalide reste dans le panneau avec une erreur. oMLX n’est demandé qu’après un refus d’accès sans clé. Hors plein écran ou dans `-model '?'`, aucun panneau n’apparaît : l’erreur nomme le fichier à renseigner avant tout appel réseau. La reprise du choix mémorisé et l’ouverture du menu `/provider` n’affichent jamais ce panneau.
- Sur OpenAI ou GitHub Copilot, `Ctrl+D` demande confirmation avant la déconnexion locale. Le contexte et le choix mémorisé restent en place. Si tu déconnectes le fournisseur actif, valide un modèle avec `/provider` pour te reconnecter, ou choisis un autre fournisseur avant tout envoi.

## Raccourcis

En plein écran, saisis ta question entre les deux traits. Le fournisseur et le modèle actifs apparaissent au-dessus de l’éditeur, à droite. En bas à gauche, le dossier de lancement reste local (`~` désigne ton dossier personnel). L’éditeur grandit vers le haut, puis défile au-delà de 30 % de la hauteur de la fenêtre.

| Touche ou geste | Action |
| --- | --- |
| `←` et `→` | Déplacer le curseur dans la ligne. |
| `↑` et `↓` | Changer de ligne dans le brouillon. Sur la première ligne, `↑` rappelle les questions précédentes. Sur la dernière, `↓` revient aux plus récentes, puis au brouillon initial. |
| `Ctrl+J`, `Maj+Entrée` ou `Ctrl+Entrée` | Insérer une nouvelle ligne. |
| `Maj+Tab` | Faire défiler l’effort de raisonnement du modèle actif (`default`, puis les niveaux pris en charge par effort croissant, puis retour à `default`). |
| `Entrée` | Envoyer la question. |
| `Échap` | Interrompre la génération, quitter `/context` ou annuler une sélection. |
| `Ctrl+S` | Dans la vue plein écran `/context`, [exporter le contenu du prochain envoi en JSON](#exporter-le-contexte-en-json). |
| Clic-glisser sur macOS | Sélectionner le texte visible dans la conversation ou un panneau textuel (`/context`, `/stats`, `/session`, `/cost`, `/tools`, `/permissions`, etc.). Relâcher pour le copier. |
| Molette, pavé tactile, `Page précédente` ou `Page suivante` | Faire défiler la conversation. |
| `Ctrl+C` | Vider le brouillon. Une seconde pression à moins de 500 ms quitte Maki, même si le brouillon était vide ou si une génération est en cours. |

Sur macOS, fais glisser la souris **sans `Maj`** pour limiter la sélection au panneau Maki, même sous Herdr. Le texte reste fixe pendant le geste. Au relâchement, Maki remplace le contenu du presse-papiers via `pbcopy`, sans `Cmd+C`. La copie conserve les retours à la ligne et l’indentation propre au contenu, sans les coupures dues à la largeur du panneau ni les marges et barres ajoutées par `/context` ou `/stats`. Un clic simple ou un glissement limité à la marge ne copie rien. Si tu fais défiler le texte pendant le geste, la sélection est annulée.

Le premier `Ctrl+C` ne touche ni au contexte ni aux questions déjà envoyées. Les écrans modaux gardent leurs propres raccourcis.

`Maj+Tab` ne déclenche aucun appel réseau, ne modifie ni le brouillon ni le curseur et ne remplace pas `Tab` dans le menu `/`. En mode `default`, Maki laisse la requête inchangée (sans surcharger ni désactiver le raisonnement). Le niveau choisi apparaît près du modèle actif, reste conservé entre les tours et après `/clear`, est mémorisé dans `state.json` avec le fournisseur et le modèle actifs, puis restauré au prochain lancement si le même couple est repris et si le niveau est encore proposé. Il revient à `default` au changement effectif de modèle ou de fournisseur. Si aucun niveau n’est établi pour le modèle et le protocole actifs, `Maj+Tab` signale que le réglage est indisponible.

Tu peux modifier une question rappelée sans changer l’original. Seule `Entrée` l’envoie. Maki garde tes questions en mémoire jusqu’à sa fermeture, même après une interruption ou `/clear`. Le rappel ne rétablit pas les échanges effacés dans le contexte du modèle. Les commandes locales ne figurent pas dans cet historique.

Un dégradé orange parcourt le trait supérieur de la saisie en aller-retour pendant le tour, de l’attente à la fin de la réponse. Avec `"no_color":true`, une courte encoche suit le même trajet sans couleur. `Échap` interrompt la génération et le trait redevient continu. La réponse apparaît progressivement. Remonte pour relire un passage sans que les nouveaux fragments déplacent le texte. Reviens en bas pour reprendre le suivi. En cas d’échec après le premier fragment, Maki signale que la réponse est partielle. À la sortie, le terminal précédent réapparaît sans que Maki y réimprime la conversation.

Lorsque le modèle diffuse une réflexion (Chat Completions, Messages ou Responses), Maki l’affiche progressivement en gris au-dessus de la réponse, conservée avec l’échange jusqu’à `/clear`. Sans couleur, deux lignes fines encadrent la réflexion pour la séparer de la réponse. Elle reste écartée du contexte, de `/context`, de l’export JSON, des traces `-debug`, des erreurs et des mesures. Un flux de réflexion trop long est tronqué avec un repère visible, sans retarder la réponse. Les blocs opaques comme `redacted_thinking` restent ignorés. Pour Responses, le résumé est affiché s’il est émis, sinon le texte brut, sans mélanger les deux flux. En mode texte et en entrée redirigée, la réflexion n’est pas affichée.

En plein écran sur macOS et Linux, Maki active le protocole clavier Kitty (mode désambiguïsation) et `modifyOtherKeys` (niveau 1) sur l’écran alternatif, puis les désactive en quittant. `Maj+Entrée` et `Ctrl+Entrée` insèrent ainsi une nouvelle ligne dans Ghostty, Herdr et les terminaux compatibles ; `Option+Entrée` fonctionne aussi quand le terminal envoie `Échap` puis `Entrée`. Le contenu collé n’est pas réécrit. Si ton terminal ne rapporte pas les modificateurs sur `Entrée`, utilise `Ctrl+J` ou associe `Maj+Espace` dans iTerm2 à `Send Hex Code` avec la valeur `0x0a` dans `Settings > Profiles > Keys > Key Mappings` ([documentation](https://iterm2.com/documentation-preferences-profiles-keys.html)). Ce raccourci envoie le même octet que `Ctrl+J` et s’applique à tout le profil. Si un espace ordinaire apparaît dans Herdr, utilise `Ctrl+J`.

## Contexte et cache

Quand tu saisis une question au clavier, Maki envoie son instruction fixe puis les consignes `AGENTS.md` actives dans `instructions` sur la route Responses. Dans `input`, il envoie le résumé s’il y en a un, les échanges réussis qui ne sont pas résumés, du plus ancien au plus récent, puis la nouvelle question. Si une réponse échoue ou si tu l’interromps, la question et la réponse partielle peuvent rester à l’écran, mais elles ne rejoignent pas le contexte. Une réponse réussie sans statistiques y figure bien.

`/context` et `/clear` agissent localement, sans contacter le fournisseur. En plein écran, `/context` montre uniquement le contenu du prochain envoi et `/stats` porte les mesures de tokens et d’occupation ; fais défiler l’une ou l’autre vue et reviens avec `Échap`. En mode texte interactif, `/context` conserve ses mesures. En plein écran, `/clear` retire aussi les échanges affichés et revient à l’accueil sans changer de fournisseur ni de modèle. En mode texte, il affiche `Context cleared. This session is not recorded; nothing can be resumed from disk.` sans effacer ce qui a déjà été imprimé. Cette commande réinitialise l’occupation courante, le pic d’occupation et les bilans de tour, mais ne supprime ni le cumul de session de `/stats` et `/cost`, ni les requêtes déjà transmises, ni les traces, ni le cache du fournisseur, ni un éventuel journal de session déjà enregistré.

### Exporter le contexte en JSON

En plein écran, lorsque la vue `/context` est ouverte, `Ctrl+S` enregistre le contenu du prochain envoi dans un fichier `maki-context-AAAAMMJJ-HHMMSS.json` du dossier de téléchargement de l’utilisateur : `~/Downloads` sur macOS, le dossier Téléchargements système sur Windows, et `XDG_DOWNLOAD_DIR` s’il est défini ou `~/Downloads` sinon sur Linux. Le nom utilise l’heure locale. Une collision ou un export répété ajoute un suffixe (`-2`, `-3`, etc.) sans jamais écraser un fichier existant. Si le dossier est introuvable ou non inscriptible, Maki signale l’échec sans créer de fichier partiel ni changer de dossier.

Le fichier est un JSON UTF-8 lisible par un outil standard, sans enveloppe propre à un fournisseur et sans mesures de tokens, d’occupation ni de coût. Il contient `format` et `version`, `instructions` (l’instruction de Maki), `agents` (la source globale puis la source du projet avec leur portée, leur état et leur contenu, `null` lorsqu’elles sont inactives ou introuvables), `tools` (les définitions proposées avec leurs paramètres, `null` lorsqu’aucun outil n’est proposé) et `messages` dans l’ordre de `/context`. Un message texte garde son rôle et son contenu intégral ; un lot d’appels d’outils conserve son regroupement et, pour chaque appel, le nom, l’identifiant, les arguments et le résultat, y compris les textes multilignes ou Unicode sans repli ni troncature.

L’export reste local : il ne contacte pas le fournisseur, ne modifie ni le contexte, ni les compteurs, ni le presse-papiers, et peut être répété. Le fichier peut contenir des résultats d’outils sensibles ; sur les plateformes qui le permettent, il est créé avec les permissions `0600`. Maki n’écrit aucun contenu du contexte dans ses traces ou dans l’erreur affichée, et confirme le succès par le nom du fichier. `Ctrl+S` n’agit ni en mode texte interactif, ni dans `/stats`, `/cost`, `/tools`, `/permissions` ou les autres panneaux, ni dans un panneau modal ou sous Antigravity ; `Échap` continue de fermer `/context`.

### Consignes `AGENTS.md`

**En mode interactif, Maki charge les consignes au démarrage et les transmet sans confirmation à chaque modèle sélectionné, même distant.** Vérifie `/context` avant ta première question dans un projet inconnu. Les consignes peuvent apparaître dans les traces `-debug`. N’y mets pas de secrets. `-tools=` ne désactive pas ce chargement.

1. Pour tes préférences globales, renseigne `~/.maki/AGENTS.md` (sous Windows, `%USERPROFILE%\.maki\AGENTS.md`). Les installateurs publiés créent `~/.maki` et ce fichier vide s’il est absent ; tu peux aussi le créer toi-même.
2. Pour les conventions du projet, crée `AGENTS.md` dans le dossier où tu lances Maki. Pour l’exclure, ajoute `/AGENTS.md` au [`.agentignore`](#exclusions-avec-agentignore) de ce dossier avant le lancement. Maki ne cherche ni dans les parents ni dans les sous-dossiers.
3. Tape `/context` : tu vois l’instruction de Maki, puis la source globale et la source du projet avec leur état. Le texte du projet peut préciser les conventions globales. Ces consignes ne déclenchent aucun outil et ne modifient pas les permissions du harnais. Les chemins des sources et leur état ne sont pas ajoutés aux instructions transmises.

Chaque fichier doit être un fichier texte UTF-8 ordinaire de 32 Kio au maximum (64 Kio cumulés). Maki ne crée ni ne modifie ces fichiers et ne suit ni les liens ni les références dans leur contenu. Un fichier absent ou vide n’ajoute rien. Un fichier illisible, invalide ou trop long reste inactif en entier. Si les deux emplacements coïncident, Maki ne charge le fichier qu’une fois, comme source globale.

Le préfixe reste identique après `/clear`, compactage et changement de fournisseur. Relance Maki pour prendre en compte un changement, y compris une exclusion. Avec une entrée redirigée, Maki ne lit aucun des deux fichiers.

### Résumer les échanges à la demande

1. Ouvre `/context` pour voir ce qui sera envoyé. Saisis `/compact`, vérifie le destinataire, puis confirme avec `Ctrl+Y` en plein écran ou `yes` en mode texte. Annule avec `Échap` en plein écran ou `Entrée` sans texte en mode texte.
2. Après un succès, rouvre `/context`. Le résumé apparaît comme un message de l’assistant, sans l’autorité d’une instruction. Dans `/stats`, l’occupation courante est indisponible jusqu’à un tour mesuré avec le nouveau contexte, tandis que le pic d’occupation depuis le dernier `/clear` conserve le maximum atteint avant le compactage. Les anciens échanges restent à l’écran, mais ne sont plus renvoyés. `/clear` retire aussi le résumé.

La confirmation transmet l’historique actif entier au destinataire affiché, y compris les résultats d’outils et tout résumé dérivé. Le résumé peut omettre ou déformer des informations, et le gain de place n’est pas garanti. Sans nouvel échange, Maki n’envoie rien. En cas d’échec, d’appel d’outil ou d’interruption (`Échap` en plein écran, `Ctrl+C` en mode texte pendant l’inférence), Maki garde le contexte et les mesures précédents sans relancer.

### Activer le compactage automatique

Au démarrage, le compactage automatique est désactivé. Tape `/autocompact`, vérifie le fournisseur et le modèle affichés, puis confirme avec `Ctrl+Y` en plein écran ou `yes` en mode texte. Cet accord autorise au plus un renvoi de l’historique actif entier par tour, y compris les résultats d’outils présents dans le contexte. Il n’est pas mémorisé et prend fin quand tu retapes `/autocompact`, que tu fermes Maki ou que tu sélectionnes un autre destinataire. Une nouvelle connexion au même fournisseur et modèle demande aussi un nouvel accord. `/clear` laisse l’accord en place et `/compact` demande toujours sa propre confirmation.

Après une réponse finale réussie, Maki tente le compactage si l’occupation estimée atteint **75 %** de la fenêtre avant arrondi, cache inclus, et qu’il reste au moins **1 024 tokens estimés** pour la consigne et le résumé. En dessous du seuil, il ne fait rien. Si l’occupation ou la fenêtre est inconnue, ou si la marge manque, il indique la raison et n’envoie rien. La marge n’est pas une limite de génération et ne garantit pas que la requête tiendra.

Maki annonce le compactage après la réponse et ne tente pas de compacter le résumé lui-même. Interromps-le avec `Échap` en plein écran ou `Ctrl+C` en mode texte. En cas d’interruption ou d’échec, le tour qui vient de réussir reste dans `/context`, sans relance automatique.

### Choisir les outils proposés

Par défaut, Maki sélectionne `read`, le shell natif (`bash` sur macOS/Linux, `powershell` sur Windows), `edit` et `write`. Le catalogue comprend aussi `ls`, `find` et `grep`, désactivés au démarrage. Seuls les outils sélectionnés et compatibles avec la machine, le mode et la route sont proposés au modèle. Si le shell manque, Maki ne le remplace pas.

`-tools` remplace la sélection initiale. Par exemple, `-tools ls,grep` ne sélectionne que ces deux outils et `-tools=` démarre sans outils. Un nom inconnu arrête le lancement avant tout contact fournisseur.

Tape `/tools` pour voir la sélection (`enabled` ou `disabled`) et les motifs d’indisponibilité (`unavailable`). Pour ajouter `grep` au prochain envoi, tape `/tools enable grep`, même après un démarrage sans outils. Retire-le avec `/tools disable grep`. Ces choix survivent à `/clear` et au changement de fournisseur ou de modèle, mais pas à un redémarrage. La commande fonctionne aussi en mode texte interactif (y compris avec `-debug` lorsque les traces partagent le terminal), où les outils restent indisponibles.

`/context` montre les définitions séparément des appels et des résultats. Après un changement de modèle, si les capacités ne sont pas encore vérifiées, la vue le signale : rouvre-la après le premier envoi pour voir les définitions que Maki peut proposer. Désactiver un outil n’efface pas ses résultats déjà en mémoire ; utilise `/clear` pour qu’ils ne soient plus envoyés. Les [exceptions des outils de fichiers](#autoriser-un-accès-hors-périmètre) et les [lancements du shell](#exécuter-une-commande-shell) nécessitent chacun un accord ponctuel. Pour n’autoriser que les outils de lecture dédiés, démarre avec `-tools read,ls,find,grep`.

Pour ajouter un outil natif depuis les sources, suis la [procédure de développement](DEVELOPPEMENT.md#ajouter-un-outil-natif).

### Enchaîner des outils

Le modèle peut demander jusqu’à huit appels à `read`, `ls`, `find`, `grep`, `bash` ou `powershell` dans une même inférence. Maki vérifie les arguments de tout le lot avant tout accès, exécute les appels séquentiellement dans l’ordre (avec une demande d’accord ponctuelle par commande shell en mode Normal) et renvoie tous leurs résultats ensemble. Si un appel est refusé ou échoue, les suivants ne sont pas exécutés et aucun résultat de ce lot n’est envoyé ; une commande déjà lancée conserve toutefois ses effets locaux. Pour qu’un résultat guide l’appel suivant, comme dans `find` puis `read`, le modèle doit faire les deux demandes sur des inférences séparées. Les appels de lecture et de shell peuvent s’enchaîner sans plafond par tour ; chaque outil conserve ses propres limites. Une demande d’`edit` ou de `write` doit être seule et ne peut être suivie que d’une réponse finale, sans nouvelle exécution d’outil.

Pour `bash` et `powershell`, chaque commande s’exécute dans un nouveau shell non interactif depuis le dossier de lancement. Un code de sortie non nul ou un délai dépassé avec arrêt confirmé donne un résultat exploitable au modèle ; si l’arrêt est incertain, Maki interrompt le tour.

Une réponse finale sans appel termine le tour. `/context` montre alors les paires dans l’ordre et les appels regroupés en lots ; `/stats` donne les mesures de chaque inférence.

Appuie sur `Échap` pour interrompre la chaîne. En cas d’interruption, de refus ou d’erreur, notamment si le fournisseur signale une fenêtre de contexte dépassée, Maki ne relance pas le modèle et ne compacte pas le tour en cours. Le dernier contexte réussi reste intact, sauf si le dernier outil exécuté est `edit`, `write` ou le shell et a produit un résultat : Maki conserve alors l’appel et le résultat même si la réponse finale échoue. Le fil indique combien de résultats ont déjà été transmis et si l’envoi du résultat suivant est incertain. Ni l’interruption ni `/clear` n’annulent un envoi déjà effectué.

<a id="autoriser-une-lecture-dessai"></a>

### Observer une lecture

**Le modèle peut demander une lecture sans que tu aies nommé le fichier.** Si `read` est proposé, Maki peut transmettre sans confirmation un extrait admissible du dossier de lancement ou d’un sous-dossier, y compris à un modèle distant. Pour ne partager aucun fichier via les outils, démarre avec `-tools=`. `/tools disable read` désactive uniquement `read`. `/clear` retire les extraits du contexte mais ne désactive pas l’outil.

`read` est disponible en plein écran sur macOS, Linux et Windows, y compris avec `-debug` lorsque `stderr` est redirigé (`2>traces.log`), sur tous les fournisseurs pris en charge :
- **Ollama** : modèles déclarés compatibles avec `tools` dans `/api/show`, locaux ou distants.
- **Ollama Cloud** : modèles dont les `capabilities` de `POST https://ollama.com/api/show` incluent `tools`.
- **OpenCode / OpenCode Go** : modèles déclarés `capabilities.tools.supported: true` dans `/v1/models`.
- **GitHub Copilot** : modèles déclarés `capabilities.supports.tool_calls: true` dans `/models`, sur les trois protocoles (Responses, Chat Completions et Messages).
- **oMLX** et **OpenAI (forfait ChatGPT)** : proposés par défaut sur leur route Responses faute de champ de capacité dans le catalogue ; utilise `-tools=` ou `/tools disable read` si un modèle les refuse.
- **llama.cpp** : outils natifs non proposés sur sa route Chat Completions texte (`/tools` les marque indisponibles).

Le modèle choisit s’il appelle l’outil. Pour garder l’inférence sur ta machine avec Ollama, [désactive le cloud dans Ollama](https://docs.ollama.com/faq#how-do-i-disable-ollama-cloud-features).

1. Lance Maki dans un dossier d’essai ne contenant que des données fictives, dont `docs/fictif.txt` avec trois lignes distinctes. Demande « Utilise read pour lire docs/fictif.txt en indiquant seulement le chemin ». Si le modèle n’envoie que `path`, le fil affiche `✓ read  docs/fictif.txt · start 1 · limit 200 lines` avant la réponse.
2. Demande ensuite « Lis uniquement la deuxième ligne de docs/fictif.txt avec read ». Si le modèle demande cette plage, le fil affiche `✓ read  docs/fictif.txt · start 2 · limit 1 line`. La plage indique la demande effective, pas le nombre de lignes lues. La trace ne recopie pas l’extrait ; la réponse du modèle peut le citer.
3. Après la réponse finale, ouvre `/context` pour voir l’appel original et le résultat, puis `/stats` pour les mesures de chaque inférence. Au changement de fournisseur, le contexte suit le prochain envoi, extraits et résumés compris.

Le symbole et le nom de l’outil indiquent le statut local : `✓ read` en vert après un succès, `× read` en rouge si la lecture échoue, `– read` en gris si la demande n’est pas exécutée. Avec `"no_color":true`, les symboles restent visibles sans couleur. Le motif d’un problème figure sous la trace. Une demande non exécutée montre les arguments reçus sans ajouter de valeurs par défaut. Un succès local reste affiché même si la relance échoue ou est interrompue.

`read` ne filtre pas les fichiers par nom, caractère, extension, caractère caché ou présomption de sensibilité. Maki lit des extraits UTF-8 sans octet NUL dans les fichiers ordinaires, y compris les fichiers cachés, Unicode ou sans extension. **Sans règle `.agentignore` applicable, un fichier sensible dans le dossier de lancement peut être lu, modifié ou transmis automatiquement, même à un modèle distant.** Même sous accord, Maki refuse `..`, les liens symboliques, les fichiers à plusieurs liens physiques et les changements de périphérique pendant la lecture depuis la racine autorisée. Une lecture est limitée à 200 lignes, 32 Kio de résultat et 1 Mio parcouru. Une troncature par ces limites est signalée. Si la première ligne demandée n’est pas atteinte, Maki n’envoie pas d’extrait.

### Exclusions avec `.agentignore`

Pour exclure des fichiers des accès automatiques de `read`, `grep`, `edit` et `write`, crée un `.agentignore` dans le dossier de lancement ou un sous-dossier. **Maki n’applique jamais les règles de `.gitignore`**, même si `.agentignore` est absent ou vide. Un fichier suivi par Git peut être exclu, et inversement.

```gitignore
# Exclure les fichiers locaux, sauf le modèle d’exemple
.env
.env.*
!.env.example
/private/
```

Les motifs reprennent la syntaxe de `.gitignore`. Dans cet exemple, les trois premiers motifs s’appliquent aussi aux sous-dossiers. `/private/` ne vise que le dossier `private` situé à côté du fichier de règles. Maki lit les `.agentignore` du dossier de lancement jusqu’au dossier de la cible. La dernière règle applicable l’emporte, avec la casse exacte. Une négation `!` ne réinclut pas un fichier dont le dossier parent reste exclu.

Une lecture explicite d’un fichier exclu demande un [accord ponctuel](#autoriser-un-accès-hors-périmètre) sur ce fichier et la plage de lignes demandée. `ls` et `find` peuvent toujours en révéler le nom. Le [shell](#exécuter-une-commande-shell) n’applique pas ces règles.

Maki lit au plus 64 Kio par fichier de règles et 256 Kio au total par appel à `read`. Si les règles ou le nom exact de la cible ne peuvent pas être vérifiés dans les limites du contrôle, Maki refuse la lecture sans proposer d’exception. Ni les règles ni un extrait refusé ne sont envoyés.

### Modifier un passage

**Avec `edit` actif, Maki peut modifier un fichier texte sans confirmation dans le périmètre automatique.** Valide le plan dans la conversation. `/tools disable edit` désactive uniquement `edit` : `write` et le shell peuvent aussi écrire. Maki ne vérifie pas qu’un appel respecte le plan formulé en texte.

Dans un dossier jetable, écris `couleur=bleu` dans `Makefile` puis demande de remplacer `couleur=bleu` par `couleur=vert`. Si le modèle utilise `edit`, le fil affiche le chemin et la différence appliquée. `/context` contient l’appel et un statut, sans différence ni extrait ajouté au résultat. Le passage doit correspondre octet pour octet et n’apparaître qu’une fois. Pour une [exception de chemin](#autoriser-un-accès-hors-périmètre), l’accord autorise la lecture locale puis l’écriture proposée, sans seconde demande.

`edit` exige un fichier existant, UTF-8 sans NUL, de 1 Mio au plus avant et après remplacement, et une différence de 16 Kio au plus. Maki préserve le propriétaire, le groupe, les permissions et les octets hors remplacement. Il refuse les ACL, les drapeaux spéciaux et les attributs étendus, avec une seule exception sur macOS : `com.apple.provenance`. Maki laisse macOS gérer cet attribut sans garantir que sa valeur reste identique après remplacement. `com.apple.quarantine` reste bloquant. L’écriture est limitée aux volumes APFS locaux sur macOS et aux volumes ext4, XFS, Btrfs ou tmpfs sur Linux lorsque les contrôles de métadonnées sont disponibles.

Maki recontrôle la cible et ses octets avant le renommage atomique. Un changement détecté arrête l’écriture. Il reste une fenêtre entre ce contrôle et le renommage : évite les écritures simultanées depuis un autre éditeur. Si la réponse finale échoue après modification, le fichier reste modifié, sans réessai ni annulation implicite.

<a id="creer-ou-reecrire-un-fichier"></a>

### Créer ou réécrire un fichier

**Avec `write` actif, Maki peut créer ou réécrire un fichier entier sans confirmation dans le même périmètre qu’`edit`.** Pour désactiver cet outil, tape `/tools disable write`. Le modèle fournit `path`, `operation` et `content`. `create` exige un dossier parent existant et crée un fichier en `0600`, sans pouvoir écraser une entrée concurrente. `replace` exige un fichier existant et remplace tout son contenu. Maki ne bascule jamais d’une opération à l’autre.

Sur une copie jetable, demande « Crée `Makefile` avec `couleur=bleu` en mode `create` », puis demande la même création : le premier appel crée le fichier, le second refuse de l’écraser. Le fil montre l’opération, la taille et la différence locale, y compris si le contenu est vide. Seul un statut rejoint le résultat transmis. Les plafonds, les volumes et les restrictions de métadonnées sont ceux d’[`edit`](#modifier-un-passage). Hors périmètre, un accord porte sur le chemin, l’opération et le contenu exacts.

### Observer une liste de répertoire

**Avec `ls` actif, Maki transmet sans confirmation les listes dans le dossier de lancement, même à un modèle distant.** Pour empêcher de nouvelles listes, tape `/tools disable ls` avant ta question. Pour essayer uniquement `ls`, lance Maki avec `-tools ls` dans un dossier de données fictives et demande « Utilise `ls` sur `.` ». Le chemin est relatif au dossier de lancement.

La liste contient uniquement les noms et types d’entrées immédiates, y compris les noms masqués et exclus par `.agentignore`. Les liens sont signalés sans être suivis. Aucun fichier n’est ouvert et aucun sous-répertoire n’est parcouru. Voir un nom dans la liste ne donne pas le droit de lire le fichier : `read` demande un accord ponctuel s’il est exclu par `.agentignore`. Maki examine au plus 501 entrées et renvoie au plus 500 noms triés dans 50 Kio de résultat. Au-delà d’un plafond, il signale la troncature ; un répertoire vide est signalé séparément. Après un tour réussi, `/context` montre le résultat réutilisé sans nouvel accès au disque. `/clear` le retire des prochains envois.

### Autoriser un accès hors périmètre

Depuis le dossier de lancement, `ls` et `find` listent aussi les entrées cachées ou ignorées. Un `read`, `edit` ou `write` sur un fichier exclu par [`.agentignore`](#exclusions-avec-agentignore), une création ou modification de `.agentignore`, ou un `grep` sur un dossier de départ exclu demande un accord ponctuel. Un `grep` dans un dossier admis saute les descendants ignorés sans demander d’accord. Si tu autorises un dossier ignoré, les exclusions sous ce dossier restent actives.

Pour une cible extérieure, indique son chemin absolu sans lien symbolique. Un chemin absolu situé dans le dossier de lancement reste intérieur ; un dossier voisin au préfixe commun reste extérieur. L’accord couvre uniquement cette opération sur la cible désignée, pas ses voisines ni un appel suivant. Un `grep` extérieur applique les exclusions à partir du dossier approuvé, y compris les `.agentignore` de son sous-arbre. Pour une lecture extérieure, l’accord porte sur ce fichier et peut autoriser sa lecture même s’il serait ignoré. `find` et `grep` rendent les chemins extérieurs en absolu.

Un panneau remplace la zone de saisie sous la conversation. Il montre l’outil, les arguments, le motif de l’exception, les données transmissibles et le destinataire. Pour `edit` et `write`, l’aperçu montre la modification demandée avant toute vérification du contenu sur disque.

Aucune action n’est présélectionnée. Choisis avec `↑` ou `↓`, puis confirme avec `Entrée`. Les raccourcis directs restent disponibles : `Ctrl+Y` autorise uniquement cet appel, et `Échap` refuse et arrête le tour. Si les détails ne tiennent pas à l’écran, agrandis la fenêtre pour pouvoir autoriser l’appel. Un redimensionnement efface la sélection.

Dans un lot, un refus arrête les appels suivants et aucun résultat de ce lot n’est envoyé. Les appels antérieurs ne sont pas annulés.

La même règle s’applique à tous les fournisseurs. Chaque accord vaut pour ce seul appel et n’est jamais réutilisé pour la session : un second appel identique déclenche une nouvelle demande. Les résultats déjà transmis restent dans le contexte après un changement de fournisseur ; `/clear` les retire des prochains envois sans annuler un envoi passé. `/permissions` rappelle cette règle localement, sans requête au modèle.

### Mode d’autorisation (`Normal` et `YOLO`)

Par défaut, Maki démarre toujours en mode `Normal`. En plein écran, tape `/yolo` pour basculer entre `Normal` et `YOLO` : la même commande active puis désactive le mode, sans argument. `/yolo` suivi d'un argument affiche l'usage sans changer l'état.

**En mode `YOLO`, Maki autorise sans confirmation les commandes du shell et les accès des outils de fichiers hors du dossier de lancement.** Un indicateur `YOLO` reste affiché en permanence dans l’interface, même avec `"no_color":true`, et `/permissions` rappelle le mode actif. Cet état survit à `/clear` et aux changements de fournisseur ou de modèle, mais n’est jamais mémorisé : quitter puis relancer Maki revient au mode `Normal`.

- **Ce que `YOLO` conserve** : les exclusions [`.agentignore`](#exclusions-avec-agentignore) et la création ou modification de `.agentignore` exigent toujours ton accord pour les outils de fichiers (`read`, `grep`, `edit`, `write`). Les outils désactivés ou indisponibles, la validation des arguments, les contrôles d’intégrité, l’interruption (`Échap`) et les confirmations propres aux commandes utilisateur (`/compact`, `/autocompact`, `/update`, déconnexion) restent inchangés.
- **Risque du shell** : le shell natif n’applique pas `.agentignore` et n’est pas confiné. En `YOLO`, une commande demandée par le modèle peut modifier des fichiers hors projet, utiliser le réseau et transmettre des données à un fournisseur distant avec tes droits. Utilise `YOLO` uniquement dans un environnement isolé sans secrets : un dossier jetable seul ne confine pas le shell.

### Retrouver des fichiers par nom

Dans un dossier d’essai, lance Maki avec `-tools find` et demande « Utilise `find` dans `src` avec le motif `*.go` ». `path` vaut `.` pour le dossier de lancement ou un chemin relatif pour un sous-dossier. Le motif, limité à 255 octets, porte sur le nom seul et respecte la casse. Il accepte `*`, `?`, les classes comme `[0-9]` et l’échappement par `\`, mais pas `/`. La recherche est déjà récursive : `**` n’a pas de signification particulière.

Dans le dossier de lancement, `find` peut transmettre les chemins trouvés sans confirmation, même à un modèle distant. Pour empêcher de nouveaux parcours, tape `/tools disable find` avant ta question. Comme `ls`, `find` inclut les noms masqués et exclus par `.agentignore`. Il ne suit pas les liens symboliques, ne traverse pas de changement de périphérique et n’ouvre aucun fichier. Seuls les chemins correspondants de fichiers ordinaires sont renvoyés, par exemple `"src/pkg/main.go"`, relativement au dossier de lancement pour cette recherche.

Une recherche couvre au plus 8 niveaux de sous-dossiers depuis le départ et 2 000 entrées examinées, même sans correspondance. Elle renvoie au plus 500 chemins dans 50 Kio. Si un plafond empêche de terminer le parcours ou de renvoyer tous les chemins, le résultat est marqué incomplet. Seul un parcours complet peut conclure à l’absence de correspondance. Après un tour réussi, `/context` montre le résultat réutilisé sans nouveau parcours, même après un changement de fournisseur. `/clear` le retire des prochains envois.

### Rechercher du texte

Dans un dossier de données fictives, crée `exemple.txt` avec `axb` puis `a.b` sur la ligne suivante. Lance Maki avec `-tools grep` ou tape `/tools enable grep` en cours de session, puis demande « Utilise `grep` avec le motif `a.b` dans `.` ». Si le modèle appelle l’outil et termine son tour, `/context` montre `"exemple.txt":2: "a.b"`, sans la première ligne. Le motif est littéral, sensible à la casse, non vide et limité à 255 octets sur une seule ligne. `path` désigne le dossier de lancement (`.`) ou un sous-dossier relatif.

Dans le périmètre automatique, `grep` lit plusieurs fichiers et peut transmettre chaque ligne correspondante sans confirmation, même à un modèle distant. La ligne peut contenir des données sensibles en plus de la chaîne cherchée. Tape `/tools disable grep` pour empêcher de nouveaux parcours. Après un tour réussi, les extraits restent dans `/context` et suivent le prochain envoi, même après un changement de fournisseur, sans rouvrir les fichiers. `/clear` les retire du contexte mais n’annule pas un envoi déjà effectué. La trace du fil montre la demande et son statut, sans recopier les lignes.

`grep` reprend les [exclusions `.agentignore` de `read`](#exclusions-avec-agentignore), sans filtrer par extension, et vérifie que chaque fichier ordinaire non ignoré est entièrement en UTF-8 et sans octet NUL. Il n’ouvre pas un fichier non ordinaire ni ne suit un lien. La recherche couvre au plus 8 niveaux et 2 000 entrées de parcours. Maki lit au plus 1 Mio par fichier et 8 Mio au total, lectures répétées des règles `.agentignore` comprises. Il renvoie au plus 100 lignes dans 32 Kio et omet celles de plus de 4 Kio. Les guillemets délimitent le chemin et le texte ; les caractères de contrôle sont échappés. Si une limite force une omission ou qu’une lecture dans le sous-arbre ne peut pas être vérifiée, le résultat est marqué incomplet, même sans correspondance.

### Exécuter une commande shell

**Maki te demande ton accord avant chaque lancement de `bash` (macOS et Linux, affiché `$`) ou `powershell` (Windows, affiché `PS>`).** Tape `/permissions` pour consulter les règles sans contacter le fournisseur.

- **Réponse automatique** : pour `pwd` avec les deux outils ou `Get-Location` avec PowerShell, Maki renvoie le chemin du dossier de lancement sans démarrer de processus ni demander d’accord. Le fil indique `automatic (no shell started)`. Le résultat contient le chemin seul, sans tableau PowerShell. Le nom, la casse et les espaces doivent correspondre exactement.
- **Accord ponctuel** : toute autre commande valide, y compris `pwd -P`, `pwd; echo suite` ou `git status`, attend ton accord. Le panneau affiche la commande entière entre guillemets, le délai, le dossier de lancement, le motif et le destinataire. Les caractères de contrôle sont échappés : `\n` représente un saut de ligne. Maki exécute la commande originale, sans la réécrire.

`Allow once` est sélectionné par défaut : `Entrée` confirme, ou utilise `Ctrl+Y`. Si les détails ne tiennent pas à l’écran, agrandis la fenêtre pour pouvoir confirmer. `Échap` refuse et arrête le tour sans exécuter la commande ni transmettre de résultat pour cet appel. Une commande identique redemande ton accord, même dans le même tour.

Une commande approuvée s’exécute **avec tes droits, sans confinement**. Le modèle reçoit sa sortie, même à distance. Le shell hérite de l’environnement et peut accéder au réseau, lire ou modifier des fichiers ignorés ou extérieurs au projet. Ni `.agentignore` ni la désactivation des outils de fichiers ne l’en empêchent. Tape `/tools disable bash` (ou `/tools disable powershell` sous Windows) pour empêcher de nouvelles exécutions. Les résultats déjà transmis restent dans `/context` après un changement de fournisseur ; `/clear` les retire des prochains envois sans annuler un envoi passé ni annuler les effets locaux de la commande.

Chaque commande approuvée démarre un nouveau shell non interactif dans le dossier de lancement (`/bin/bash`, puis `bash`, `/bin/sh` ou `sh` par ordre de préférence sur Unix ; `pwsh.exe` sinon `powershell.exe` avec sortie UTF-8 sur Windows). Un `cd` n’affecte pas les appels suivants. Le modèle fournit `command` et un délai facultatif `timeout` (1 à 600 s, 120 s par défaut). La sortie combinée (`stdout` et `stderr`) est tronquée en mémoire aux dernières 2 000 lignes ou 50 Kio ; le fil affiche `… $` ou `… PS>` dès le début, même sans sortie, puis `✓` en cas de succès ou `×` en cas d’échec. La progression reste locale, sans interprétation des séquences du terminal ni doublon dans le contexte.

À l’annulation (`Échap`), à l’échéance du délai ou à la fin du shell, Maki arrête le groupe de processus sur Unix ou le *Job Object* associé à PowerShell sur Windows. Sur Unix, un enfant qui quitte le groupe et ferme ses sorties peut échapper à cet arrêt. Si Maki ne peut pas confirmer l’arrêt du groupe, il le signale et interrompt le tour. Il ne rejoue pas la commande et n’annule pas ses effets. Si aucun shell compatible n’est trouvé, l’outil reste indisponible et n’apparaît pas dans `/context`.

### Lire les compteurs

Exemple en bas à droite de l’écran : `↑ 12.0k  ↓ 2.0k  ◈ 10.0k  Cache 83.3%  Context ≈14.0k 42.7%`.

Avec Copilot, le total d’entrée de Chat Completions inclut déjà le cache. Pour Messages, Maki additionne les tokens d’entrée hors cache, ceux écrits dans le cache et ceux relus. Seuls ces derniers comptent comme réutilisés.

En plein écran, `/stats` donne les valeurs entières de la dernière inférence dans la section d’utilisation du contexte et de la session, ainsi que celles de chaque inférence dans les bilans de tour. En mode texte interactif, `/context` conserve les mesures du dernier tour réussi. Les compteurs en bas de l’écran et l’occupation estimée ne portent que sur la dernière inférence :

- **Cache** : sur 12 000 tokens en entrée (`↑`), le fournisseur en a réutilisé 10 000 (`◈`), soit 83,3 %. Les 2 000 autres sont hors cache.
- **Contexte** : les 12 000 tokens en entrée et les 2 000 générés (`↓`) occupent environ 14 000 tokens, soit 42,7 % d’une fenêtre de 32 768. Il resterait 18 768 tokens avant la prochaine question. Un `!` signale un dépassement estimé.

Maki ne cumule ni les inférences ni les tours pour l’occupation et ne soustrait pas le cache. Le prochain envoi peut être tokenisé différemment. Le reste estimé ne garantit pas la longueur de la prochaine réponse.

`◈ 0` signifie que le fournisseur déclare zéro token réutilisé. `—` indique une mesure absente ou un taux impossible à calculer. Sans fenêtre connue, Maki affiche l’occupation disponible sans taux de remplissage ni reste chiffré.

Après chaque réponse interactive réussie, Maki lit la fenêtre du modèle chargé dans [`GET /api/ps`](https://docs.ollama.com/api/ps) pour Ollama (`context_length`) ou [`GET /v1/models`](https://github.com/jundot/omlx/blob/main/omlx/server.py) pour oMLX (`max_model_len`). Cette lecture ne relance pas le modèle. Si elle échoue ou dépasse 500 ms, la réponse reste acquise. Pour [OpenAI avec ChatGPT](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference), Maki laisse la fenêtre inconnue sans appel supplémentaire. Pour Ollama Cloud, la fenêtre reste inconnue sans appel à `/api/ps` ni autre requête. Pour OpenCode, Maki utilise `limit.context` du modèle vérifié et les compteurs standard de Responses, sans utiliser les compteurs de facturation OpenCode. Pour llama.cpp, la fenêtre reste également inconnue : Maki ne la déduit pas de `meta.n_ctx_train` et n’interroge pas `/props` après un tour pour la fenêtre.

Maki ne sauvegarde pas la conversation sur disque. Le compactage doit pouvoir envoyer le contexte entier au modèle : si la requête est déjà trop longue, inspecte le contexte puis utilise `/clear`. La [réutilisation d’un préfixe par OpenAI](https://developers.openai.com/api/docs/guides/prompt-caching) n’est pas garantie et ne libère pas de place dans la fenêtre de contexte.

### Lire les mesures des tours

En plein écran, `/stats` ouvre une vue locale qui ne déclenche aucune requête et ne modifie ni le préfixe ni les compteurs. Elle commence par l’utilisation du contexte et de la session :

- **Occupation courante** : fondée sur la dernière inférence du dernier tour réussi, avec la fenêtre du modèle, le pourcentage, et le reste ou le dépassement estimé. `—` signale une mesure absente ou indisponible, par exemple après un compactage ou un changement de modèle en attendant un tour mesuré.
- **Pic d’occupation** : maximum observé depuis le dernier `/clear` ; il conserve sa valeur après un compactage ou un tour plus court.
- **Dernière inférence** : entrée, sortie, lecture et écriture du cache, entrée hors cache et taux de cache. Une mesure absente reste `—`, jamais zéro. `CacheWrite` absent, par exemple sur Chat Completions, s’affiche `—` ; pour Messages, le taux de cache reste `—` si le total d’entrée peut omettre un compteur non reçu.
- **Cumul de session** : additionne les inférences connues de la session, compactages, tentatives échouées et relances compris, avec le même cycle de vie que `/cost`. Il reste distinct du cumul de tour et survit à `/clear` et aux changements de modèle ou de fournisseur ; les compteurs manquants sont signalés séparément.
- **Octets du prompt structuré** : taille de `agent.Prompt` avant toute sérialisation propre à un protocole, par section : `instructions` en octets UTF-8 (instruction de Maki et consignes `AGENTS.md` actives), `tools` en encodage JSON canonique des définitions proposées (`0` si aucun outil), et `messages` en somme des octets UTF-8 des champs textuels du prochain envoi (`Content`, `Call.Name`, `Call.Arguments` et `Output`). Ces octets ne sont pas convertis en tokens par section et ne sont pas les octets réellement encodés sur le fil.

La vue montre aussi la grille du préfixe et du cache, puis le dernier essai et le dernier tour réussi séparément. Le dernier essai conserve aussi une tentative refusée, interrompue ou en erreur ; le dernier tour réussi reste celui qui a rejoint le contexte. Les compactages manuels ou automatiques ne remplacent pas ces deux bilans. `/clear` efface les deux bilans, l’occupation courante et le pic d’occupation, sans effacer les traces déjà affichées, les cumuls de session de `/stats` et `/cost`, ni l’historique de la grille, qui ouvre une nouvelle chaîne.

Pour chaque tour, les étapes apparaissent dans l’ordre :

- Chaque inférence indique sa durée de l’envoi à la fin confirmée, le délai avant le premier texte non blanc, le débit moyen observé en tokens/s, puis les compteurs d’entrée, de sortie, de cache et hors cache du WI-015. `—` signale une mesure absente ; une inférence incomplète affiche `incomplete`, une durée ou un débit `—`. Un compteur de sortie déclaré à zéro sur une inférence confirmée de durée positive affiche `0.0 tokens/s`. Le débit moyen inclut le réseau et l’attente initiale : il ne mesure pas la vitesse de décodage du modèle seul.
- Un outil demandé indique la règle appliquée (`automatic`, `approved once`, `YOLO`, `refused` ou `not evaluated`), l’attente d’accord éventuelle (`— (not applicable)` sans demande d’accord), la durée d’exécution locale (`failed locally` en cas d’erreur locale, `none` sans exécution) et la transmission du résultat.
- Un résultat transmis est indiqué en octets UTF-8 hors enveloppe du protocole avec `confirmed`. Un résultat vide confirmé affiche `0 bytes, empty`, une livraison incertaine affiche `delivery unconfirmed`, et une absence d’envoi `not sent`. La mention `truncated` signale une sortie bornée par un outil.
- `Stop` indique le motif d’arrêt : `final answer`, `approval refused`, `local error`, `provider error`, `provider error after execution` ou `interrupted`. Une modification déjà exécutée reste indiquée comme telle.

Le cumul `Turn total` additionne les tokens connus du tour ; le cache est affiché comme un sous-ensemble de l’entrée et n’est jamais ajouté une seconde fois. Les compteurs manquants sont signalés séparément. `Context after last inference` donne l’occupation fondée sur la dernière inférence du bilan, pas le cumul du tour. Les titres des deux bilans sont colorés et séparés par un filet, et les champs d’un outil sont alignés sous une barre `│` comme dans `/context` ; sans couleur, cette barre et les libellés conservent la structure. Aucun chemin, argument, commande ni contenu d’outil n’est recopié dans `/stats`. Le mode texte ne propose pas `/stats` ; `/context` y garde son affichage avec les mesures.

#### Lire la grille du préfixe et du cache

La section `Prefix and cache (encoded JSON on the wire)` observe les requêtes réellement encodées, sans autotest ni requête supplémentaire. Chaque colonne représente une requête envoyée et chaque ligne un segment du préfixe : paramètres de requête qui influencent le cache (`reasoning`, `think`, `reasoning_effort`, `store`, `max_tokens` selon la route), instructions ou message système, définitions d’outils lorsque la route les accepte, puis chaque message ou bloc dans l’ordre. Une cellule affiche les quatre premiers caractères hexadécimaux de l’empreinte SHA-256 complète et la taille en octets JSON réellement encodés sur le fil. Ces tailles sont distinctes des octets du prompt structuré affichés plus haut. `—` signale un segment absent de cette requête ; une route qui ne prend pas en charge un segment, comme les outils sur la route Chat Completions texte ou le raisonnement sur Messages et oMLX, ne fabrique pas de fausse ligne.

Une ligne de message ajoutée en fin de chaîne reste neutre. Modifier une empreinte sur une ligne existante, ou faire apparaître ou disparaître un paramètre, des instructions, des outils ou un segment déjà présent, crée une divergence. Une divergence qui touche les paramètres, les instructions, les outils ou un message non final invalide tout le préfixe (`full prefix invalidation`). Une divergence limitée au dernier message est une invalidation de fin de chaîne (`end-of-chain invalidation`). L’en-tête de colonne et la cellule divergente portent `!`, et la liste `Divergences` rappelle la première ligne divergente avec son rang et sa position dans la chaîne. En couleur, l’empreinte d’une cellule sans divergence est verte et celle d’une cellule marquée `!` est rouge ; `—` reste gris. Ces marques restent lisibles avec `"no_color":true` ; la couleur n’est jamais le seul signal. En largeur réduite, seules les dernières colonnes qui tiennent sont affichées, mais la liste des divergences est conservée.

Les colonnes sont regroupées par chaîne de contexte. Une nouvelle chaîne commence au changement de fournisseur, de modèle ou de route protocolaire effective, sur `/clear`, et après un compactage qui remplace le contexte par son résumé. Une ligne `Restart:` indique la raison sans faux rouge. La requête de compactage elle-même reste dans la chaîne précédente : elle conserve le préfixe, y compris l’effort de raisonnement actif validé pour le modèle, et ajoute son instruction en fin de messages. Un changement de sélection d’outils ou d’effort de raisonnement reste dans la chaîne et apparaît comme divergence sur la ligne concernée. L’historique de métadonnées est conservé uniquement en mémoire, borné aux 32 dernières requêtes encodées ; aucun contenu, chemin, argument, commande, corps HTTP ni message d’erreur n’est gardé, et un nouveau lancement repart sans historique.

Sous la grille, `Provider cache counters (per inference)` affiche pour chaque requête les compteurs déclarés par le fournisseur : entrée, lecture et écriture du cache, et taux de cache. Une mesure absente reste `—`, par exemple `CacheWrite` sur Chat Completions, et le taux reste `—` lorsque le total d’entrée de Messages ne permet pas un calcul fiable. Ces compteurs sont des déclarations du fournisseur, distinctes des empreintes locales : comparer les empreintes ne prouve ni une réutilisation ni une invalidation du cache côté serveur.

#### Comparer une réponse directe et un tour avec outils

Les deux tests suivants utilisent une horloge simulée et un fournisseur en mémoire, sans serveur ni clé. Le premier ne contient qu’une inférence ; le second enchaîne `find`, `read` et une réponse finale sur des données synthétiques.

```sh
go test ./internal/ui -run '^TestStatsTimingDirectAnswerWithControlledClock$' -v
go test ./internal/ui -run '^TestStatsToolTurnFindThenRead$' -v
```

Dans le premier, `/stats` affiche `Inference 1`, `duration 2000 ms`, `first text 300 ms`, `throughput 40.0 tokens/s`, `Input: 1200`, `Output: 80`, `Turn total · Inferences: 1 · Input: 1200 (cache 600) · Output: 80` et `Context after last inference: 1280 tokens`.

Dans le second, il affiche trois inférences, `find` puis `read` avec `Rule: automatic` et `Approval wait: — (not applicable)`, des résultats confirmés de 18 et 24 octets, puis `Turn total · Inferences: 3 · Input: 1000 (cache 300) · Output: 87` et `Context after last inference: 680 tokens`. Les arguments, chemins et contenus synthétiques restent absents de `/stats` et apparaissent seulement dans le fil ou `/context`.

### Lire le coût estimé

En plein écran, `≈$0.05` en haut à gauche estime en dollars le total depuis le lancement de Maki. Le montant s’actualise entre les inférences, y compris avant une relance après outil. Seul le bandeau arrondit au centime supérieur : un cumul de `$0.043` s’affiche `≈$0.05`. Si le montant ne tient pas à côté du modèle, il est masqué et `/cost` reste disponible avec le détail précis.

`Local` indique une session constituée uniquement d’inférences locales confirmées. `—` signifie qu’il n’y a pas encore d’estimation. Dans `/cost` uniquement, `*` signale un sous-total partiel, un équivalent API pour un abonnement, ou les deux. La vue indique lesquelles de ces raisons s’appliquent, sans contacter de service ni afficher la conversation. Utilise `Échap` pour revenir et `Page précédente` ou `Page suivante` pour faire défiler le détail.

Le relevé ventile les inférences par fournisseur et modèle : entrée hors cache, lecture et écriture du cache et sortie. L’économie compare la même entrée sans cache aux montants ventilés, surcoût d’écriture compris. Si une mesure ou un tarif manque, ou si une condition tarifaire ne peut pas être résolue, Maki ne chiffre que les catégories connues. Une requête interrompue peut donc compter alors qu’elle ne figure pas dans `/context`.

Le cumul comprend les relances après outil et les compactages. L’exécution locale d’un outil ne compte pas comme inférence. Un compactage manuel constitue son propre tour ; un compactage automatique est rattaché au tour qui le déclenche. `/clear` et les changements de modèle ou de fournisseur conservent le cumul. Rien n’est écrit sur disque et un nouveau lancement repart de zéro. Pour Ollama Cloud, Maki n’affiche pas de tarif et ne consulte ni le solde ni l’usage du compte ; vérifie-les chez Ollama.

OpenCode à l’usage fournit ses tarifs dans le catalogue déjà consulté par Maki. Pour les abonnements, Maki utilise un équivalent API identifiable dans un [instantané embarqué de models.dev](DEVELOPPEMENT.md#actualiser-les-tarifs-de-référence), sans le télécharger à l’exécution. Ce tarif standard peut être périmé et ne dit rien du débit réel ni des quotas du forfait. Pour la facture ou l’imputation d’une requête, consulte le fournisseur.

### Mesurer le volume des outils

```sh
go test ./internal/ui -run '^TestToolContextVolume$' -v
```

Le test compare la sélection par défaut au catalogue complet sur la même route Responses simulée, avec la même question et deux sorties fictives de `bash`. Il mesure en octets JSON la valeur de `instructions`, le tableau `tools` et la somme des deux valeurs `output` à la relance. Chaque sortie garde son avertissement même si tu désactives le shell. Ces tailles ne mesurent ni les tokens facturés ni la réutilisation du cache.

### Comparer le préfixe lors d’une lecture

Sur macOS ou Linux, depuis la racine du dépôt, lance ce test. Il utilise un fichier temporaire de trois lignes fictives et un transport Ollama simulé, sans serveur ni clé. Avec `-debug 2>traces.log`, les traces HTTP contiennent les extraits et sorties d’outils transmis au modèle : utilise uniquement des données fictives.

```sh
go test ./internal/ui -run '^TestReadLoopSuccess$' -v
```

1. Dans les deux requêtes affichées, vérifie que `model`, `instructions` et `tools` sont identiques. Les premiers éléments de `input` sont inchangés. La relance ajoute `function_call`, puis `function_call_output` avec la seule ligne demandée, `extrait autorisé`.
2. Ouvre `/stats` après le premier tour : la simulation indique respectivement 0 token de cache lu et une mesure absente (`—`) pour la relance, avec une occupation courante de 22 tokens (20 en entrée et 2 en sortie à la relance). Après une réponse sans outil, le dernier tour réussi n’affiche plus qu’une inférence et l’occupation courante devient `—`.
3. Pour observer les compteurs d’un fournisseur réel, suis la [lecture d’essai](#observer-une-lecture) sans `-debug`. Garde le même modèle et utilise uniquement des données fictives. Un préfixe préservé dans la requête ne prouve pas sa réutilisation par le serveur. Seuls ses compteurs la déclarent ; zéro ou `—` sont des résultats valables.

## Mode texte et scripts

Si l’entrée ou la sortie est redirigée, si le terminal est incompatible avec le plein écran ou si les traces `-debug` partagent le terminal, Maki passe en mode texte. **`-model` est alors obligatoire**, même avec un choix mémorisé. Maki affiche `Me:`, lit une question par ligne et affiche `Agent:` puis la réponse.

Exemple avec PowerShell :

```powershell
"Combien font 2 + 2 ?", "Combien font 3 + 3 ?" | go run ./cmd/maki -model qwen3:4b
```

Avec une entrée redirigée, chaque question est indépendante et part sans instruction de Maki ni consigne `AGENTS.md`. `/context`, `/clear`, `/tools`, `/compact` et `/autocompact` ne sont pas interprétés comme des commandes locales. Avec une saisie au clavier, rediriger la sortie ou les traces conserve le contexte. `/provider` et `/model` nécessitent le plein écran. `/quit` termine la lecture dans les deux modes.

En mode texte, les traces sont en cyan et les réponses en vert. Maki n’ajoute pas de couleurs aux sorties redirigées ni lorsque `"no_color":true` figure dans `~/.maki/settings.json`. Les variables d’environnement `NO_COLOR` et `CLICOLOR` ne sont pas lues. En plein écran, sans couleur, une gouttière `▌` marque les questions, qui restent plus en retrait que les réponses.

## Traces HTTP

**Utilise des données non sensibles.** Les traces contiennent tes questions et les réponses, même partielles. En session interactive, chaque `input` peut reprendre toute la conversation, même avec un modèle local.

```sh
go run ./cmd/maki -model qwen3:4b -debug
```

`-debug` affiche sur `stderr` la méthode, l’URL, le JSON envoyé et le statut HTTP. Pour Responses, tu vois ensuite le type de chaque événement SSE et les fragments `response.output_text.delta` dès leur réception. Un statut HTTP 200 ne suffit pas : Maki attend `response.completed` pour confirmer la fin du texte. Pour Copilot, Chat Completions exige une fin `stop` suivie de `[DONE]` ; Messages exige `end_turn` ou `stop_sequence` puis `message_stop`. Une coupure, même après affichage de texte, laisse le contexte inchangé. Les en-têtes, le contenu des catalogues, les échanges OAuth et les erreurs brutes du serveur ne sont pas affichés.

Si les traces et les réponses partagent le terminal, Maki désactive l’animation et affiche la réponse en un bloc après validation du flux. Pour garder le plein écran et le rendu progressif, redirige uniquement `stderr`. Par exemple, `go run ./cmd/maki -model qwen3:4b -debug 2>traces.log` écrit les traces et les erreurs dans un fichier.
