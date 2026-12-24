# WI-091 — Copier le texte sans les décorations ni les replis du TUI

- [ ] Dans `/context`, réduire la largeur pour que la première phrase des instructions s’affiche sur plusieurs lignes. Sélectionner la phrase entière : les barres `│` restent hors surbrillance. Coller dans un éditeur : la phrase tient sur une seule ligne, avec les espaces d’origine.
- [ ] Dans la conversation, sélectionner une partie d’un message contenant un mot assez long pour être coupé à l’écran. Refaire la sélection en sens inverse dans un panneau plus large : les deux collages sont identiques, sans marge ni coupure dans le mot.
- [ ] Sélectionner un extrait de code avec des lignes indentées, une ligne vide et une ligne commençant par `│`. Le coller depuis la conversation puis depuis `/context` : les deux copies conservent les retours à la ligne, l’indentation et la barre du contenu.
- [ ] Dans un panneau Herdr, copier un mot puis faire glisser la souris uniquement sur la marge de `/context` après disparition de `Copied`. Aucune nouvelle confirmation n’apparaît et le collage restitue toujours le mot précédent.
