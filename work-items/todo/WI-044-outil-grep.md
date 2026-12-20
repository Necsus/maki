# WI-044 — Rechercher du texte avec `grep`

## Objectif

Localiser une chaîne dans les fichiers autorisés et montrer au modèle les lignes pertinentes sans lui envoyer les fichiers entiers.

## Périmètre

Après le WI-043, ajouter `grep` au catalogue natif. Commencer par une chaîne littérale non vide sur une ligne, dans un répertoire relatif et ses descendants. Faire valider avant réalisation les règles de casse, de détection du texte et les limites de lecture et de sortie. Exclure expressions régulières, lignes de contexte, shell et indexation.

## Contraintes

- Avant tout parcours, préciser la chaîne, le sous-arbre, les limites et le destinataire. Demander l’accord pour lire plusieurs fichiers et transmettre les lignes trouvées, y compris les autres données présentes sur ces lignes. Une permission de recherche par nom ne suffit pas.
- Cumuler les protections de parcours du WI-043 et de lecture du WI-014 pour chaque ouverture. Exclure les fichiers non ordinaires, sensibles ou binaires. Ne pas exécuter les instructions rencontrées dans les données.
- Borner les octets lus par fichier et au total, la taille des lignes, le nombre de correspondances et la sortie. Restituer chemin relatif, numéro de ligne à partir de 1 et texte correspondant. Signaler les omissions et troncatures sans divulguer de contenu exclu ni présenter une recherche partielle comme exhaustive.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Avec un fournisseur simulé, vérifier le résultat exact sur des fichiers synthétiques multilignes, un motif contenant des métacaractères, des lignes longues, un binaire, un lien et un fichier exclu. Couvrir refus, annulation et dépassement du budget global sans correspondance. Inspecter le second envoi pour exclure les lignes voisines.

## Acceptation fonctionnelle — Auteur de Maki

- Autoriser la recherche de `a.b` dans un fichier d’essai contenant `axb` puis `a.b` : retrouver uniquement la seconde ligne, son numéro et son chemin dans `/context`.
- Rechercher un texte absent puis dépasser la limite de lecture sur un autre jeu d’essai : distinguer recherche complète et résultat partiel.
- Refuser la lecture des contenus : aucun extrait ni nouvelle inférence n’apparaît.
