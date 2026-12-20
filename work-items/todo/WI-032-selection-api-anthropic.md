# WI-032 — Choisir et retrouver Anthropic (API) dans les menus

## Objectif

Choisir Claude via l’API Anthropic au démarrage ou en cours de conversation, en sachant avant l’envoi que l’usage relève de la Console Anthropic.

## Périmètre

Prérequis : WI-031 accepté. Ne pas attendre la décision sur l’abonnement Claude. Ajouter « Anthropic (API) » au sélecteur initial, à `/provider`, à `/model` et au [choix mémorisé](../../GUIDE.md#choix-mémorisé).

En plein écran, `maki -provider anthropic` ouvre le catalogue. Hors plein écran, `-model` reste obligatoire. Actualiser l’aide, le README et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur), notamment le risque de transmettre un historique local à Anthropic.

## Contraintes

- Ouvrir `/provider` ou déplacer le curseur ne contacte pas Anthropic. Ne pas proposer OAuth, sonde locale ou déconnexion ChatGPT. La présence d’une clé ne suffit pas pour afficher un accès vérifié.
- Respecter les [règles de lancement](../../GUIDE.md#lancement) et les délais du catalogue, pagination comprise. N’enregistrer que `provider: anthropic` et l’identifiant du modèle validé dans un menu.
- Sans accès à la reprise, revenir aux fournisseurs. Si le modèle seul manque, proposer le catalogue Anthropic. Ne jamais choisir un autre modèle ou un abonnement en remplacement.
- Une annulation, un échec ou un résultat tardif conserve le choix précédent. Un changement validé conserve les échanges et les compteurs, mais invalide l’estimation de contexte de l’ancien modèle. Aucun échange ne part avant la prochaine question.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec actions simulées et état temporaire, sans secret ni appel réel.

- Vérifier les appels à l’ouverture, au filtrage et à la reprise. Couvrir la présélection exacte, le catalogue vide, la clé absente ou refusée, le modèle disparu et une réponse tardive après `Échap`.
- Comparer les prompts après passage du local à Anthropic avec et sans `/clear`. Vérifier l’absence de génération pendant la sélection et la préservation des parcours existants.

## Acceptation fonctionnelle — Auteur de Maki

Ces contrôles de sélection ne nécessitent aucune génération Anthropic.

- Avec un accès autorisé, lancer `maki -provider anthropic` en plein écran : filtrer et choisir un modèle. L’éditeur affiche « Anthropic (API) » et l’identifiant choisi.
- Quitter sans question puis relancer sans argument : le même couple est actif et `/model` surligne le modèle choisi.
- Relancer sans clé configurée : le sélecteur de fournisseurs revient sans connexion interactive ni bascule vers Claude Code.
- Depuis une conversation locale non sensible, annuler la sélection d’Anthropic : le modèle actif et `/context` restent inchangés. Valider ensuite le changement : les échanges restent visibles dans `/context` jusqu’à `/clear`, sans envoi à Anthropic.
