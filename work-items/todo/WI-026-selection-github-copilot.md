# WI-026 — Choisir et retrouver GitHub Copilot dans les menus

## Objectif

Choisir un modèle GitHub Copilot au démarrage ou en cours de conversation, puis retrouver ce choix au lancement suivant sans connexion interactive imprévue.

## Périmètre

Prérequis : WI-025 accepté. Intégrer GitHub Copilot au sélecteur initial, à `-provider copilot` sans modèle en plein écran, à `/provider`, à `/model` et au [choix mémorisé](../../GUIDE.md#choix-mémorisé). Conserver `-model` obligatoire hors plein écran.

Actualiser l’aide, le README et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur). Expliquer notamment quand un historique local peut être transmis à GitHub Copilot et comment l’éviter.

## Contraintes

- Ouvrir le menu ou déplacer le curseur ne contacte pas Copilot. Ne pas le traiter comme un serveur local. Une coche exige un accès vérifié ; les actions réservées à OpenAI ne ciblent jamais Copilot.
- Distinguer choix explicite et reprise silencieuse. Au lancement sans argument, vérifier le dernier choix sans déclencher de connexion interactive. Si l’accès échoue, revenir aux fournisseurs. Si seul le modèle manque, proposer le catalogue Copilot sans valider de remplaçant.
- Appliquer les délais et règles de [lancement](../../GUIDE.md#lancement). Une annulation, un échec ou une réponse tardive ne remplace ni la session active ni le choix mémorisé. N’enregistrer que `provider` et `model` après validation dans un menu.
- Changer de fournisseur ne transmet aucun échange avant la prochaine question. Conserver l’historique et les compteurs ; retirer l’estimation liée à l’ancien modèle. `/clear` reste local.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec actions simulées et état temporaire. Ne contacter aucun fournisseur réel.

- Compter les appels à l’ouverture du menu, au choix explicite et à la reprise. Vérifier que la reprise ne tente jamais une connexion interactive.
- Couvrir filtrage, présélection exacte, catalogue vide, modèle disparu, accès expiré, délai dépassé et résultat reçu après `Échap`. Vérifier l’état actif et mémorisé dans chaque cas.
- Simuler un passage du local à Copilot avec et sans `/clear`. Comparer les prompts au prochain envoi et vérifier l’absence de génération pendant la sélection. Rejouer les parcours des autres fournisseurs, y compris la déconnexion OpenAI.

## Acceptation fonctionnelle — Auteur de Maki

- Lancer `maki -provider copilot` en plein écran avec un accès valide : le catalogue apparaît. Filtrer puis valider un modèle : l’éditeur affiche GitHub Copilot et l’identifiant choisi.
- Quitter sans poser de question et relancer sans argument : le même couple est actif. Ouvrir `/model` : le modèle actif est surligné.
- Depuis une conversation locale non sensible, ouvrir `/provider`, choisir GitHub Copilot puis annuler avant validation : le fournisseur, le modèle et `/context` restent inchangés.
- Valider cette fois le changement : `/context` conserve les échanges précédents. Taper `/clear` avant tout envoi : les échanges ne figurent plus dans le contexte.
- Relancer sans argument avec un choix Copilot mémorisé mais un accès indisponible : Maki revient au choix du fournisseur sans ouvrir de navigateur ni sélectionner un autre modèle.
