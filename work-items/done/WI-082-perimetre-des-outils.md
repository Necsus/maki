# WI-082 — Appliquer le même périmètre de fichiers à tous les outils

## Objectif

Laisser les outils travailler sans confirmation dans le dossier de lancement de Maki. Bloquer chaque accès extérieur jusqu’à la décision de l’utilisateur. Pour le contenu des fichiers du projet, seuls les `.gitignore` définissent des exclusions automatiques.

## Périmètre

Appliquer la règle à `read`, `edit`, `write`, `grep`, `find` et `ls`. Elle vaut aussi pour `bash` (WI-049), dont le contrôle système relève du WI-083. Couvrir tous les fournisseurs. Ne pas modifier les accès internes de Maki à sa configuration.

## Contraintes

- Fixer la racine au lancement. Vérifier la cible effective au moment de l’accès, y compris le parent d’une création. Un chemin absolu intérieur reste intérieur. Un préfixe commun, `..`, un lien, un montage ou une substitution concurrente ne doivent pas permettre de franchir la limite. Si la cible ne peut être garantie, refuser.
- Avant toute consultation, énumération ou modification extérieure, suspendre l’opération. Montrer l’outil, l’action, la cible, les données transmissibles et le destinataire. Un accord vaut pour cette opération sur cette cible, jamais pour la session. Si la cible ou l’action change, l’accord ne vaut plus. Sans réponse, sur refus ou annulation, ne pas accéder à la cible.
- Pour le contenu, appliquer les `.gitignore` du dossier de lancement jusqu’au dossier du fichier, avec les négations et priorités locales. Ne pas consulter les exclusions globales de Git ni `.git/info/exclude`. Sans règle applicable, aucune exclusion par nom, caractère, extension, fichier caché ou présomption de sensibilité. Distinguer une règle absente d’une règle impossible à vérifier.
- Un parcours de contenu saute les fichiers ignorés sans demander un accord par fichier. Conserver l’accord ponctuel pour une demande explicite sur un fichier ignoré. Une liste de noms ne donne pas accès au contenu. Empêcher qu’un outil élargisse silencieusement ses droits en modifiant les règles qui le contrôlent.
- Conserver les contraintes techniques des opérations : formats pris en charge, intégrité des écritures, limites de ressources et de contexte. Les distinguer d’un refus de permission. Documenter qu’un fichier sensible non ignoré peut être lu, modifié ou transmis automatiquement, même à un modèle distant.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) sur des arborescences temporaires synthétiques. Couvrir l’absence de règles, les noms cachés et Unicode, les extensions diverses, les règles imbriquées, les négations, les règles illisibles et leurs modifications. Vérifier les chemins voisins, les alias et les changements entre décision et accès. Instrumenter l’accès : aucun accès extérieur avant accord, aucune réutilisation, aucune donnée refusée dans les requêtes. Vérifier les protections d’écriture existantes.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un projet jetable sans `.gitignore`, lire un fichier texte caché et rechercher un motif dans un fichier Go : les deux contenus synthétiques sont accessibles sans confirmation.
- Ajouter une exclusion locale et une exception : la recherche saute le fichier ignoré et retrouve le fichier réinclus. Refuser une lecture explicite du fichier ignoré : son contenu reste hors contexte.
- Demander deux fois le même accès extérieur, accepter puis refuser : deux demandes apparaissent. Refuser une écriture extérieure et vérifier que le témoin reste intact.
