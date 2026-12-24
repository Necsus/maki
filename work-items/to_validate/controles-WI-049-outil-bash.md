# Contrôles fonctionnels — WI-049

- [ ] Dans un projet jetable validé sur macOS, demander deux commandes successives dont la seconde exploite la première : le fil montre les deux résultats sans confirmation et `/context` contient un résultat par appel (sans doublon de progression).
- [ ] Demander à `bash` de lire un témoin extérieur : le blocage système empêche l’accès et le contenu du témoin reste absent du fil et de `/context`.
- [ ] Interrompre une commande d’essai longue (`Échap`) : le fil indique l’état de l’arrêt, sans réexécution. Sur une plateforme non validée, `/context` ne propose pas `bash`.
