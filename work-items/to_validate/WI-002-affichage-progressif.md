# WI-002 : Afficher l’attente puis la réponse au fil de l’eau

## Objectif

Après l’envoi d’une question, montrer que Maki attend le modèle puis afficher le texte dès qu’il arrive.

## Périmètre

- Dans un terminal interactif, afficher un maki japonais en coupe devant `Working…`. Faire tourner un arc autour du centre fixe `◉` sur trois colonnes : `◜◉ `, ` ◉◝`, ` ◉◞`, `◟◉ `. Utiliser la palette saumon, blanc et vert si les couleurs sont actives. Respecter `NO_COLOR`.
- Garder l’indicateur jusqu’au premier fragment de texte non vide. Les événements de démarrage ne doivent pas l’effacer.
- Avec OpenAI, afficher chaque fragment dans l’ordre, en conservant les espaces et les retours à la ligne. Afficher `Maki :` une seule fois et ne pas répéter la réponse à la fin.
- Avec Ollama et oMLX, conserver la réponse en un seul bloc après l’attente. Le streaming de ces fournisseurs et l’adoption d’une bibliothèque TUI sont hors périmètre.

## Contraintes

- Proposition : transmettre un `io.Writer` de `Agent.Ask` à `Provider.Chat`. Le terminal gère le rendu, le fournisseur décode et écrit le texte. Aucune nouvelle dépendance.
- Arrêter l’animation et libérer ses ressources en cas de réponse, erreur ou annulation. Ne pas animer une sortie redirigée ou un terminal incompatible.
- Si le flux OpenAI s’arrête sans `response.completed`, signaler l’échec sur une ligne distincte et indiquer si le texte affiché est partiel. Propager les erreurs d’écriture.
- Si `-debug` et la réponse partagent le terminal, conserver les traces en direct sans animation, puis afficher la réponse complète une seule fois. Si les traces sont redirigées, conserver le rendu progressif. Ne pas exposer les données OAuth.

## Validation technique : agent

- Exécuter `go test ./...` et `gopls`. Simuler un flux suspendu après un premier fragment et vérifier que celui-ci est déjà écrit avant la reprise.
- Tester la fin normale, les espaces entre fragments, les erreurs avant et après le premier texte, l’annulation, les sorties redirigées et le repli en mode debug. Vérifier les deux fournisseurs locaux sans serveur réel.

## Acceptation fonctionnelle : auteur de Maki

- Demander une réponse longue à OpenAI : l’arc tourne sans décaler le maki ni `Working…`. La ligne d’attente disparaît au premier texte et la réponse progresse sans répétition.
- Poser une question à un fournisseur local : l’indicateur laisse place à une réponse unique.
- Activer `-debug` dans le même terminal : les traces ne coupent pas la réponse. Rediriger `stderr` : le texte progresse à nouveau dans le terminal.
