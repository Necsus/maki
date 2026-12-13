# WI-003 : recette de l’inférence progressive

Depuis la racine du dépôt, utiliser un terminal interactif et des serveurs locaux déjà démarrés. Remplacer les noms de modèles si nécessaire. Les essais OpenAI consomment du forfait. Les traces montrent les questions et le texte généré : utiliser des données non sensibles.

Exemple de question : « Décris les quatre saisons en vingt lignes numérotées. »

- [ ] Lancer `go run ./cmd/maki -model qwen3:4b` avec Ollama, puis `go run ./cmd/maki -provider omlx -model gemma-4-26b-a4b-it-4bit` avec oMLX. Dans les deux cas, demander une réponse longue : le premier texte remplace le spinner, la suite progresse après un seul `Maki :`, sans répétition finale.
- [ ] Lancer `go run ./cmd/maki -provider openai -model gpt-6-luna` avec une session valide. La session est réutilisée et la réponse progresse comme en local.
- [ ] Reprendre chaque commande avec `-debug` dans le même terminal. Vérifier `POST /v1/responses`, `"stream": true`, les événements `response.output_text.delta` puis `response.completed`. Les traces ne contiennent ni en-têtes ni secrets. La réponse apparaît ensuite en un seul bloc, sans animation.
