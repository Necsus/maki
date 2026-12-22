# WI-026 — Choisir et retrouver GitHub Copilot dans les menus

## Objectif

Choisir un modèle GitHub Copilot au démarrage ou en cours de conversation, puis retrouver ce choix au lancement suivant sans connexion interactive imprévue.

## Périmètre

Prérequis : WI-025 accepté. Intégrer GitHub Copilot au sélecteur initial, à `-provider copilot` sans modèle en plein écran, à `/provider`, à `/model` et au [choix mémorisé](../../GUIDE.md#choix-mémorisé). Conserver `-model` obligatoire hors plein écran.

Réutiliser la [connexion par code d’appareil](../../GUIDE.md#github-copilot-expérimental), le catalogue et la déconnexion locale du WI-025. Le menu présente les identifiants accessibles, sans choix manuel du protocole ni modification des politiques du compte.

Actualiser l’aide, le README et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur). Expliquer quand une connexion est proposée, comment se déconnecter et comment éviter l’envoi d’un historique local à GitHub Copilot.

## Contraintes

- Afficher « GitHub Copilot » sans profil ChatGPT. Ouvrir le sélecteur de fournisseurs ou déplacer le curseur ne contacte pas Copilot. Ne cocher sa ligne qu’après vérification de l’accès et du catalogue.
- Ne proposer la connexion qu’à la sélection explicite de Copilot ou au lancement avec `-provider copilot`, jamais si l’entrée ou `stderr` est redirigé. Afficher l’adresse GitHub et le code dans l’interface, sans les enregistrer dans les traces ni le choix mémorisé. `Échap` annule l’attente.
- `/model` et la reprise sans argument utilisent l’accès existant sans demander de code. À la reprise, si l’accès échoue, revenir aux fournisseurs. Si seul le modèle manque, proposer le catalogue Copilot sans valider de remplaçant.
- Sur la ligne Copilot, `Ctrl+D` demande confirmation avant la déconnexion locale. En cas d’échec, afficher l’erreur sans indiquer que la déconnexion a réussi. En cas de succès, retirer la coche et invalider le catalogue Copilot sans toucher à OpenAI, au contexte ni au choix mémorisé. Si Copilot est actif, bloquer les envois jusqu’à une reconnexion explicite ou un changement de fournisseur.
- Appliquer les délais et règles de [lancement](../../GUIDE.md#lancement). Une annulation du menu, un échec de chargement ou une réponse tardive ne remplace ni la session active ni le choix mémorisé. Après chargement du catalogue, valider un modèle affiché sans requête et n’enregistrer que `provider` et `model`. Reporter la vérification d’un nouveau modèle au premier envoi ; si elle échoue, ne transmettre aucun échange et conserver le contexte.
- Au changement de fournisseur ou de modèle, conserver l’historique et les compteurs, y compris les résultats de `read` et les résumés qui en dérivent. Retirer l’estimation liée à l’ancien modèle. Ne transmettre le contexte qu’au prochain envoi volontaire, sans confirmation supplémentaire pour une question. Présenter les anciens appels et résultats en texte aux modèles sans `read`, sans rejouer l’outil. Pour ne pas transmettre l’historique, l’utilisateur peut le vider localement avec `/clear`.
- Ne pas reconduire l’accord de [compactage automatique](../../GUIDE.md#activer-le-compactage-automatique) après un changement de destinataire ou une reconnexion, même au même modèle.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec actions simulées et état temporaire. Ne contacter aucun fournisseur réel.

- Compter les appels à l’ouverture du menu, au choix explicite, dans `/model` et à la reprise. Simuler le code d’appareil, son expiration et son annulation. Vérifier l’absence de connexion implicite et de code ou jeton factice dans les traces et le choix mémorisé.
- Couvrir filtrage, présélection exacte, catalogue vide, modèle disparu, accès expiré, délai dépassé et résultat reçu après `Échap`. Vérifier l’état actif et mémorisé dans chaque cas.
- Simuler le passage du local à Copilot avec un historique ordinaire, après `/clear`, après `read` et après compactage d’un extrait. Vérifier la préservation du contexte et des compteurs, la fin de l’accord de compactage automatique et l’absence de requête à la validation. Comparer les prompts au prochain envoi volontaire, y compris les données de lecture et les résumés conservés. Après `/clear`, vérifier leur absence. Simuler aussi un changement de modèle chez le même fournisseur et un échec de vérification au premier envoi.
- Simuler l’annulation, l’échec et le succès de la déconnexion Copilot, fournisseur actif ou non. Vérifier le blocage des envois après déconnexion, puis la reconnexion. Rejouer les parcours des autres fournisseurs, y compris la déconnexion OpenAI.

## Acceptation fonctionnelle — Auteur de Maki

Utiliser un accès autorisé et des données fictives. Les générations peuvent consommer le forfait. Réserver les essais de connexion et de déconnexion à une session de test.

- Depuis une conversation locale sans session Copilot, choisir GitHub Copilot dans `/provider` : l’adresse et le code apparaissent. Annuler avec `Échap` : la conversation active et le choix mémorisé ne changent pas. Recommencer et autoriser la connexion : le catalogue apparaît.
- Lancer `maki -provider copilot` en plein écran avec un accès valide : le catalogue apparaît. Filtrer puis valider un modèle : l’éditeur affiche GitHub Copilot et l’identifiant choisi.
- Quitter sans poser de question et relancer sans argument : le même couple est actif. Ouvrir `/model` : le modèle actif est surligné.
- Depuis une conversation locale non sensible, ouvrir `/provider`, choisir GitHub Copilot puis annuler avant validation : le fournisseur, le modèle et `/context` restent inchangés.
- Valider cette fois le changement avec un historique sans lecture : `/context` conserve les échanges précédents. Taper `/clear` avant tout envoi : les échanges ne figurent plus dans le contexte.
- Après une [lecture d’essai](../../GUIDE.md#autoriser-une-lecture-dessai) avec Ollama, choisir Copilot : sans poser de question, vérifier que le tour de lecture reste dans `/context`. Répéter après `/compact` : le résumé dérivé est conservé.
- Avec Copilot actif, activer `/autocompact` sur un contexte fictif. Dans `/provider`, taper `Ctrl+D` sur la ligne Copilot puis annuler : la coche reste visible. Recommencer et confirmer : la coche disparaît, Maki conserve le contexte mais bloque les envois. Se reconnecter au même modèle : le compactage automatique est désactivé.
- Relancer sans argument avec un choix Copilot mémorisé mais un accès indisponible : Maki revient au choix du fournisseur sans ouvrir de navigateur ni sélectionner un autre modèle.
- Avec `-debug` et des données fictives, attendre l’affichage du catalogue puis valider un modèle différent de l’actif : l’en-tête change sans nouvelle requête dans les traces.
