# Développer Maki

[Cadrage du projet](CADRAGE.md) · [Lancement depuis les sources](README.md#lancer-depuis-les-sources) · [Tests](README.md#tests) · [Publication d’une version](RELEASE.md)

## Organisation du code

| Répertoire | Rôle |
| --- | --- |
| [`cmd/maki`](cmd/maki) | Lit les arguments et assemble le fournisseur, le moteur et le terminal. |
| [`internal/agent`](internal/agent) | Prépare le contexte, sélectionne et exécute les outils autorisés, puis conserve les tours réussis et les statuts des écritures déjà traitées. |
| [`internal/provider`](internal/provider) | Vérifie les modèles et adapte les requêtes et les flux des fournisseurs. |
| [`internal/pricing`](internal/pricing) | Décode les tarifs et embarque les équivalents API pour `/cost`. |
| [`internal/ui`](internal/ui) | Gère le mode texte et l’interface plein écran avec Bubble Tea, Bubbles et Lip Gloss. |
| [`internal/version`](internal/version) | Identifie le binaire et compare les versions stables. |
| [`internal/update`](internal/update) | Vérifie les releases, installe une version signée et restaure le binaire précédent. |

## Ajouter un fournisseur

Implémente [`provider.Catalog`](internal/provider/provider.go), qui étend [`agent.Provider`](internal/agent/agent.go) avec `ListModels`. Raccorde le fournisseur dans `provider.New`, puis complète les [arguments](cmd/maki/main.go) et les [choix du menu](internal/ui/selection.go). Le fournisseur gère la connexion, choisit la route et traduit ses erreurs. Il ne valide pas les arguments et n’exécute aucun outil.

`CheckModel` vérifie le modèle et renvoie en un seul appel la disponibilité des outils sur sa route et, si elle est connue, la fenêtre statique. Un modèle choisi dans un catalogue est vérifié au premier envoi, pas lors de `/tools` ou `/context`. Une capacité d’outils inconnue laisse la conversation utilisable sans outils. Si le fournisseur connaît seulement la fenêtre du modèle chargé, il peut l’interroger via `ContextWindow` après un tour réussi.

Pour Responses, réutilise [`responses.NewRequest`](internal/provider/responses/request.go) pour encoder les définitions et les échanges ordonnés et [`responses.ReadStream`](internal/provider/responses/responses.go) pour lire le flux. L’adaptateur distingue un appel confirmé d’un flux incomplet ou d’un fragment de texte qui ressemble à un appel. Propage les erreurs d’écriture et attends la confirmation de fin du protocole avant de signaler le succès. Dans `agent.Usage`, laisse à `nil` les mesures absentes. Chat Completions et Messages suivent le même contrat d’outils dans [`internal/provider/copilot`](internal/provider/copilot) en réutilisant [`responses.EncodeParameters`](internal/provider/responses/request.go).

Avec un transport simulé, vérifie que le premier fragment est écrit avant la livraison du suivant. Si tu modifies les dépendances, synchronise `go.mod` et `go.sum` avec `go mod tidy`.

## Actualiser les tarifs de référence

Depuis la racine du dépôt, lance `python3 scripts/refresh-cost-catalog.py`. Ce script facultatif, sans paquet Python tiers, télécharge une fois le [catalogue public models.dev](https://models.dev/experimental/v2.0/api.json?include=openai-chatgpt&type=chat) et génère [`internal/pricing/catalog.json`](internal/pricing/catalog.json) avec la date UTC. Il ne consulte ni fournisseur d’inférence ni identifiants. Pour rejouer une génération à partir d’une réponse JSON conservée, ajoute `--input CHEMIN --date AAAA-MM-JJ`.

Relis le diff des correspondances et des tarifs, puis exécute les [tests](README.md#tests). Le script retient l’identifiant API exact ou le lien canonique indiqué par models.dev. Pour OpenCode Go, il exige le même identifiant et la même référence canonique sur OpenCode à l’usage. Ne complète pas une correspondance par ressemblance de nom. À l’exécution, l’absence de correspondance laisse le tarif inconnu. OpenCode à l’usage utilise son propre catalogue, pas cet instantané. Le catalogue source est publié sous [licence MIT](internal/pricing/LICENSE.models.dev).

Pour un fournisseur ajouté à Maki, appelle `agent.InferenceDispatched` juste avant la transmission d’une génération au transport. Renvoie aussi les compteurs déjà reçus si le flux échoue. La vue peut alors distinguer une requête sans mesure d’un refus local avant envoi.

## Ajouter un outil natif

1. Déclare un `agent.Tool` avec une `ToolDefinition` (nom unique, description, paramètres) et un traitement `Run`, puis ajoute-le à `NativeTools` dans [`internal/agent/tools.go`](internal/agent/tools.go). Un nouvel outil reste facultatif tant que `selectedByDefault` ne le sélectionne pas. `/context` affiche le contrat sélectionné sans son enveloppe réseau. L’adaptateur encode les mêmes définitions dans le même ordre. Le harnais valide les appels contre les outils proposés à cette inférence. Il exige les paramètres `string` ou `integer` sauf les entiers ayant un `DefaultInt`, et refuse les clés supplémentaires. Il applique les défauts avant `Run`, sans réécrire les arguments de l’appel conservé dans le contexte.
2. Garde les restrictions de plateforme dans `Unavailable`. Dans `Run`, détermine si la cible est dans le périmètre automatique. Pour une exception, appelle `ToolAuthorize` avec la cible et les données transmissibles avant l’accès, et propage tout refus ou annulation. Les validations liées au disque restent dans `Run`. N’ajoute ni chemin de lancement ni décision locale à la définition envoyée au modèle. Le harnais conserve l’identifiant commun à l’appel et au résultat dans l’historique ; sur un envoi sans outils, il les transporte en texte sans les rejouer.
3. Avec un transport simulé, compare les définitions inspectées aux requêtes et vérifie que seul le bon traitement est appelé. [`TestToolCatalogInspectionAndDispatch`](internal/ui/tools_catalog_test.go) ajoute un outil au seul catalogue de test et utilise le même adaptateur Responses pour deux fournisseurs. Aucun fournisseur ne connaît le nom ni les paramètres de l’outil.

Le dossier de lancement fixe la racine automatique des outils de fichiers. [`tool_scope.go`](internal/agent/tool_scope.go) contrôle les chemins absolus extérieurs et chaque exception exige un accord ponctuel en mode `Normal`. En mode `YOLO` (`ToolHooks.Mode = ToolModeYOLO`, activable en session via `/mode`), le harnais lève les confirmations du shell et des chemins hors dossier de lancement tout en conservant les exclusions `.agentignore` des outils de fichiers. `ls` et `find` incluent les noms cachés et ignorés. Seuls les [`.agentignore`](GUIDE.md#exclusions-avec-agentignore) définissent les exclusions automatiques de contenu. Créer ou modifier un `.agentignore` demande un accord ponctuel. Le [moteur de motifs](internal/agent/read_ignore.go) ne consulte pas Git. `grep` réutilise le parcours borné de `find` et les contrôles d’ouverture de `read`. Un accord sur sa cible ne désactive pas les exclusions des descendants.

Après validation des arguments, le [harnais](internal/agent/shell.go) répond directement aux [demandes exactes du dossier de lancement](GUIDE.md#exécuter-une-commande-shell). Pour toute autre commande, il appelle `ToolAuthorize` avant la progression et le lancement. `ShellExecutor.LaunchDir()` fournit le même chemin pour la réponse directe, le panneau d’accord et l’exécution. Le shell approuvé s’exécute avec les droits de l’utilisateur, sans les contrôles des outils de fichiers. L’[exécuteur natif](internal/agent/shell_native.go) partage le délai, l’arrêt et le [tampon borné](internal/agent/shell_output.go). Sur [macOS/Linux](internal/agent/shell_unix.go), `bash` (`$`) démarre dans un groupe dédié. Sur [Windows](internal/agent/shell_windows.go), `powershell` (`PS>`) démarre suspendu et ne reprend qu’après rattachement à un *Job Object*. Le groupe est arrêté même si le shell termine normalement. Cette supervision ne limite pas les accès aux fichiers ni au réseau.

`ToolExecution` donne au fil les arguments effectifs et le statut local. L’aperçu d’`edit`, de `write` ou du shell y reste local ; seul le résultat borné rejoint l’échange transmis au modèle. Après `edit` ou `write`, la boucle refuse tout nouvel appel pour ce tour, même si les définitions sont conservées dans la requête finale pour encoder l’historique natif. Un changement de destinataire conserve le contexte, résultats et résumés compris.

Pour inspecter la disponibilité à la main, lance Maki avec `-tools NOM` sur un [couple compatible](GUIDE.md#observer-une-lecture). `/tools` doit indiquer l’outil activé et `/context` doit montrer sa définition une seule fois après la vérification du modèle. Après `/tools disable NOM`, la définition doit disparaître sans que les résultats précédents soient effacés.
