# WI-005 : Conversation plein écran et saisie fixe en bas

## Objectif

Relire une réponse pendant qu’elle se construit sans perdre sa position de lecture. Garder l’éditeur et la barre d’état visibles en bas du terminal dès le lancement de Maki.

## Périmètre

- Utiliser le plein écran de Bubble Tea et le composant `viewport` de Bubbles. Seule la conversation défile, à la molette, au pavé tactile ou avec `Page précédente` et `Page suivante`. Les flèches restent réservées à l’éditeur.
- Suivre automatiquement les nouveaux fragments tant que la conversation est en bas. Dès que l’utilisateur remonte, conserver le passage lu malgré l’arrivée de texte. Reprendre le suivi dès le retour en bas.
- Ancrer la barre d’état et le séparateur inférieur en bas de la fenêtre. Garder l’éditeur visible pendant la génération. Conserver le fournisseur, le modèle et l’indication `Échap : interrompre` pendant l’attente et la réponse.
- Commencer avec une ligne de saisie, sans `❯`. Agrandir l’éditeur vers le haut selon les lignes affichées, y compris les retours automatiques. Au-delà de 30 % de la hauteur du terminal, faire défiler le texte dans l’éditeur en gardant le curseur visible. Réduire la zone après effacement et revenir à une ligne après envoi.
- `Entrée` envoie, `Ctrl+J` insère une ligne sans envoyer. Pour `Maj+Espace`, documenter dans le README comment faire transmettre `Ctrl+J` par iTerm2. Si le terminal ne distingue pas la combinaison d’un espace ordinaire, conserver l’espace. Ne pas modifier la configuration d’iTerm2 ou de Herdr.
- Afficher les questions envoyées sans préfixe, sur un fond pleine largeur avec marges intérieures. Utiliser une seule couleur de thème pour ce fond et les deux traits encadrant l’éditeur (`#353B47` sur fond sombre). Garder le fond naturel du terminal pour l’éditeur et les réponses, et un seul `◉` saumon par réponse.

## Contraintes

- Le plein écran remplace le rendu en ligne du WI-004 pour la TUI uniquement. À la sortie, restaurer le terminal précédent sans réimprimer les échanges. Documenter cette différence et les commandes de défilement.
- Conserver les échanges en mémoire uniquement pour l’affichage de la session. Ne pas les enregistrer ni les renvoyer au modèle. Limiter les changements à l’interface et à sa documentation, sans nouvelle dépendance.
- Préserver le spinner, le texte progressif, les interruptions, les erreurs partielles et le mode texte du WI-004 pour les redirections, les terminaux incompatibles et le debug partagé.
- Au redimensionnement, recalculer la répartition des lignes sans perdre le brouillon ni le texte reçu. Conserver au moins une ligne de saisie. Préserver la lisibilité sur fond clair et avec `NO_COLOR` : les marges et le symbole `◉` distinguent les interlocuteurs même sans couleur.

## Validation technique : agent

- Suivre les [vérifications du README](../../README.md#tests) et contrôler les diagnostics `gopls`. Simuler le clavier, la molette, les changements de taille et les fragments du fournisseur, sans serveur ni compte réel.
- Vérifier les positions de l’éditeur et de la barre d’état avec une conversation vide puis plus haute que la fenêtre. Pendant un flux suspendu, remonter, injecter de nouveaux fragments puis revenir en bas : contrôler la stabilité du passage lu puis la reprise du suivi, sans perte ni duplication.
- Tester la croissance et la réduction de l’éditeur, les lignes longues, le plafond de 30 %, le défilement interne, les espaces ordinaires et `Ctrl+J`. Vérifier que la mise en forme ne modifie pas la question envoyée et que le tour précédent reste absent de la requête suivante.
- Vérifier le rendu sans couleur, l’annulation, la sortie pendant une génération et le maintien du mode texte. Les simulations ne prouvent pas la transmission des touches par iTerm2 et Herdr.

## Acceptation fonctionnelle : auteur de Maki

- Lancer Maki dans un terminal interactif. La conversation occupe l’espace disponible dès le démarrage. Une seule ligne de saisie sans `❯` apparaît entre deux traits, juste au-dessus du fournisseur et du modèle.
- Saisir une question longue avec des espaces et des retours à la ligne. Vérifier `Ctrl+J`, puis `Maj+Espace` avec le raccourci iTerm2 configuré, directement et dans Herdr. Aucun de ces retours n’envoie la question. L’éditeur grandit vers le haut, défile au-delà du plafond et rétrécit après effacement.
- Envoyer avec `Entrée`. L’éditeur revient à une ligne. Le fond de la question reprend la couleur des deux traits. La réponse apparaît progressivement sur le fond du terminal avec un seul `◉`. Avec `NO_COLOR`, les deux interlocuteurs restent distincts.
- Pendant une réponse longue, remonter au pavé tactile ou à la molette, puis au clavier. Le passage lu reste stable, l’éditeur et la barre d’état ne bougent pas. Revenir en bas : les nouveaux fragments sont à nouveau suivis automatiquement.
- Redimensionner la fenêtre avec un brouillon, puis envoyer et interrompre la génération avec `Échap`. Le brouillon a été préservé et le texte partiel reste consultable. Quitter avec `/quit` : le shell précédent est restauré sans réimpression de la session.
