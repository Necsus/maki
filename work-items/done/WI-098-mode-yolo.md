# WI-098 — Autoriser tous les appels d’outils en mode YOLO

## Objectif

Laisser l’utilisateur déléguer une session sans interruption pour accord. YOLO est désactivé par défaut. Quand il est actif, Maki autorise tous les appels d’outils proposés par le modèle sans demander d’accord.

## Périmètre

Appliquer la décision dans le harnais, pour tous les fournisseurs, aux [outils de fichiers](../../GUIDE.md#autoriser-un-accès-hors-périmètre) et au [shell natif](../../GUIDE.md#exécuter-une-commande-shell). Pour le shell, effectuer la recette après le [WI-094](WI-094-permissions-shell.md) avec une commande qui nécessite un accord en mode normal.

À valider avant réalisation : proposer `maki -yolo` comme seul moyen d’activation, pour la durée du processus. Limiter la levée des confirmations aux appels d’outils du modèle. Les actions de l’utilisateur comme `/update`, le compactage et la déconnexion conserveraient leurs confirmations.

## Contraintes

- Sans activation explicite, conserver la politique normale. Ne jamais mémoriser YOLO ni permettre au modèle, au contenu du projet ou à une reprise de conversation de l’activer.
- En mode YOLO, traiter `ASK` comme `ALLOW`, sans panneau ni confirmation initiale. Appliquer la règle à chaque appel, y compris dans un lot. Ne pas enregistrer un faux accord manuel.
- Ne pas activer d’outil désélectionné ou indisponible. Conserver la validation des arguments, les contrôles d’intégrité des fichiers, les limites d’exécution, l’interruption et les erreurs du système. Une autorisation ne garantit pas la réussite de l’opération.
- Afficher `YOLO` en permanence dans le TUI, même sans couleur. Indiquer dans `/permissions` que les outils sont autorisés sans confirmation. Conserver cet état après `/clear` et après un changement de modèle ou de fournisseur.
- Expliquer dans l’aide et le guide qu’une commande peut modifier des fichiers hors projet, utiliser le réseau et transmettre des données à un fournisseur distant avec les droits de l’utilisateur. Recommander un environnement isolé sans secrets. Un dossier jetable seul ne confine pas le shell.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec fournisseurs, décisions de permissions et exécuteurs simulés. Comparer les deux modes sur les mêmes appels : en mode normal, vérifier que `ASK` attend un accord et qu’un refus empêche l’exécution ; en YOLO, vérifier zéro demande d’accord et une exécution par appel valide pour `ALLOW` comme pour `ASK`.

Couvrir un lot de lectures, une mutation hors périmètre, Bash et PowerShell. Vérifier qu’un outil désactivé, un appel invalide et un appel annulé avant lancement ne s’exécutent jamais. Vérifier l’indicateur sans couleur, `/permissions`, les changements de fournisseur, `/clear` et le retour au mode normal au lancement suivant. N’utiliser que des données fictives.

## Acceptation fonctionnelle — Auteur de Maki

- Préparer deux dossiers d’essai voisins, avec un fichier texte fictif dans le second. Lancer Maki dans le premier sans `-yolo` et demander à `read` de lire le fichier par son chemin absolu : un accord est demandé. Refuser : aucune lecture n’a lieu.
- Relancer avec `-yolo` et répéter la demande : `YOLO` est visible et la lecture aboutit sans confirmation. Vérifier dans `/permissions` que les outils sont autorisés sans confirmation.
- Dans un environnement isolé, demander au modèle d’exécuter `echo maki` via le shell. En mode normal, refuser la demande : la commande ne démarre pas. En YOLO, elle s’exécute une seule fois sans confirmation.
- Taper `/clear`, puis changer de modèle : `YOLO` reste visible. Désactiver `read` avec `/tools disable read` : `/tools` le montre toujours désactivé.
- Quitter et relancer sans `-yolo` : l’indicateur disparaît et la même lecture extérieure nécessite à nouveau un accord.
