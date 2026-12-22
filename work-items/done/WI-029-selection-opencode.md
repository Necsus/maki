# WI-029 — Choisir et retrouver l’offre OpenCode dans les menus

## Objectif

Distinguer OpenCode à l’usage d’OpenCode Go avant d’envoyer une question et retrouver l’offre choisie au lancement suivant, même si les deux catalogues contiennent le même modèle.

## Périmètre

Prérequis : WI-027 et WI-028 acceptés. Intégrer « OpenCode (à l’usage) » et « OpenCode Go » au sélecteur initial, à `/provider`, à `/model` et au [choix mémorisé](../../GUIDE.md#choix-mémorisé).

En plein écran, `-provider opencode` et `-provider opencode-go` sans `-model` ouvrent chacun leur catalogue. Hors plein écran, `-model` reste obligatoire. Actualiser l’aide, le README et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur).

## Contraintes

- Ouvrir `/provider` ou déplacer le curseur ne contacte pas OpenCode. Ne pas lancer OAuth, sonder un serveur local pour ces offres ou proposer la déconnexion ChatGPT. Ne pas présenter une clé configurée comme un accès vérifié.
- Filtrer et présélectionner les modèles dans le catalogue de l’offre choisie uniquement. Afficher le nom de l’offre active avec le modèle. Ce nom identifie la route, pas la source effective du paiement.
- Conserver le format `provider` et `model` : `opencode` et `opencode-go` restent distincts. Respecter les [règles de lancement](../../GUIDE.md#lancement), y compris les délais. À la reprise, un accès indisponible ramène aux fournisseurs ; un modèle disparu ramène au catalogue de la même offre. Aucun remplacement automatique.
- Une annulation, un échec ou une réponse tardive ne modifie ni la session active ni le choix mémorisé. Un changement validé conserve l’historique et les compteurs, mais invalide l’estimation de contexte de l’ancien modèle.
- N’envoyer aucune conversation pendant la sélection. Prévenir dans le guide qu’au prochain tour OpenCode recevra aussi les échanges locaux précédents, sauf après `/clear`.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec terminal et catalogues simulés, état temporaire et aucune clé réelle.

- Vérifier les appels à l’ouverture du menu, au filtrage, à la sélection et à la reprise. Avec un modèle commun, vérifier le libellé, le couple mémorisé et la route du prochain envoi dans les deux sens.
- Simuler clé absente, accès Go refusé, catalogue vide, modèle retiré, expiration du délai et résultat après `Échap`. Aucun basculement entre offres, aucune génération pendant la sélection.
- Comparer le premier envoi après une conversation locale avec et sans `/clear`. Vérifier que les autres fournisseurs, le mode texte et le lancement avec modèle explicite conservent leur comportement.

## Acceptation fonctionnelle — Auteur de Maki

Ces contrôles de sélection ne nécessitent aucune génération OpenCode. Pour les deux catalogues, utiliser un accès autorisé aux deux offres.

- Ouvrir `/provider` : les deux offres sont identifiables avant validation. Choisir OpenCode Go, filtrer puis valider un modèle : l’éditeur affiche l’offre Go et l’identifiant exact.
- Quitter sans poser de question et relancer sans argument : la même offre et le même modèle sont actifs. `/model` surligne ce modèle.
- Ouvrir `/provider`, choisir l’offre à l’usage puis annuler avant de valider un modèle : l’offre Go reste active. Valider ensuite un modèle à l’usage : le libellé change et ce choix est restauré au prochain lancement.
- Depuis une conversation locale non sensible, sélectionner OpenCode : `/context` contient encore les échanges. Taper `/clear` avant tout nouvel envoi : le contexte est vide.
- Relancer sans argument avec un choix OpenCode mémorisé mais sans clé configurée : le sélecteur de fournisseurs revient, sans navigateur ni changement automatique d’offre.
