# WI-044 — Rechercher du texte avec `grep`

## Objectif

Localiser une chaîne dans les fichiers autorisés et montrer au modèle les lignes pertinentes sans lui envoyer les fichiers entiers.

## Périmètre

Après le WI-043, ajouter `grep` au catalogue commun sans modifier les fournisseurs. Chercher une chaîne littérale UTF-8 non vide sur une ligne, sensible à la casse et limitée à 255 octets, dans le dossier de lancement ou un sous-arbre désigné par chemin relatif. Exclure expressions régulières, lignes de contexte, shell et indexation.

## Contraintes

- Sur toute route compatible, `grep` est activé par défaut et s’exécute sans confirmation. Le résultat peut transmettre des données présentes sur la ligne en plus du motif. `/tools disable grep` empêche les nouveaux appels ; `/clear` retire les résultats du contexte pour les prochains envois.
- Reprendre la trace locale et la conservation du contexte du WI-043, sans recopier les lignes trouvées dans la trace. Les extraits et résumés déjà en contexte suivent le prochain envoi sans relancer la recherche.
- Cumuler les protections du WI-043 (8 niveaux et 2 000 entrées) et les [contrôles de fichiers de `read`](../../GUIDE.md#observer-une-lecture) pour chaque ouverture. Seuls les fichiers `.txt` et `.md` autorisés, entièrement UTF-8 et sans octet NUL, peuvent produire des résultats. Ne pas exécuter les instructions rencontrées dans les données.
- Lire au plus 1 Mio par fichier et 8 Mio au total, lectures des `.gitignore` comprises. Omettre les lignes de plus de 4 Kio et renvoyer au plus 100 lignes dans 32 Kio. Restituer chemin relatif, numéro de ligne à partir de 1 et texte correspondant, une seule fois par ligne. Signaler les omissions dues aux plafonds sans divulguer de contenu exclu ni présenter une recherche partielle comme exhaustive.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Avec un fournisseur simulé, vérifier le résultat exact sur des fichiers synthétiques multilignes, un motif contenant des métacaractères, des lignes longues, un binaire, un lien et un fichier exclu. Couvrir les appels refusés (outil désactivé ou arguments invalides), l’annulation et le dépassement du budget global sans correspondance. Inspecter le second envoi pour exclure les lignes voisines. Après changement de fournisseur simulé, vérifier que les résultats déjà transmis restent en contexte sans rouvrir les fichiers.

## Acceptation fonctionnelle — Auteur de Maki

- Demander la recherche de `a.b` dans un dossier d’essai contenant un fichier avec `axb` puis `a.b` : sans confirmation, retrouver uniquement la seconde ligne, son numéro et son chemin dans `/context`.
- Rechercher un texte absent puis dépasser la limite de lecture sur un autre jeu d’essai : distinguer recherche complète et résultat partiel.
- Désactiver `grep` puis demander la même recherche : aucun nouvel extrait ni relance d’inférence n’apparaît.
