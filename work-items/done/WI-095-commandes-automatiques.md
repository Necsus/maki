# WI-095 — Reconnaître les commandes exécutables sans accord

## Objectif

Éviter une confirmation pour connaître le dossier de lancement sans qu’une variante de la commande puisse faire exécuter du code à l’insu de l’utilisateur.

## Périmètre

Après le [WI-094](WI-094-permissions-shell.md), ajouter des règles `ALLOW` au harnais, identiques pour tous les fournisseurs, servies **sans démarrer d’interpréteur** : `pwd` pour `bash`, `pwd` ou `Get-Location` pour `powershell` (chemin du dossier de lancement), ainsi que des formes simples et strictes de lecture et de listage confinées au dossier de lancement et non exclues par `.agentignore` (`Get-Content <chemin> [-TotalCount N]` et `Get-ChildItem [chemin]` sur `powershell` ; `cat <chemin>`, `head -n N <chemin>` et `ls [chemin]` sur `bash`), réutilisant les fonctions de confinement de `read` et `ls`.

Garder Git, les tests, les installations et toute commande avec options inconnues, pipes, redirections, jokers, guillemets, substitutions, exclusions `.agentignore` ou chemins hors scope soumis à accord (`ASK`). Ne pas ajouter de dépendance, d’analyseur shell ni de politique configurable.

## Contraintes

- Comparer la commande complète, à l’identique, sans suppression d’espaces ni normalisation. Toute autre commande valide relève de `ASK`, y compris si elle ajoute seulement un argument, un commentaire, une redirection, une substitution, un enchaînement ou un saut de ligne.
- Ne pas lancer le shell, même si la chaîne est exactement `pwd` : un interpréteur peut exécuter du code au démarrage ou redéfinir la commande. Ne pas chercher de programme dans le `PATH`.
- Respecter la disponibilité et la sélection de l’outil, les arguments valides et l’annulation. Si le dossier de lancement est inconnu, ne jamais basculer silencieusement vers le shell.
- Rendre la décision automatique visible dans le fil. Renvoyer un seul résultat au modèle, selon le contrat existant de l’outil. Indiquer dans `/permissions` et le [guide](../../GUIDE.md#exécuter-une-commande-shell) les formes exactes et le fait que Maki répond directement.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Sur les deux outils simulés, vérifier pour chaque forme admise le chemin renvoyé, zéro demande d’accord, zéro lancement de processus et un seul résultat transmis. Vérifier qu’un appel annulé, invalide ou indisponible ne peut pas emprunter ce chemin.

Tester avec un exécuteur simulé les variantes `pwd `, `pwd -P`, `pwd; echo suite`, `pwd | echo suite`, `pwd > sortie`, une substitution, une commande multiligne et `Get-Location` sous Bash. Chaque variante doit déclencher `ASK`. Après accord, l’exécuteur reçoit exactement la commande initiale. Si l’utilisateur refuse, aucune partie de la commande ne s’exécute.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un dossier d’essai, demander au modèle d’appeler le shell avec exactement `pwd` : le fil indique la décision automatique et `/context` contient une seule fois le résultat de cet appel, avec le chemin attendu.
- Sous Windows, répéter avec `Get-Location` : le même chemin est renvoyé sans confirmation, sans tableau PowerShell.
- Demander `pwd; echo suite` en un seul appel : la commande entière attend un accord. Refuser : aucune de ses parties n’est exécutée.
- Demander `git status` via le shell : la commande attend un accord. Vérifier dans `/permissions` que seules les formes documentées sont automatiques.
