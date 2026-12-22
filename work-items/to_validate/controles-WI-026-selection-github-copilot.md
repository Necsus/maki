# Recette du WI-026 : choisir et retrouver GitHub Copilot

Utilise une version issue de cette branche (`go run ./cmd/maki` depuis la racine, ou le binaire correspondant). Réserve les connexions et déconnexions à une session de test, avec un accès autorisé et des données fictives. Les générations peuvent consommer le forfait. Ne partage pas le code d’appareil.

- [x] Depuis une conversation locale sans session Copilot, choisis GitHub Copilot dans `/provider` : l’adresse GitHub et le code apparaissent. Appuie sur `Échap` : le fournisseur actif et le choix mémorisé restent inchangés. Recommence et autorise la connexion : le catalogue apparaît.
- [x] Lance Maki avec `-provider copilot` en plein écran et un accès valide. Filtre le catalogue et valide un modèle : l’éditeur affiche GitHub Copilot et l’identifiant choisi.
- [x] Quitte sans poser de question et relance sans argument. Le même couple fournisseur et modèle est actif. Ouvre `/model` : le modèle actif est surligné.
- [x] Depuis une conversation locale fictive, ouvre `/provider`, choisis GitHub Copilot puis annule avant de valider un modèle : le fournisseur, le modèle et `/context` restent inchangés.
- [x] Valide cette fois le changement avec un historique sans lecture. `/context` conserve les échanges précédents. Tape `/clear` avant tout envoi et rouvre `/context` : les échanges ne figurent plus dans le contexte.
- [ ] Après une [lecture d’essai](../../GUIDE.md#autoriser-une-lecture-dessai) avec Ollama, choisis un modèle Copilot et ouvre `/context` sans poser de question : le tour de lecture est conservé. Répète après `/compact` : le résumé dérivé est également conservé.
- [ ] Avec Copilot actif, active `/autocompact` sur un contexte fictif. Dans `/provider`, tape `Ctrl+D` sur la ligne Copilot puis annule : la coche reste visible. Recommence et confirme : la coche disparaît, le contexte est conservé et un envoi est bloqué. Reconnecte-toi au même modèle : Maki signale que le compactage automatique est désactivé.
- [ ] Après avoir rendu l’accès de test indisponible sans modifier le choix Copilot mémorisé (par exemple avec la déconnexion locale), relance sans argument : Maki revient au choix du fournisseur sans ouvrir de navigateur, afficher de code ni sélectionner un autre modèle.
- [ ] Lance Maki en plein écran avec `-debug` et des données fictives. Ouvre `/model`, attends l’affichage du catalogue, puis valide un autre modèle : l’en-tête change sans nouvelle ligne de requête `>>>` dans les traces. Ne lance aucune génération.
