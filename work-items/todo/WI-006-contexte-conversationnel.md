# WI-006 : Conserver le contexte d’une conversation

## Objectif

Après une réponse sur Riftbound, pouvoir demander « Comment jouer ma première partie ? » sans répéter le nom du jeu. Pouvoir vérifier quels échanges Maki transmet au modèle, notamment après une interruption.

## Périmètre

- Dans une même session interactive, transmettre les tours terminés du plus ancien au plus récent, puis la question courante une seule fois. Un tour comprend un message `user` et la réponse `assistant` complète, avec ses espaces et retours à la ligne, sans éléments de présentation.
- Conserver les tours en mémoire dans `internal/agent`, indépendamment du défilement de la TUI et de la session OAuth. Une nouvelle instance de Maki démarre sans conversation, même avec le même profil ChatGPT.
- Appliquer le même comportement à Ollama, oMLX et OpenAI, y compris en mode texte interactif avec `-debug`. Proposition : conserver l’indépendance des questions lorsque l’entrée standard est redirigée, pour ne pas mélanger les données de scripts existants.
- Actualiser le README et l’expérience du cadrage. Expliquer que les tours conservés sont renvoyés au fournisseur à chaque question, augmentent le volume de texte traité et apparaissent dans les traces de debug.

## Contraintes

- Continuer à afficher les fragments dès leur réception via `io.Writer`. Ajouter la paire question-réponse à l’historique uniquement après succès de `Provider.Chat`, sans annulation ni erreur d’écriture. Pour Responses, `response.completed` reste indispensable.
- Après `Échap`, une coupure ou une erreur, ne conserver aucun des deux messages du tour concerné. Les tours précédents restent intacts. Le texte partiel peut rester visible à l’écran sans être envoyé au tour suivant.
- Proposition initiale : garder les huit derniers tours complets. Au neuvième succès, retirer la paire la plus ancienne. Cette borne simple limite la croissance de l’historique mais ne garantit pas que la requête tienne dans la fenêtre du modèle. En cas de refus, signaler l’erreur sans nouvelle tentative ni suppression de tours validés.
- Ne pas persister les échanges sur disque, utiliser d’identifiant de conversation distant ni modifier l’authentification. Préserver les options actuelles des fournisseurs. Hors périmètre : résumé automatique, comptage des tokens, reprise entre sessions, nouveaux paramètres et nouvelles dépendances.

## Validation technique : agent

- Suivre les [vérifications du README](../../README.md#tests) et contrôler les diagnostics `gopls`, avec des fournisseurs et transports simulés, sans serveur ni compte réel.
- Vérifier les rôles, l’ordre et le contenu exact de `input` pour les trois fournisseurs. Après `Q1 → R1`, le deuxième envoi doit être `[Q1, R1, Q2]`. Suspendre le flux entre deux fragments et vérifier que le premier est déjà affiché.
- Simuler une annulation avant et après le premier fragment, une fin sans confirmation, une erreur du fournisseur et une erreur d’écriture. Si `Q2` échoue, l’envoi suivant doit être `[Q1, R1, Q3]`, même lorsque l’historique est plein.
- Vérifier la limite retenue, l’éviction par paires entières, l’isolation de deux instances et le comportement de l’entrée redirigée. Vérifier que ni les symboles de la TUI ni les diagnostics ne rejoignent `input`.

## Acceptation fonctionnelle : auteur de Maki

- Avec `-debug` et des questions non sensibles, demander une présentation de Riftbound, puis « Comment jouer ma première partie ? ». Dans le deuxième `POST /v1/responses`, vérifier que `input` contient la première question, la réponse complète puis la relance, sans doublon. La trace permet de trancher même si la réponse du modèle varie.
- Dans la TUI avec les traces redirigées séparément, terminer un échange sur Riftbound, puis interrompre avec `Échap` une longue réponse sur un autre sujet. Poser une troisième question. Dans le dernier `input`, vérifier que le premier échange est présent et que la question interrompue et sa réponse partielle sont absentes.
- Quitter et relancer Maki avec le même fournisseur et le même profil. Vérifier avec `-debug` que le premier `input` de la nouvelle session contient uniquement la nouvelle question.
