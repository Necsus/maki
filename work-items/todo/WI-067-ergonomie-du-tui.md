# WI-067 — Sélectionner du texte et rappeler ses messages dans le TUI

## Objectif

Copier un passage de la conversation sans perdre le défilement à la molette, puis retrouver et modifier une question déjà envoyée sans la retaper.

## Périmètre

Interface plein écran de Maki. Sélection du texte visible dans la conversation et dans `/context`, rappel des messages de l’utilisateur pendant la session. Exclure le mode texte, les scripts, les commandes locales de l’historique de saisie et toute persistance sur disque.

## Contraintes

- Sélectionner par clic-glisser sans touche supplémentaire. Rendre la sélection visible et permettre sa copie avec `Cmd+C` sur macOS. Conserver la molette, le pavé tactile et les touches de défilement. `Ctrl+C` reste la commande de sortie.
- Maki capture actuellement la souris pour le défilement. Vérifier d’abord dans iTerm2, seul puis sous Herdr, si la sélection et la copie peuvent coexister avec cette capture. Si un autre geste, une copie automatique ou une nouvelle dépendance s’avère nécessaire, demander un arbitrage avant de poursuivre.
- Dans l’éditeur, `↑` rappelle le dernier message envoyé, puis les précédents. `↓` revient vers les plus récents, puis restaure le brouillon initial, même vide. Dans un texte multiligne, les flèches déplacent d’abord le curseur jusqu’à la première ou la dernière ligne affichée. Les menus gardent la priorité.
- Le rappel ne déclenche aucun envoi. Modifier le texte rappelé ne change pas l’original. Seule `Entrée` soumet le nouveau message.
- Garder l’historique de saisie en mémoire, indépendamment du contexte du modèle. Un message envoyé reste accessible après une interruption ou `/clear`. Ne jamais y intégrer les réponses ni les résultats d’outils.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler les événements du TUI pour vérifier le défilement, la navigation aux bornes de l’historique, la restauration du brouillon, les lignes repliées et la priorité des menus. Avec un fournisseur simulé, vérifier que le rappel ne modifie ni les requêtes ni le contexte avant envoi. Distinguer ces tests de la vérification réelle du presse-papiers dans le terminal.

## Acceptation fonctionnelle — Auteur de Maki

- Dans iTerm2, puis sous Herdr, sélectionner sans touche supplémentaire un passage sur deux lignes, le copier avec `Cmd+C` et le coller dans un éditeur : seul le texte choisi apparaît. Répéter dans `/context`.
- Faire défiler une réponse longue à la molette ou au pavé tactile avant et après la sélection : la conversation défile dans les deux sens sans changer de mode.
- Envoyer deux questions distinctes, puis saisir un brouillon sans l’envoyer. Appuyer deux fois sur `↑`, puis deux fois sur `↓` : retrouver successivement la seconde question, la première, la seconde et le brouillon intact, sans nouvelle réponse.
- Rappeler une question, la modifier et appuyer sur `Entrée` : seule la version modifiée est envoyée à ce tour. L’original reste accessible dans l’historique.
- Dans un brouillon multiligne, déplacer le curseur entre les lignes avec `↑` et `↓`. Dans le menu `/`, vérifier que les mêmes touches changent la commande sélectionnée sans rappeler de message.
- Après `/clear`, rappeler la dernière question avec `↑` sans l’envoyer : elle revient dans l’éditeur. Effacer le brouillon et ouvrir `/context` : les échanges effacés n’ont pas été réintroduits.
