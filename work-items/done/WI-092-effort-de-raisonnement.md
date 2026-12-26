# WI-092 — Régler l’effort de raisonnement avec Maj+Tab

## Objectif

En plein écran, choisir l’effort de raisonnement (*thinking effort*) demandé au modèle sans quitter le brouillon. Voir avant l’envoi quel réglage Maki utilisera pour le prochain tour.

## Périmètre

- Dans l’éditeur au repos, `Maj+Tab` fait défiler les niveaux comme dans Pi. Afficher le choix près du modèle actif et documenter le raccourci dans le [guide](../../GUIDE.md#raccourcis).
- Partir de « par défaut », parcourir les niveaux disponibles par effort croissant, puis revenir à « par défaut ». Ce choix laisse la requête inchangée : il ne signifie pas que le raisonnement est désactivé.
- Conserver le choix entre les tours et après `/clear`. Le mémoriser dans `~/.maki/state.json` avec le fournisseur et le modèle actifs, et le restaurer au prochain lancement uniquement si le même couple est repris et si le niveau est encore proposé pour ce modèle. Revenir au réglage par défaut au changement effectif de modèle ou de fournisseur.
- Hors périmètre : réglage en mode texte, affichage des blocs de raisonnement et modification du compactage.

## Contraintes

- Proposer uniquement les niveaux dont la prise en charge est établie pour le modèle et le protocole actifs. Appliquer la même règle à tous les fournisseurs. Si aucun niveau n’est connu, `Maj+Tab` signale que le réglage est indisponible, sans modifier la requête.
- Le raccourci ne déclenche aucun appel réseau, ne modifie ni le brouillon ni le contexte et ne remplace pas la complétion par `Tab`.
- Transmettre le niveau choisi via le paramètre du protocole, jamais dans le texte de la question. Garder le même réglage pour toutes les requêtes du tour, y compris après un résultat d’outil. En cas de refus, signaler l’erreur sans réessayer avec un autre niveau.

## Validation technique — Agent

Suivre les [tests du README](../../README.md#tests). Simuler les touches et les fournisseurs pour vérifier le cycle, les changements de modèle et l’absence d’envoi au clavier. Pour chaque protocole pris en charge, inspecter les requêtes simulées : valeur attendue à chaque étape du tour, absence de surcharge par défaut ou sans capacité connue, aucun nouvel essai après refus.

## Acceptation fonctionnelle — Auteur de Maki

- Avec un modèle compatible, saisir un brouillon et appuyer plusieurs fois sur `Maj+Tab` : le niveau affiché change puis revient à « par défaut ». Le brouillon et le curseur restent en place, sans envoi.
- Choisir un niveau explicite, envoyer une question non sensible, puis lancer `/clear` : le niveau reste affiché après la réponse et après l’effacement.
- Ouvrir `/model` puis annuler : le choix reste affiché. Valider ensuite un autre modèle compatible : le réglage revient à « par défaut ».
- Choisir un niveau explicite, quitter Maki et relancer : le même modèle repris affiche le niveau mémorisé, sans question envoyée. Revenir à « par défaut » avec `Maj+Tab` puis relancer : l’affichage repart sur « par défaut ».
- Avec un modèle sans niveau connu, appuyer sur `Maj+Tab` : Maki indique que le réglage est indisponible et laisse la saisie utilisable.
