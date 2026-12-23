# WI-073 — Lire les appels d’outils et suivre l’activité dans le TUI

## Objectif

Distinguer ce que Maki a exécuté localement de ce qui reste en cours. Garder une trace lisible de chaque appel dans le fil et remplacer `◉ Cooking…` par un balayage sur la bordure supérieure de la saisie, visible avec ou sans couleur.

## Périmètre

En plein écran, reprendre la trace existante du WI-071, les demandes non exécutées et l’indicateur d’activité. Mettre à jour les [raccourcis](../../GUIDE.md#raccourcis) et l’[exemple de lecture](../../GUIDE.md#observer-une-lecture). Ne changer ni le mode texte, ni la boucle d’outils, ni les permissions. Les mesures détaillées relèvent du WI-050.

### Proposition de rendu à valider

Une ligne par appel quand la largeur le permet. Exemples indépendants :

```text
✓ read  docs/fictif.txt      · départ 2 · limite 1 ligne
× read  ../hors-racine.txt   · départ 1 · limite 200 lignes
  └─ Chemin hors du dossier autorisé
– read  docs/fictif.txt
– read  docs/autre.txt
  └─ Demandes multiples
```

La plage décrit la demande effective, pas le nombre de lignes lues. Réserver la ligne indentée au motif et aux précisions utiles en cas de problème. Ne pas encadrer chaque appel.

[Claude Code](https://code.claude.com/docs/en/interactive-mode) et [Pi](https://docs.pi.dev/latest/keybindings) donnent accès au détail avec `Ctrl+O`. Pour Maki, privilégier un résumé qui garde tous les arguments effectifs visibles sans raccourci. Réexaminer le dépliage si les prochains outils rendent le fil difficile à parcourir.

## Contraintes

- Afficher la trace à réception du statut local, avant la réponse finale. Conserver l’ordre du fil. Une relance échouée ou interrompue ne change pas un succès local en échec. Ne pas déduire un état « en cours » de la seule demande du modèle.
- Colorer uniquement le symbole et le nom de l’outil selon le statut local : `✓` vert pour un succès, `×` rouge pour un échec, `–` gris pour une demande non exécutée. Ne pas ajouter de libellé de statut. Avec `NO_COLOR`, garder les trois symboles distincts sans coloration.
- Pour une demande non exécutée, conserver les noms, arguments reçus, motifs et avertissements disponibles, sans inventer de valeurs par défaut. Neutraliser les caractères de contrôle. Sur écran étroit, permettre le retour à la ligne sans perdre d’information.
- Ne pas recopier le résultat dans la trace ni envoyer la présentation au modèle. Conserver `/context` et `/clear` inchangés.
- Pendant tout le tour actif, faire glisser un court dégradé orange d’un bord à l’autre de la bordure supérieure de la saisie, en aller-retour. La traînée s’estompe derrière le point lumineux et change de côté au retour. En couleur, garder les caractères `━` et ne changer que leur couleur. Avec `NO_COLOR`, faire suivre le même trajet à une courte encoche d’espaces sans code de couleur. Dans les deux cas, conserver les dimensions de la bordure, la bordure inférieure et la position de la saisie.
- Supprimer le logo, `Cooking…` et l’aide `Esc for interrupt` (y compris sa forme courte `Esc`), sans texte de remplacement. Garder le nom du modèle à sa place et conserver l’interruption par `Échap`.
- Adapter le trajet au redimensionnement sans déplacer le curseur ni le fil. Si la bordure ne tient pas, privilégier la saisie. Après succès, erreur ou interruption, arrêter l’animation et rétablir le trait uniforme de repos.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Avec un fournisseur simulé, couvrir les arguments explicites et par défaut, l’échec local, la demande non exécutée et l’échec après lecture réussie. Pour chaque statut, vérifier le symbole, la couleur limitée au symbole et au nom, puis le même rendu sans couleur avec `NO_COLOR`. Vérifier l’absence de libellé de statut, l’ordre du fil, l’absence d’extrait dans la trace et l’absence de présentation dans les envois.

Simuler les pas d’animation, les deux rebonds, un redimensionnement et une fin de tour suivie d’un événement tardif. En couleur, vérifier que le trait supérieur garde ses caractères une fois les codes de couleur retirés. Avec `NO_COLOR`, vérifier que seule l’encoche se déplace sur le trait supérieur, sans codes de couleur. Vérifier la stabilité de la saisie et de la bordure basse, l’absence du logo et des deux formes de l’aide, et l’arrêt des rafraîchissements en fin de tour.

## Acceptation fonctionnelle — Auteur de Maki

- Suivre l’[essai sur données fictives](../../GUIDE.md#observer-une-lecture). Si le modèle appelle `read` avec le chemin seul, observer `✓ read` en vert avant la réponse, suivi du chemin, du départ à 1 et de la limite de 200 lignes, sans libellé de statut ni extrait.
- Demander la lecture de `../hors-racine.txt` depuis le dossier d’essai. Si la lecture est tentée, observer `× read` en rouge et le motif sur la ligne suivante.
- Demander deux lectures dans la même réponse du modèle. Si le modèle émet les deux appels ensemble, observer deux lignes `– read` en gris et le motif lié aux appels multiples. Une réponse sans les appels attendus ne valide pas ce scénario.
- Pendant une réponse lente, observer le dégradé orange glisser en aller-retour sur le seul trait supérieur, sans variation d’épaisseur ni déplacement de la saisie. Le nom du modèle reste en place, sans logo, `Cooking…` ni aide `Esc`. Réduire la largeur puis laisser finir : le trajet s’adapte et le trait retrouve sa couleur de repos.
- Refaire l’essai avec `NO_COLOR` : une courte encoche se déplace en aller-retour sur le seul trait supérieur, sans couleur ni déplacement de la saisie. Appuyer sur `Échap` : la génération s’interrompt malgré l’absence d’aide et le trait redevient continu.
