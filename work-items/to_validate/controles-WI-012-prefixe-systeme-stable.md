# Recette du WI-012

Utilise un fournisseur déjà configuré, le même modèle pour les deux premiers envois et uniquement du texte non sensible : `-debug` expose les échanges. Par exemple, avec Ollama et `qwen3:4b` déjà disponibles, lance `go run ./cmd/maki -model qwen3:4b -debug` et saisis les commandes au clavier.

- [ ] Envoie deux questions et attends la fin de chaque réponse. Dans les deux requêtes tracées, `instructions` apparaît une seule fois avec le même texte. Le second `input` reprend la première question sans la modifier, suivie de sa réponse et de la deuxième question.
- [ ] Tape `/clear`, puis `/context`. L’instruction de Maki reste visible et aucun échange n’est listé. Envoie une troisième question : la requête contient toujours la même instruction, et `input` ne contient que cette question.

Cette recette vérifie ce que Maki envoie, pas la réutilisation du cache par le fournisseur.
