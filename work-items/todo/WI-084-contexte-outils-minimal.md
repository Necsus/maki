# WI-084 — Limiter le contexte initial aux outils de programmation de Pi

## Objectif

Réduire ce que Maki envoie avant le premier appel d’outil et mesurer le gain sans dégrader la compréhension des outils par le modèle.

## Périmètre

Après le WI-049, reprendre la sélection de programmation de Pi : `read`, `bash`, `edit`, `write`. Conserver `ls`, `find` et `grep` comme outils facultatifs. Ajuster les instructions et les descriptions envoyées, sans supprimer de fonction ni ajouter de dépendance de comptage.

## Contraintes

- Distinguer catalogue, sélection et disponibilité réelle. Ne proposer que les outils sélectionnés et compatibles. Si `bash` est indisponible, l’omettre sans changer les permissions ni activer d’autres outils en compensation.
- Préserver les sélections explicites par `-tools` et `/tools`, y compris le démarrage sans outils. Rendre les choix et les motifs d’indisponibilité visibles localement. Mettre à jour l’aide et le guide.
- Dans l’instruction système, retirer les répétitions des schémas et les consignes relatives aux outils absents. Préserver les informations indispensables à un appel correct. Garder les décisions de permission dans le harnais.
- Mesurer séparément l’instruction, les définitions et les résultats. Comparer à route et historique identiques, avant et après. Ne pas confondre octets sérialisés, tokens facturés et réutilisation du cache.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Capturer les requêtes simulées avec la sélection par défaut, sans outils, avec `grep` ajouté et sur une plateforme sans `bash`. Vérifier l’accord entre `/context` et les requêtes, y compris après changement de fournisseur. Comparer le volume de l’instruction et des définitions à catalogue disponible identique. Vérifier les contrats et la validation des arguments sur chaque format de requête.

## Acceptation fonctionnelle — Auteur de Maki

- Sur une route et une plateforme compatibles, ouvrir `/context` : seuls `read`, `bash`, `edit` et `write` sont proposés par défaut.
- Activer puis désactiver `grep` avec `/tools` : sa définition apparaît puis disparaît sans effacer l’historique.
- Démarrer avec `-tools=` : aucune définition ni consigne propre à un outil ne figure dans `/context`.
