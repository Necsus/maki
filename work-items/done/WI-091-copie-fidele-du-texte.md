# WI-091 — Copier le texte sans les décorations ni les replis du TUI

## Objectif

Pouvoir coller une phrase ou un extrait de code tel qu’il a été écrit, quelle que soit la largeur du panneau. Aujourd’hui, dans `/context`, une phrase affichée sur deux lignes peut se retrouver dans le presse-papiers avec un saut de ligne et la barre `│` de la seconde ligne.

## Périmètre

Sélection à la souris et copie automatique sur macOS dans la conversation et `/context`, en plein écran. S’appuyer sur la sélection du WI-067. Ne pas modifier le rendu hors sélection, le contexte du modèle, le mode texte ni les scripts.

## Contraintes

- Conserver la correspondance entre les cellules affichées et le contenu du passage. Exclure de la surbrillance et de la copie les barres, marges et espaces de remplissage ajoutés par Maki. Ne pas supprimer un caractère d’après sa seule apparence : `│` et les espaces peuvent faire partie du texte.
- Au collage, restituer les séparateurs d’origine aux endroits où le TUI a replié le texte. Ne pas insérer d’espace dans un mot coupé. Conserver les sauts de ligne explicites, les lignes vides et l’indentation du code.
- Limiter la copie au contenu sélectionné et visible. Ne pas réintroduire de séquences de contrôle, de texte masqué ou tronqué, ni de contenu d’un panneau voisin. Un geste limité aux décorations ne doit ni remplacer le presse-papiers ni afficher `Copied`.
- Préserver le clic-glisser sans modificateur dans les deux sens, le défilement, la stabilité de la sélection pendant une réponse en cours et la confirmation `Copied` après une copie réussie.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler la souris et la copie dans les deux vues. Pour un même passage sélectionné à plusieurs largeurs, comparer le texte copié au contenu attendu et vérifier les limites de la surbrillance. Couvrir un repli entre deux mots et au milieu d’un mot, un saut explicite, une ligne vide, une indentation, une barre `│` littérale et un caractère large. Vérifier aussi une sélection partielle après défilement et un geste limité à la marge. Distinguer ces tests de la vérification du presse-papiers réel.

## Acceptation fonctionnelle — Auteur de Maki

- Dans `/context`, réduire la largeur pour que la première phrase des instructions s’affiche sur plusieurs lignes. Sélectionner la phrase entière : les barres `│` restent hors surbrillance. Coller dans un éditeur : la phrase tient sur une seule ligne, avec les espaces d’origine.
- Dans la conversation, sélectionner une partie d’un message contenant un mot assez long pour être coupé à l’écran. Refaire la sélection en sens inverse dans un panneau plus large : les deux collages sont identiques, sans marge ni coupure dans le mot.
- Sélectionner un extrait de code avec des lignes indentées, une ligne vide et une ligne commençant par `│`. Le coller depuis la conversation puis depuis `/context` : les deux copies conservent les retours à la ligne, l’indentation et la barre du contenu.
- Dans un panneau Herdr, copier un mot puis faire glisser la souris uniquement sur la marge de `/context` après disparition de `Copied`. Aucune nouvelle confirmation n’apparaît et le collage restitue toujours le mot précédent.
