# WI-089 — Joindre une image au brouillon du TUI comme dans Pi

## Objectif

Permettre à l’utilisateur de coller une capture d’écran ou de déposer une image dans le terminal, puis de vérifier et corriger son brouillon avant l’envoi.

## Périmètre

Après le WI-088, prendre en charge le collage d’une image du presse-papiers avec `Ctrl+V` et le glisser-déposer dans les terminaux compatibles. Appliquer le WI-082 lorsqu’un fichier local doit être ouvert. Ne pas ajouter d’outil au modèle ni imposer l’affichage graphique des images.

## Contraintes

- Consulter le presse-papiers uniquement sur une action explicite. Préserver le collage ordinaire de texte, y compris multiligne. Ni un collage ni un dépôt ne soumet le message, même si les données se terminent par un retour à la ligne.
- Distinguer une image reçue directement d’un chemin fourni par le terminal. Si le dépôt est indiscernable d’un chemin saisi, proposer un geste explicite pour joindre le fichier. Ne pas ouvrir automatiquement un chemin présent dans une question, interpréter une commande ou télécharger une URL.
- Pour un chemin, vérifier les permissions avant de lire le fichier, même pour fabriquer un aperçu. Sur refus, conserver le texte et les autres pièces jointes. Ne pas ajouter le chemin absolu au message à la place de l’image.
- Afficher un repère distinct par image dans le brouillon. Permettre de retirer une pièce sans effacer le texte ni les autres images. Montrer le destinataire et rappeler que les secrets visibles dans une capture ne sont pas détectés par le contrôle textuel.
- Au changement de modèle, réévaluer les pièces jointes avant l’envoi. En cas d’incompatibilité ou d’échec de préparation, conserver le brouillon modifiable sans envoyer le texte seul. Le rappel d’un message avec `↑` (WI-067) ne doit pas joindre une image à l’insu de l’utilisateur.
- Vérifier les gestes disponibles dans Ghostty seul puis sous Herdr. En cas de raccourci intercepté ou de presse-papiers indisponible, expliquer la limite. Faire approuver toute dépendance ou tout geste de remplacement avant de l’imposer.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec presse-papiers, événements du terminal et fournisseur simulés. Couvrir texte, image, chemin avec espaces, refus d’accès, retrait d’une pièce, changement de modèle et erreur de préparation. Vérifier qu’aucune inférence ne part avant soumission et que seules les pièces conservées sont transmises. Distinguer ces tests de la vérification réelle du collage et du dépôt dans chaque terminal.

## Acceptation fonctionnelle — Auteur de Maki

- Dans Ghostty puis sous Herdr, saisir une question et coller une capture synthétique avec `Ctrl+V` : un repère apparaît sans envoi et le texte reste modifiable.
- Déposer une seconde image, retirer la première puis envoyer : le fil et `/context` montrent uniquement l’image conservée avec la question.
- Coller un texte multiligne contenant un chemin : le texte reste dans le brouillon sans ouverture du fichier. Refuser ensuite l’ajout explicite d’une image extérieure : le brouillon reste intact.
- Avec une image jointe, choisir un modèle incompatible et tenter l’envoi : Maki explique le blocage et permet de retirer l’image avant de soumettre le texte.
