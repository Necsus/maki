# WI-100 — Basculer YOLO par la commande `/yolo`

## Objectif

Activer et désactiver le mode YOLO en une seule commande locale, sans menu de sélection. Le curseur prépositionné sur le mode courant dans `/mode` impose un déplacement à chaque activation : la bascule directe supprime ce geste répété.

## Périmètre

Remplacer la commande `/mode` par `/yolo` dans l'interface, en plein écran comme en saisie texte interactive, là où `/mode` était reconnue localement. Supprimer le sélecteur de mode (panneau, navigation au clavier, garde-fou de taille) et son état dans le TUI.

Exclus : la sémantique du harnais (`ToolModeYOLO`, levée des confirmations du shell et du périmètre, maintien `.agentignore`), l'indicateur permanent, `/permissions` et les avis après bascule, qui restent inchangés. Aucun flag de lancement. Le [WI-098](WI-098-mode-yolo.md) clôturé n'est pas modifié.

## Contraintes

- La commande exacte `/yolo`, sans argument, bascule : `Normal` vers `YOLO`, `YOLO` vers `Normal`. Maki démarre toujours en `Normal`.
- `/yolo` suivi d'un argument quelconque affiche l'usage (`/yolo`) et ne change pas l'état. `/mode` n'existe plus : sans alias, la saisie suit le chemin ordinaire d'une question.
- Seul l'utilisateur peut basculer, par cette commande locale : ni le modèle, ni un outil, ni le contenu du projet ne changent le mode. Le mode n'est jamais mémorisé.
- Conserver l'avis local après chaque bascule effective, dans les deux sens. Mettre à jour les textes qui renvoient à `/mode` (aide des commandes, `/permissions`, aide CLI, guide, développement).
- Supprimer le code du sélecteur devenu mort plutôt que de le conserver désactivé.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Adapter les tests UI du mode : bascule aller-retour par `/yolo` seul depuis `Normal` puis `YOLO`, zéro sélecteur ouvert, argument rejeté sans changement d'état, avis émis dans les deux sens, indicateur et `/permissions` cohérents. Vérifier qu'aucune référence à `/mode` ne subsiste dans le code, les tests, l'aide CLI et la documentation hors le WI-098 clos, et que le harnais reste inchangé hors interface.

## Acceptation fonctionnelle — Auteur de Maki

- Lancer Maki en mode `Normal`, taper `/yolo` : YOLO s'active sans menu ni confirmation, l'indicateur permanent apparaît. Retaper `/yolo` : retour en `Normal`, indicateur disparu.
- Taper `/yolo yes` : l'usage s'affiche et l'état ne change pas.
- Taper `/mode` : Maki ne l'interprète plus comme une commande locale et l'envoie au fournisseur comme une question ordinaire.
