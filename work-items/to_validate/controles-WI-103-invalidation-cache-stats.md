# Contrôles fonctionnels — WI-103

- [ ] Sur une session synthétique avec `find` puis `read`, ouvrir `/stats` : la grille montre des colonnes stables, les nouvelles lignes apparaissent sans divergence, et les compteurs de cache du fournisseur sont affichés ou remplacés par `—`.
- [ ] Modifier la sélection d’outils en cours de session, puis envoyer une nouvelle demande : la ligne des outils devient divergente et la synthèse indique une invalidation totale. Aucune requête supplémentaire n’est émise pour produire la grille.
- [ ] Avec un effort de raisonnement non par défaut sur une route qui l’encode, forcer un compactage : la requête de compactage reste dans l’ancienne chaîne sans divergence sur les paramètres, puis le tour suivant démarre une nouvelle chaîne.
- [ ] Lancer `/clear` ou changer de fournisseur, de modèle ou de route : une nouvelle chaîne est signalée avec sa raison, sans faux rouge.
- [ ] Réduire la largeur puis activer `NO_COLOR` : les empreintes et la première divergence restent lisibles sans dépendre des couleurs. Aucun chemin, argument, commande ou contenu n’apparaît dans la grille ni dans les données conservées.
