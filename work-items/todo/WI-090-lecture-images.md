# WI-090 — Donner accès aux images locales avec `read`

## Objectif

Permettre au modèle d’examiner une image du projet à sa demande avec l’outil `read` existant, sans ajouter un outil spécialisé au contexte.

## Périmètre

Après les WI-082 et WI-088, étendre `read` aux fichiers image locaux compatibles. Réutiliser les contrôles d’accès aux fichiers et la préparation commune des images. Exclure les URL, la génération d’images et la modification des fichiers source.

## Contraintes

- N’annoncer la lecture d’images dans la définition de `read` que si la route accepte les images en résultat d’outil. Conserver le fonctionnement et les paramètres des lectures de texte, même sur une route sans capacité visuelle.
- Appliquer le WI-082 avant toute ouverture, y compris pour identifier le format. Hors périmètre ou pour une image ignorée demandée explicitement, indiquer dans la demande d’accord que le modèle pourra recevoir l’image entière, éventuellement redimensionnée. Ne pas réutiliser un accord portant sur un extrait de texte.
- Identifier le format d’après le contenu autorisé, pas seulement l’extension. Un appel avec le seul chemin doit suffire. Les valeurs par défaut de `start_line` et `line_count` ne doivent pas empêcher la lecture d’une image. Refuser une plage non standard plutôt que de transmettre une image entière à la place d’un extrait demandé.
- Renvoyer l’image comme pièce jointe du résultat lié à l’appel d’origine. En cas de refus, de format invalide ou de route incompatible, expliquer la limite sans exposer de contenu binaire ni tenter une autre voie de lecture. Ne pas relire le fichier lors des prochains envois.
- Pour un lot, préserver l’ordre et l’identité des appels, respecter les plafonds cumulés du WI-088 et ne pas recopier une image dans les traces. Documenter qu’une image admissible peut être transmise sans confirmation et que les secrets visibles dans ses pixels ne sont pas détectés par le WI-087.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec des fichiers synthétiques et des fournisseurs simulés. Vérifier une image sans extension, une extension trompeuse, un fichier corrompu, les plages de lignes, les refus avant ouverture et un lot mêlant texte et images. Inspecter les requêtes et les identifiants d’appel. Modifier le fichier d’essai après le premier tour et vérifier que le contexte conserve la version transmise. Rejouer les tests des lectures textuelles sur les routes sans capacité visuelle.

## Acceptation fonctionnelle — Auteur de Maki

- Sur une route compatible, demander à `read` d’examiner une image synthétique du projet : le fil indique sa lecture et `/context` montre une pièce jointe associée à l’appel, sans nouvel outil.
- Demander une image ignorée puis une image extérieure et refuser les deux accès : aucune pièce jointe n’est transmise ni ajoutée au contexte.
- Sur un modèle uniquement textuel, comparer une lecture de texte et une demande d’image : le texte reste accessible et Maki ne transmet pas les octets de l’image comme texte.
