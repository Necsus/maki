# WI-002 : recette de l’affichage progressif

Dans un terminal interactif, utiliser des questions sans données sensibles. Les essais OpenAI consomment du forfait. Pour le test local, utiliser un serveur déjà démarré.

- [ ] Lancer `go run ./cmd/maki -provider openai -model gpt-6-luna` et demander une réponse longue. L’arc tourne sans déplacer `◉` ni `Working…`. Au premier texte, le spinner disparaît et la réponse progresse avec un seul préfixe `Maki :`, sans répétition finale.
- [ ] Lancer `go run ./cmd/maki -provider omlx -model gemma-4-26b-a4b-it-4bit` ou utiliser un modèle Ollama installé. Poser une question : le spinner laisse place à une réponse en un bloc.
- [ ] Reprendre la commande OpenAI avec `-debug` : les traces défilent sans animation et la réponse apparaît en un bloc après `response.completed`. Sous zsh, reprendre avec `-debug 2>/dev/null` : l’animation et le texte progressif reviennent. Cette redirection masque aussi les erreurs.
