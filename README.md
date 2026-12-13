# Maki

Maki est un programme Go pour discuter avec un modèle local (Ollama ou oMLX) ou distant (OpenAI avec un forfait ChatGPT éligible).

Le [cadrage du projet](CADRAGE.md) présente les objectifs d’apprentissage en ingénierie des agents et en Go.

## Démarrage

Maki fonctionne sous Windows, Linux et macOS avec Go 1.24+. Pour Ollama et oMLX, démarre le serveur local avant Maki.

### Ollama (par défaut)

Sans `-provider`, Maki utilise `-provider ollama`. Si nécessaire, lance `ollama serve` dans un terminal séparé.

Depuis le dépôt, liste les modèles installés puis lance Maki avec le nom de celui que tu veux utiliser :

```powershell
ollama list
go run ./cmd/maki -model qwen3:4b
```

Remplace `qwen3:4b` par un modèle installé, ou installe cet exemple avec `ollama pull qwen3:4b`.

### oMLX (Mac Apple Silicon)

Remplace `NOM_DU_MODELE` par l’identifiant exact (`data[].id`) annoncé par ton serveur oMLX dans `http://127.0.0.1:8000/v1/models`.

```sh
go run ./cmd/maki -provider omlx -model NOM_DU_MODELE -debug
```

Si ton serveur exige une clé, Maki lit `OMLX_API_KEY` dans l’environnement du processus et l’envoie uniquement à oMLX. Sans cette variable, Maki n’envoie pas d’en-tête d’autorisation.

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

Maki envoie ta question à OpenAI avec `store: false`. Les fragments de texte s’affichent dès leur réception. Si le flux échoue après le premier fragment, Maki signale que la réponse affichée est partielle.

La session est renouvelée automatiquement. Le fichier `maki/openai.enc` du répertoire de configuration utilisateur est chiffré avec une clé conservée dans le trousseau système. Un trousseau accessible est requis. Pour un autre compte, ajoute `-account travail` à chaque commande, y compris à la déconnexion. Sans `-account`, le profil s’appelle `default`.

```sh
go run ./cmd/maki -provider openai -logout
```

La déconnexion retire les jetons du profil et conserve son enregistrement. Si Maki ne peut pas confirmer la révocation distante, déconnecte l’application dans les réglages ChatGPT.

### Conversation

Avant d’afficher `Toi :`, Maki vérifie le modèle auprès du fournisseur choisi (délai de 5 secondes hors connexion OAuth). Si le modèle est absent ou si la vérification échoue, Maki affiche une erreur et quitte sans télécharger de modèle ni changer de fournisseur.

À l’invite `Toi :`, saisis un message et appuie sur Entrée. Chaque question est indépendante : Maki transmet uniquement le message courant au fournisseur. Tape `/quit` pour quitter.

Pendant l’attente, un arc tourne autour du maki `◉` devant `Working…`. Au premier texte, l’indicateur laisse place à `Maki :`. OpenAI affiche le texte progressivement, Ollama et oMLX répondent en un bloc. L’animation est désactivée si la sortie est redirigée ou le terminal incompatible.

## Voir les échanges HTTP

```powershell
go run ./cmd/maki -model qwen3:4b -debug
```

`-debug` affiche sur `stderr` la méthode, l’URL, le JSON envoyé et le statut HTTP, sans les en-têtes. Pour Ollama et oMLX, il affiche aussi le JSON reçu pour `/api/chat` et les réponses réussies d’oMLX.

Avec OpenAI, tu vois le JSON de `POST /responses`, puis le type de chaque événement SSE et les fragments `response.output_text.delta` dès leur réception. Seul `response.completed` valide la réponse finale. Le catalogue, les échanges OAuth et les corps d’erreur bruts d’OpenAI ne sont pas affichés.

Si les traces et les réponses partagent le terminal, Maki désactive l’animation et affiche la réponse en un bloc après validation du flux. Pour garder le rendu progressif, omets `-debug` ou redirige `stderr`. Par exemple, `-debug 2>traces.log` écrit les traces et les erreurs dans un fichier.

**Attention :** les traces contiennent tes questions et les réponses, même partielles. Ne les partage pas si elles contiennent des données sensibles.

Dans un terminal compatible ANSI, le texte du debug apparaît en cyan et les réponses de Maki en vert. Maki n’ajoute pas de codes couleur aux sorties redirigées ni lorsque `NO_COLOR` est défini.

## Organisation du code

- [`cmd/maki`](cmd/maki) lit les arguments et assemble le fournisseur, le moteur et le terminal.
- [`internal/agent`](internal/agent) transmet chaque question au modèle sélectionné. Il définit l’interface `Provider` dont il a besoin, sans dépendre de HTTP ni du terminal.
- [`internal/provider`](internal/provider) traduit ces appels pour Ollama, oMLX et [OpenAI](internal/provider/openai).
- [`internal/ui`](internal/ui) gère la saisie, `/quit`, l’affichage et les couleurs du terminal.

## Tests

Après une modification des dépendances, synchroniser `go.mod` et `go.sum` avec `go mod tidy`.

`go test ./...` vérifie l’indépendance des requêtes avec un fournisseur simulé et les protocoles HTTP avec des réponses simulées, sans terminal interactif, serveur local ni clé réelle.

Licence : [MIT](LICENSE).
