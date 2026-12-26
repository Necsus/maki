# WI-046 — Autoriser les accès hors du périmètre des outils

## Objectif

Laisser les outils fonctionner sans confirmation dans leur périmètre par défaut. Demander un accord explicite pour une exception, sans confondre un nouvel accès au disque avec la réutilisation d’un résultat en mémoire.

## Périmètre

En plein écran, lorsque l’outil est proposé :

- `ls` liste les noms et types d’entrées immédiates dans le dossier de lancement ou un sous-dossier. `find` cherche des fichiers ordinaires par nom dans le même périmètre. Ils incluent les chemins cachés ou ignorés par Git.
- `read` lit les fichiers texte admissibles dans ce périmètre. `grep` recherche dans les fichiers texte admissibles. Leurs exclusions par défaut restent actives, notamment pour les noms cachés et les `.gitignore`. Désigner explicitement un fichier exclu pour `read` ou un dossier de départ exclu pour `grep` demande un accord. Sans cet accord, un `grep` ordinaire saute les descendants exclus ; un accord sur son point de départ ne lève pas les exclusions sous celui-ci.
- Les quatre outils demandent un accord pour une cible extérieure désignée par un chemin absolu explicite. L’accès approuvé n’inclut pas les cibles voisines. Un `grep` extérieur applique les exclusions à partir du dossier approuvé. Un `read` extérieur n’autorise que le fichier et la plage de lignes demandés, même si ce fichier est exclu des lectures automatiques.

La disponibilité se règle avec `-tools` et `/tools`. Les chemins mal formés, l’absence d’accès système, les liens symboliques, les types de fichiers non pris en charge et les plafonds ne sont pas levés par un accord. Exclure les permissions persistantes, les règles fournies par le projet ou le modèle, les écritures et les commandes.

## Contraintes

- Montrer l’outil, les arguments exacts, la cause de l’exception, les données transmissibles, le destinataire et la durée. `Ctrl+Y` autorise cet appel, `Ctrl+G` le même appel pour la session quand le compte est stable, `Échap` refuse et arrête le tour. Aucun choix implicite ne crée d’accord.
- Ne pas ouvrir de cible extérieure avant l’accord. Contrôler à nouveau les cibles et les plafonds lors de chaque appel. Indiquer quand un accord est réutilisé. Ne pas transférer un accord à un autre outil, d’autres arguments, un autre dossier de lancement, modèle, fournisseur ou compte.
- Consulter les accords via `/permissions` et les révoquer via `/permissions revoke ID`, localement. Un accord est révocable avant le prochain accès et ne survit ni à un changement de destinataire ni à la fermeture de Maki. Rien n’est enregistré sur disque.
- Révoquer un accord ou changer de destinataire ne retire rien du contexte. Le prochain envoi reprend les résultats et les résumés en mémoire sans confirmation ni réexécution. `/clear` retire ce contexte, sans annuler les transmissions passées ni changer les accords ou la sélection d’outils.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec des fichiers, décisions et fournisseurs simulés. Couvrir les accès automatiques des quatre outils, les exclusions de `read` et `grep`, un accord sur une cible exclue, le respect des exclusions sous une cible approuvée, et une cible extérieure pour chaque outil. Vérifier l’accord ponctuel et de session, les variations d’arguments, les refus et annulations sans envoi du résultat, les liens et cibles remplacées, les lots, la révocation, `/clear`, le compactage, le changement de destinataire et la relance. Vérifier qu’aucun accès à la cible extérieure ne précède l’accord.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un dossier d’essai, demander `ls` et `find` sur `.` : ils montrent les noms fictifs, même cachés ou ignorés, sans confirmation. `read` sur un fichier admissible et `grep` sur `.` s’exécutent aussi sans confirmation ; leurs résultats ne contiennent pas le texte des fichiers exclus.
- Demander `read` sur un fichier ignoré et `grep` dans un dossier ignoré : chaque appel demande un accord. Refuser le premier et accepter l’autre une fois : seul l’appel accepté renvoie des données et ses descendants exclus restent ignorés.
- Pour chacun des quatre outils, désigner une cible fictive extérieure par son chemin absolu : un accord est demandé. Choisir l’accord ponctuel, répéter l’appel, puis choisir l’accord de session : le prochain appel identique indique l’accord réutilisé, tandis qu’une autre cible redemande confirmation.
- Consulter et révoquer un accord avec `/permissions` sans génération, puis répéter l’accès révoqué : un dialogue s’ouvre. Changer de destinataire conserve le contexte mais pas les accords ; une relance ne retrouve aucun accord.
