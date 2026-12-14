# WI-003 : Unifier l’inférence progressive des fournisseurs

## Objectif

Afficher le texte dès sa réception avec Ollama, oMLX et OpenAI. Un nouveau fournisseur doit pouvoir transmettre ses fragments sans modifier l’agent ni le terminal, même si son API n’utilise pas SSE.

## Périmètre

- Conserver `Provider.Chat` et son `io.Writer` comme contrat de Maki. Le fournisseur écrit les fragments dans l’ordre et ne renvoie `nil` qu’après confirmation de fin par son protocole.
- Utiliser `POST /v1/responses` pour les trois fournisseurs. Mutualiser la construction de la requête (`model`, `input`, `stream: true`), la lecture SSE et l’interprétation des événements Responses dans `internal/provider`. Ne pas dupliquer le parseur OpenAI.
- Garder dans chaque fournisseur l’adresse du service, l’authentification, la vérification du modèle, les options propres à son API et ses diagnostics. Préserver `think: false` pour [Ollama](https://docs.ollama.com/api/openai-compatibility) et envoyer `store: false` à OpenAI et oMLX.
- Actualiser le README et l’exemple du cadrage. Documenter les prérequis locaux et où raccorder un fournisseur compatible Responses ou utilisant un autre protocole.

## Contraintes

- Le code commun ne sélectionne pas le fournisseur par son nom. Aucun type HTTP, SSE ou Responses dans l’agent ou le terminal. Pas de nouvelle dépendance, de système de plugins ni de fournisseur supplémentaire.
- Transmettre chaque `response.output_text.delta` non vide sans rogner les espaces ni attendre la fin. Exiger `response.completed` et du texte non blanc. Signaler les flux incomplets, les erreurs et les coupures, même après HTTP 200. Ne jamais renvoyer automatiquement la requête vers une autre API.
- Préserver les limites de taille, l’annulation, la fermeture des réponses HTTP et la propagation des erreurs d’écriture. Conserver le spinner, le signalement des réponses partielles et le comportement de `-debug` du WI-002. Ne tracer ni secrets, ni en-têtes, ni événements bruts.

## Validation technique : agent

- Exécuter `go test ./...` et vérifier avec `gopls`, sans serveur, compte ni clé réels. Pour chaque fournisseur, simuler le transport et vérifier la route, les champs envoyés et l’isolation des identifiants.
- Suspendre chaque flux après un premier fragment : le texte doit déjà être écrit. Vérifier l’ordre, les espaces, la confirmation finale sans répétition et les erreurs avant et après le premier texte.
- Tester les limites, l’annulation, la fermeture du corps et les erreurs d’écriture. Vérifier qu’un fournisseur simulé sans SSE peut livrer plusieurs fragments par le même contrat.

## Acceptation fonctionnelle : auteur de Maki

- Avec Ollama, puis oMLX, demander une réponse longue : le premier texte remplace le spinner, la suite apparaît progressivement après un seul `Maki :`, sans répétition finale.
- Avec OpenAI, refaire l’essai : le rendu reste progressif et la session existante reste utilisable.
- Avec `-debug` sur le même terminal, vérifier pour chaque fournisseur la route `/v1/responses`, `stream: true`, les événements successifs et une seule réponse en bloc après `response.completed`. Les traces ne montrent aucun identifiant secret.
