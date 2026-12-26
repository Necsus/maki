# WI-094 — Soumettre les commandes du modèle à une décision de permission

## Objectif

Garder le [shell natif](../../GUIDE.md#exécuter-une-commande-shell) disponible par défaut sans laisser le modèle décider seul d’une exécution. Montrer la commande et la raison de la décision avant tout lancement qui exige un accord.

## Périmètre

Appliquer la même règle dans le harnais pour `bash` et `powershell`, quel que soit le fournisseur. Réutiliser le circuit d’[accord ponctuel](../../GUIDE.md#autoriser-un-accès-hors-périmètre) des outils. Le [WI-095](WI-095-commandes-automatiques.md) précise les seules exceptions automatiques. Sans exception reconnue, demander un accord.

Exclure les commandes personnelles `!`, le mode YOLO, les accords de session, les règles configurables et le confinement du processus. Ne pas modifier les permissions des outils de fichiers.

## Contraintes

- Après validation des arguments et avant toute progression ou exécution, choisir entre `ALLOW` et `ASK`. Réserver `ALLOW` aux formes explicitement reconnues par le WI-095. Toute autre commande valide passe par `ASK`, même si elle paraît dangereuse. Seul l’utilisateur décide de l’autoriser ou de la refuser pour cet appel.
- Ne pas introduire de liste de commandes interdites. La validation technique des arguments reste distincte des permissions : un appel invalide ne peut pas être exécuté, même avec un accord.
- Pour `ASK`, présenter en anglais l’outil, la commande intégrale avec les caractères de contrôle échappés, le délai effectif, le dossier de lancement, le motif et le destinataire de la sortie. Signaler les droits de l’utilisateur, l’accès hors projet et au réseau. N’autoriser que si tous les détails sont visibles. Ne rien présélectionner.
- `Ctrl+Y` ou la validation explicite de « Allow once » autorise une seule exécution de la commande affichée, sans réécriture. Une seconde demande identique nécessite un nouvel accord. Ne jamais accepter un collage comme confirmation.
- En cas de refus, d’annulation avant lancement ou d’absence d’interface d’accord pour `ASK`, ne lancer aucun processus, arrêter le tour et ne transmettre aucun résultat au fournisseur. Indiquer dans le fil si l’utilisateur a refusé, si l’appel a été annulé ou si l’accord n’a pas pu être recueilli.
- Préserver l’interruption, les délais, la supervision des descendants et les limites de sortie. Actualiser `/permissions`, le README et le guide. Expliquer qu’une commande approuvée conserve les droits de l’utilisateur.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests) avec fournisseur, exécuteur et événements du terminal simulés. Pour les deux shells, vérifier l’ordre validation, décision, progression, exécution et le nombre exact de lancements. Couvrir `ASK` accepté deux fois, refusé, sans interface et annulé pendant l’attente. Avec un exécuteur simulé uniquement, vérifier qu’une commande dangereuse ou contenant des caractères de contrôle valides demande un accord et peut être autorisée une fois. Vérifier qu’un appel invalide n’atteint ni le panneau ni l’exécuteur.

Vérifier le rendu d’une commande multiligne, l’absence d’accord implicite après collage ou redimensionnement, l’absence d’envoi après refus et la non-régression des accords de fichiers.

## Acceptation fonctionnelle — Auteur de Maki

- Dans un dossier d’essai, demander au modèle d’exécuter `echo maki` deux fois par le shell. Vérifier les détails de la première demande. Autoriser une fois : une seule sortie apparaît et la seconde commande attend son propre accord.
- Refuser la seconde demande avec `Échap` : le tour s’arrête sans deuxième exécution ni deuxième résultat transmis. Contrôler le fil et `/context`.
- Réduire la fenêtre jusqu’à masquer les détails d’une demande : `Ctrl+Y` ne lance rien. Agrandir la fenêtre : la commande redevient lisible et aucune action n’est sélectionnée.
- Consulter `/permissions` : la règle du shell et la portée ponctuelle de l’accord sont explicites. Une lecture extérieure avec `read` exige toujours son propre accord.
