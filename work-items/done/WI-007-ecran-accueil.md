# WI-007 : Écran d’accueil de Maki

## Objectif

Dès l’ouverture de la TUI, permettre à l’utilisateur de vérifier avec quel modèle il va discuter et de repérer les commandes disponibles. Il peut saisir sa première question sans attendre ni fermer l’accueil.

## Périmètre

Afficher l’accueil en tête de la conversation, après la vérification du modèle. Exemple pour une session OpenAI avec le profil par défaut :

```text
 ███╗   ███╗ █████╗ ██╗  ██╗██╗
 ████╗ ████║██╔══██╗██║ ██╔╝██║
 ██╔████╔██║███████║█████╔╝ ██║
 ██║╚██╔╝██║██╔══██║██╔═██╗ ██║
 ██║ ╚═╝ ██║██║  ██║██║  ██╗██║
 ╚═╝     ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝

 Provider    OpenAI
 Model       gpt-6-luna
 Profile     default

 /context    Inspect conversation context
 /clear      Reset conversation context
 /quit       Exit Maki
```

- Afficher le fournisseur et l’identifiant du modèle actifs. Pour OpenAI, afficher le nom du profil local effectivement utilisé, y compris avec `-account`.
- Avec Ollama ou oMLX, omettre la ligne `Profile` et ne présenter que `/quit`.
- Conserver les modalités de [lancement](../../README.md#démarrage) actuelles. La sélection dans la TUI au démarrage sans arguments et l’affichage d’une version sont hors périmètre.

## Contraintes

- Utiliser le logo ci-dessus en saumon `#FA8072`, les libellés et descriptions en gris `#909090`, les valeurs en vert `#69B578` et les commandes en lavande `#C4A7E7`. Adapter les couleurs aux capacités du terminal et respecter `NO_COLOR`.
- Si le logo ne tient pas, le remplacer par `Maki` sur une ligne plutôt que de le découper. Préserver la zone de saisie et permettre de lire les informations par défilement. Restaurer le logo quand la place le permet.
- Conserver un seul accueil en haut de la conversation, y compris après un redimensionnement, un retour de `/context` ou un `/clear`. Ne pas le fixer à l’écran pendant le défilement.
- L’accueil reste local : aucun appel fournisseur supplémentaire, aucun message ajouté au contexte ni au JSON `input`. Neutraliser les caractères de contrôle des valeurs affichées sans modifier les identifiants utilisés par le fournisseur.
- Ne pas modifier le mode texte, les traces, l’authentification ni le comportement des commandes existantes.

## Validation technique : agent

- Exécuter les [tests du README](../../README.md#tests) et contrôler les diagnostics `gopls` des fichiers Go modifiés. Utiliser des fournisseurs simulés, sans serveur ni compte réel.
- Vérifier le rendu pour les trois fournisseurs, les profils OpenAI par défaut et personnalisé, les identifiants longs ou contenant des caractères de contrôle, avec et sans couleurs.
- Simuler le passage d’une grande fenêtre à une fenêtre étroite ou basse puis le retour à la taille initiale. Vérifier les dimensions, la saisie, le défilement et l’absence de duplication après plusieurs tours, `/context` et `/clear`.
- Vérifier qu’aucune génération ne démarre à l’ouverture, que le premier `input` ne contient que la question et que les sorties du mode texte restent inchangées.

## Acceptation fonctionnelle : auteur de Maki

- Lancer Maki en plein écran avec OpenAI. Comparer le logo, les couleurs, le modèle, le profil et les trois commandes à la maquette. Saisir une question sans valider l’accueil.
- Lancer Maki avec Ollama ou oMLX. Vérifier le fournisseur et le modèle affichés, l’absence de profil et la présence de `/quit` comme seule commande proposée.
- Réduire la fenêtre jusqu’au remplacement du logo par `Maki`, puis l’agrandir. Le logo réapparaît une seule fois et le brouillon reste intact. Relancer avec `NO_COLOR` : l’accueil reste lisible sans couleur.
- Avec OpenAI, terminer un échange, consulter `/context` puis revenir avec `Échap`. Seul l’échange figure dans le contexte. Après `/clear`, remonter la conversation : l’accueil est toujours présent une seule fois, avant le premier échange.
- Lancer Maki avec `-debug` dans le même terminal, sans rediriger les traces. L’invite `Me :` apparaît sans logo ni bloc d’accueil.
