# Maki

Maki est un programme Go pour discuter avec un modèle local (Ollama ou oMLX) ou distant (OpenAI avec un forfait ChatGPT éligible).

Le [cadrage du projet](CADRAGE.md) présente les objectifs d’apprentissage en ingénierie des agents et en Go.

## Démarrage

Maki fonctionne sous Windows, Linux et macOS avec Go 1.24+. Pour Ollama et oMLX, démarre le serveur local avant Maki. Il doit prendre en charge `POST /v1/responses` en flux SSE (Server-Sent Events), y compris `response.completed`. Maki ne renvoie pas la question sur une autre route en cas d’échec.

### Ollama (par défaut)

Sans `-provider`, Maki utilise `-provider ollama`. Ollama propose [Responses depuis la version 0.13.3](https://docs.ollama.com/api/openai-compatibility#responses-api). Maki envoie `think: false`. Si nécessaire, lance `ollama serve` dans un terminal séparé.

Depuis le dépôt, liste les modèles installés puis lance Maki avec le nom de celui que tu veux utiliser :

```powershell
ollama list
go run ./cmd/maki -model qwen3:4b
```

Remplace `qwen3:4b` par un modèle installé, ou installe cet exemple avec `ollama pull qwen3:4b`.

### oMLX (Mac Apple Silicon)

Remplace `NOM_DU_MODELE` par l’identifiant exact (`data[].id`) annoncé par ton serveur oMLX dans `http://127.0.0.1:8000/v1/models`.

```sh
go run ./cmd/maki -provider omlx -model NOM_DU_MODELE
```

Maki demande à oMLX de ne pas stocker la réponse (`store: false`). Si ton serveur exige une clé, Maki lit `OMLX_API_KEY` dans l’environnement du processus et l’envoie uniquement à oMLX. Sans cette variable, Maki n’envoie pas d’en-tête d’autorisation.

### OpenAI avec un abonnement ChatGPT

Utilise un compte éligible à [Sign in with ChatGPT](https://developers.openai.com/siwc/token-sharing-open-source). Maki ne demande pas de clé API et ne bascule pas vers la facturation API. Les requêtes utilisent les [limites du forfait et les crédits disponibles](https://chatgpt.com/settings/usage).

Pour découvrir les modèles, lance Maki avec un identifiant volontairement inconnu :

```sh
go run ./cmd/maki -provider openai -model '?'
```

Autorise Maki dans le navigateur. Le retour OAuth écoute temporairement sur `127.0.0.1` (port libre, trois minutes maximum). Après connexion, l’erreur de modèle indique les identifiants accessibles, sans lancer de génération. Relance avec un de ces identifiants :

```sh
go run ./cmd/maki -provider openai -model NOM_DU_MODELE
```

Maki transmet ta question et le [contexte de la session](#contexte-et-cache) à OpenAI avec `store: false`.

La session est renouvelée automatiquement. Le fichier `maki/openai.enc` du répertoire de configuration utilisateur est chiffré avec une clé conservée dans le trousseau système. Un trousseau accessible est requis. Pour un autre compte, ajoute `-account travail` à chaque commande, y compris à la déconnexion. Sans `-account`, le profil s’appelle `default`.

```sh
go run ./cmd/maki -provider openai -logout
```

La déconnexion retire les jetons du profil et conserve son enregistrement. Si Maki ne peut pas confirmer la révocation distante, déconnecte l’application dans les réglages ChatGPT.

### Conversation

Maki vérifie le modèle avant d’ouvrir l’éditeur (délai de 5 secondes hors connexion OAuth). En cas d’échec, il quitte sans télécharger de modèle ni changer de fournisseur.

Dans un terminal interactif compatible, Maki s’ouvre en plein écran. Saisis ta question entre les deux traits. Le fournisseur et le modèle apparaissent en haut à droite de la zone de saisie. En bas à gauche, Maki indique le dossier de lancement (`~` désigne ton dossier personnel). Ce chemin reste local. L’éditeur grandit vers le haut, puis défile dès que le texte dépasse 30 % de la hauteur de la fenêtre.

La conversation suit la réponse en cours. Remonte pour relire un passage sans que les nouveaux fragments déplacent le texte. Reviens en bas pour reprendre le suivi. À la sortie, le terminal précédent réapparaît sans que Maki y réimprime la conversation.

| Touche | Action |
| --- | --- |
| Molette, pavé tactile, `Page précédente` ou `Page suivante` | Faire défiler la conversation |
| Flèches | Déplacer le curseur dans le brouillon |
| `Ctrl+J` | Insérer une nouvelle ligne |
| `Entrée` | Envoyer la question |
| `Échap` | Interrompre la génération et revenir à l’éditeur |
| `Ctrl+C` ou `/quit` à l’invite | Quitter Maki (`Ctrl+C` fonctionne aussi pendant la génération) |

**`Maj+Espace` dans iTerm2 (facultatif).** Dans `Settings > Profiles`, sélectionne ton profil, puis ouvre [Keys > Key Mappings](https://iterm2.com/documentation-preferences-profiles-keys.html). Avec `+`, associe `Maj+Espace` à l’action `Send Hex Code` et saisis `0x0a` (le même octet que `Ctrl+J`). Ce réglage s’applique à tout le profil. Teste-le dans iTerm2, puis dans Herdr. Si Maki reçoit un espace ordinaire, il l’insère : utilise alors `Ctrl+J` pour changer de ligne.

Au-dessus de la saisie, à gauche, l’animation `◉ Cooking…` reste active pendant l’attente et toute la génération. Juste à droite, `Esc for interrupt` (ou `Esc` si la fenêtre est étroite) rappelle comment interrompre la réponse. La réponse apparaît progressivement sans préfixe. L’animation s’arrête à la fin du flux ou en cas d’interruption. Si le flux échoue après le premier fragment, Maki signale que la réponse est partielle.

Si l’entrée ou la sortie est redirigée, si le terminal est incompatible ou si les traces de debug partagent le terminal, Maki conserve le mode texte : `Me :`, une question par ligne, `Agent :` puis la réponse. Tape `/quit` pour quitter.

### Contexte et cache

Avec Ollama, oMLX et OpenAI, quand tu saisis tes questions au clavier, Maki renvoie **tous les échanges réussis de la session**, du plus ancien au plus récent, puis ta question. Si tu interromps une réponse ou si elle échoue, elle peut rester à l’écran, mais ni sa question ni son texte ne rejoignent le prochain envoi.

C’est l’entrée qui détermine si Maki conserve le contexte. Tu peux rediriger la sortie ou les traces `-debug` sans perdre le fil. Si un script fournit les questions sur l’entrée standard, chaque question reste indépendante.

En session interactive, deux commandes agissent localement, sans contacter le fournisseur :

- `/context` montre les messages qui précéderont ta prochaine question et les compteurs entiers de la dernière inférence réussie. En plein écran, fais défiler le détail et reviens avec `Échap`.
- `/clear` remet à zéro le contexte et les indicateurs. Les échanges précédents restent visibles, séparés par la mention `Contexte réinitialisé.`. La commande ne supprime ni les requêtes déjà transmises, ni les traces, ni le cache du fournisseur.

En bas à droite, `↑ 12.4k  ↓ 842  ◈ 10.2k  82.6%` signifie par exemple : 12 400 tokens en entrée, 842 en sortie et 10 240 réutilisés **parmi** les tokens d’entrée. Le pourcentage indique la part réutilisée, pas le remplissage de la fenêtre. `◈ 0` signifie que le fournisseur déclare zéro token réutilisé. `—` indique une mesure absente ou un taux impossible à calculer. Une réponse sans statistiques reste dans le contexte. Sur écran étroit, utilise `/context` pour voir les chiffres.

Maki ne sauvegarde pas la conversation sur disque. Relancer Maki repart de zéro, même avec le même profil. Le volume renvoyé augmente à chaque tour, sans résumé ni suppression automatique. Si le modèle refuse une requête trop longue, tu peux inspecter le contexte puis utiliser `/clear`. La [réutilisation d’un préfixe par OpenAI](https://developers.openai.com/api/docs/guides/prompt-caching) n’est pas garantie et ne libère pas de place dans la fenêtre de contexte.

## Voir les échanges HTTP

```powershell
go run ./cmd/maki -model qwen3:4b -debug
```

`-debug` affiche sur `stderr` la méthode, l’URL, le JSON envoyé et le statut HTTP. Pour `POST /v1/responses`, tu vois ensuite le type de chaque événement SSE et les fragments `response.output_text.delta` dès leur réception. Un statut HTTP 200 ne suffit pas : Maki attend `response.completed` pour confirmer la fin du texte. Les en-têtes, les catalogues, les échanges OAuth et les erreurs brutes du serveur ne sont pas affichés.

Si les traces et les réponses partagent le terminal, Maki désactive l’animation et affiche la réponse en un bloc après validation du flux. Pour garder l’éditeur et le rendu progressif, omets `-debug` ou redirige uniquement `stderr`. Par exemple, `-debug 2>traces.log` écrit les traces et les erreurs dans un fichier.

**Attention :** les traces contiennent tes questions et les réponses, même partielles. En session interactive, chaque `input` peut reprendre toute la conversation, même avec un modèle local. Utilise des données non sensibles, notamment si tu rediriges les traces vers un fichier.

Dans l’interface interactive, les questions apparaissent sur un fond distinct et les réponses sur le fond du terminal. Avec `NO_COLOR`, les questions sont plus en retrait que les réponses. En mode texte, les traces sont en cyan et les réponses en vert. Maki n’ajoute pas de couleurs aux sorties redirigées ni lorsque `NO_COLOR` est défini.

## Organisation du code

- [`cmd/maki`](cmd/maki) lit les arguments et assemble le fournisseur, le moteur et le terminal.
- [`internal/agent`](internal/agent) construit la liste des messages et propose le contexte suivant après un tour réussi. Il définit l’interface `Provider` dont il a besoin, sans dépendre de HTTP ni du terminal.
- [`internal/provider`](internal/provider) traduit ces appels pour Ollama, oMLX et [OpenAI](internal/provider/openai).
- [`internal/ui`](internal/ui) gère le mode texte et l’interface interactive. Bubble Tea orchestre les événements, Bubbles fournit l’éditeur et la zone de défilement de la conversation. Lip Gloss gère la mise en page. Le fournisseur envoie ses fragments à la boucle d’affichage sans écrire directement dans le terminal.

### Ajouter un fournisseur

Implémente `agent.Provider`, raccorde-le dans [`provider.New`](internal/provider/provider.go) et complète l’aide de `-provider` dans [`cmd/maki`](cmd/maki/main.go). Le fournisseur vérifie le modèle, gère son authentification et traduit ses erreurs. S’il utilise Responses, reprends [`responses.NewRequest` et `responses.ReadStream`](internal/provider/responses/responses.go) comme dans [Ollama](internal/provider/ollama.go).

Pour un autre protocole, décode le flux dans `Chat` et écris les fragments dans l’`io.Writer` reçu, sans modifier l’agent ni le terminal. Propage les erreurs d’écriture et ne signale le succès qu’après confirmation de fin par le protocole. Retourne les mesures disponibles dans `agent.Usage`, en laissant à `nil` celles que le fournisseur ne communique pas. Avec un transport simulé, vérifie que le premier fragment est déjà écrit avant de livrer le suivant.

## Tests

Après une modification des dépendances, synchroniser `go.mod` et `go.sum` avec `go mod tidy`.

`go test ./...` vérifie la construction du contexte, les requêtes indépendantes, les statistiques, les protocoles HTTP et la boucle de l’interface avec des fournisseurs et des événements simulés, sans terminal interactif, serveur local ni clé réelle.

Licence : [MIT](LICENSE).
