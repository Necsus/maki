# Work Items (WI) de Maki

Adaptation locale d’AIWI pour l’auteur de Maki et les agents qui l’assistent. Un WI décrit un résultat à obtenir, pas une liste de tâches à exécuter sans accord.

## Cycle de vie

Seul le dossier du WI indique son statut. Déplacer le fichier sans le dupliquer. Les chemins ci-dessous sont relatifs à `work-items/`.

1. **`todo/` — Préparation et exécution.** Copier le modèle dans `WI-001-titre.md` avec un numéro unique parmi tous les statuts. Après approbation explicite de l’auteur, commencer le travail sans modifier le nom ni le contenu du WI. Si le besoin change, suspendre le travail et demander un arbitrage. L’agent exécute les contrôles techniques, corrige ses régressions et rapporte commandes, résultats et limites. Tant qu’un contrôle échoue ou reste bloqué, le WI reste ici.
2. **`to_validate/` — Recette.** Après validation technique, déplacer le WI ici et créer la liste de contrôles fonctionnels.
3. **`done/` — Clôture.** Une fois tous les contrôles cochés et le WI explicitement accepté par l’auteur, déplacer le WI dans `done/`, puis supprimer le fichier de contrôles fonctionnels.

**Obsolescence.** Signaler tout WI devenu obsolète à l’auteur. Lui seul décide de retirer le WI et ses éventuels fichiers associés, sans créer de statut d’archive.

## Recette fonctionnelle

À côté de `WI-001-titre.md`, créer `controles-WI-001-titre.md`. Prévoir une case par critère d’acceptation, avec une action et un résultat observable :

```markdown
- [ ] Lancer Maki avec un fournisseur inconnu : une erreur apparaît avant l’invite `Toi :`.
```

Seul l’auteur de Maki coche les cases, sans modifier les critères. En cas d’échec, laisser la case décochée et le WI dans `to_validate/`. L’agent revérifie les corrections autorisées sans recréer la liste et signale toute régression à l’auteur.

## Reprise facultative

Pour un travail sur plusieurs sessions, conserver à côté du WI une courte note `reprise-WI-001.md` portant son numéro. Elle peut évoluer sans modifier le WI. Noter uniquement les avancées vérifiées, décisions, blocages et le prochain point à examiner. À la reprise, vérifier ces informations dans le dépôt. La note ne vaut pas autorisation.

Au passage dans `to_validate/`, supprimer la note de reprise. Si elle reste nécessaire à la recette, indiquer pourquoi dans la note et la déplacer avec le WI.

## Modèle de WI à copier

```markdown
# WI-001 — Titre

## Objectif

Résultat attendu et raison du changement.

## Périmètre

Ce qui est inclus, exclu et les prérequis éventuels.

## Contraintes

Comportements à préserver, limites et garde-fous applicables.

## Validation technique — Agent

Contrôles pertinents et résultats attendus. Pour le code Go, suivre les vérifications du README.

## Acceptation fonctionnelle — Auteur de Maki

- Action à effectuer et résultat observable attendu pour chaque critère.
```
