# Recette du [WI-094](WI-094-permissions-shell.md)

Dans un dossier d’essai, utiliser un modèle compatible avec les outils. Ne confirmer que la commande d’essai affichée.

- [ ] Demander deux appels successifs au shell avec `echo maki`. Vérifier l’outil, la commande, le délai, le dossier, le motif et le destinataire. Autoriser une fois : une seule sortie apparaît et la seconde commande attend son propre accord.
- [ ] Refuser la seconde demande avec `Échap` : le tour s’arrête. Vérifier dans le fil que la seconde commande n’a pas démarré et dans `/context` que seul le premier appel a un résultat.
- [ ] Demander à nouveau `echo maki`. Sélectionner `Allow once` sans valider, puis réduire la fenêtre jusqu’à masquer les détails. Appuyer sur `Ctrl+Y` : rien ne démarre. Agrandir la fenêtre : la commande redevient lisible et aucune action n’est sélectionnée. Refuser avec `Échap`.
- [ ] Consulter `/permissions` : la règle du shell et la portée ponctuelle de l’accord sont explicites. Demander à `read` de lire un fichier fictif situé hors du dossier de lancement par son chemin absolu : un accord distinct est demandé. Refuser.
