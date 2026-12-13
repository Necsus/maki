# WI-004 : Première interface TUI de Maki

## Objectif

Écrire, corriger et envoyer une question multiligne, puis suivre ou interrompre la réponse sans quitter le terminal. Donner à Maki une identité visuelle propre tout en conservant le défilement natif et la possibilité de relire les échanges après la sortie.

## Périmètre

- Afficher la TUI en ligne dans un terminal interactif compatible, sans passer en plein écran. Encadrer la zone de saisie de deux traits fins. Afficher le fournisseur et le modèle en dessous.
- Utiliser `❯` pour la saisie et les questions envoyées. Signer chaque réponse d’un seul `◉` saumon, sans `Toi :` ni `Maki :`. Garder le texte principal dans la couleur du terminal, le vert pour l’animation, le gris pour les informations secondaires et le rouge pour les erreurs. Respecter `NO_COLOR`.
- Proposer les flèches pour déplacer le curseur, `Ctrl+J` pour insérer une ligne et `Entrée` pour envoyer. Ignorer une saisie vide. Adapter l’éditeur et la barre d’état à la largeur disponible sans perdre le brouillon.
- Pendant l’attente, animer l’arc du maki autour du `◉` fixe devant `Working…`. Au premier fragment non vide, remplacer l’attente par la réponse progressive. Afficher `Échap : interrompre` pendant toute la génération.
- `Échap` annule uniquement la requête active. Conserver le texte déjà affiché, signaler l’interruption et rendre la main à l’éditeur. `/quit` à l’invite ou `Ctrl+C` quitte Maki et restaure le terminal.
- Documenter les raccourcis et les modes d’affichage dans le README. Hors périmètre : mémoire conversationnelle, Markdown, informations Git, version, outils et système de plugins.

## Contraintes

- Choix proposé, soumis à accord explicite avant ajout : Bubble Tea pour la boucle événementielle, Bubbles pour l’éditeur et Lip Gloss pour les styles. Vérifier la compatibilité des versions et de leurs dépendances avec Go 1.24.0, macOS, Linux et Windows. Ne pas relever la version minimale de Go.
- Garder le rendu dans `internal/ui`. La boucle TUI est seule à écrire sur le terminal. Réutiliser le contrat `Agent.Ask` avec `io.Writer` : les fragments alimentent la boucle sans bloquer le clavier. Ne pas introduire de types TUI dans l’agent ou les fournisseurs.
- Une seule génération à la fois. Préserver l’ordre, les espaces et les retours à la ligne, y compris pour une réponse plus haute que la fenêtre. Une erreur après du texte doit signaler une réponse partielle. Aucun fragment tardif ne doit apparaître dans le tour suivant. Chaque requête reste indépendante.
- Conserver le mode texte actuel si l’entrée ou la sortie est redirigée, si le terminal est incompatible ou si `-debug` partage le terminal avec la réponse. Dans ce dernier cas, préserver les traces en direct puis la réponse en bloc. Rediriger uniquement `stderr` ne désactive pas la TUI.

## Validation technique : agent

- Suivre les [vérifications du README](../../README.md#tests) et contrôler les diagnostics `gopls`. Utiliser des événements clavier et des fournisseurs simulés, sans serveur, compte ni clé réels.
- Vérifier l’édition multiligne, le redimensionnement, le choix du mode d’affichage et `NO_COLOR`. Simuler un flux suspendu avant puis après le premier fragment : l’interface reste réactive et l’attente disparaît au premier texte seulement.
- Couvrir les erreurs avant et après le premier texte, l’annulation, la sortie pendant une génération et un nouveau tour après interruption. Vérifier l’arrêt de l’animation et de la requête, sans écriture concurrente ni duplication du texte.

## Acceptation fonctionnelle : auteur de Maki

- Dans un terminal interactif, saisir deux lignes avec `Ctrl+J`, corriger la première avec les flèches et redimensionner la fenêtre. Le brouillon reste intact, `❯`, le fournisseur et le modèle restent lisibles. `Entrée` envoie une seule question.
- Demander une réponse plus longue que la fenêtre. Le maki animé laisse place à un seul `◉` saumon suivi du texte progressif. Après `/quit`, les échanges restent accessibles dans le défilement du terminal.
- Appuyer sur `Échap` pendant l’attente, puis lors d’un autre essai en pleine réponse. L’interruption est visible, le texte déjà reçu reste lisible et une nouvelle question fonctionne sans fragment du tour précédent.
- Relancer avec `NO_COLOR`, puis quitter avec `Ctrl+C` pendant une génération. Les symboles restent lisibles sans couleur et le shell retrouve son curseur et sa saisie normale.
- Comparer `-debug` dans le même terminal, `stderr` seul redirigé et `stdout` redirigé. Observer respectivement les traces puis la réponse en bloc, la TUI progressive et une sortie texte sans séquences de contrôle de la TUI.
