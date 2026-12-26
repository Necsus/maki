# WI-040 — Distinguer OpenAI (API) et OpenAI (ChatGPT) dans les menus

## Objectif

Choisir le mode de facturation avant d’envoyer une question et retrouver ce choix au lancement suivant, même si les deux catalogues proposent le même modèle.

## Périmètre

Prérequis : WI-039 accepté. Afficher « OpenAI (ChatGPT) » pour `openai` et « OpenAI (API) » pour `openai-api` dans le sélecteur initial, `/provider` et la session active. Limiter `/model` au catalogue de l’accès actif.

En plein écran, `maki -provider openai-api` ouvre le catalogue API sans exiger de modèle. Hors plein écran, `-model` reste obligatoire. Actualiser l’aide, le README et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur).

## Contraintes

- Ouvrir `/provider` ou déplacer le curseur ne contacte pas OpenAI. Une clé présente ou un accès ChatGPT vérifié ne suffit pas pour cocher la ligne API. Les deux états d’accès sont indépendants.
- Réserver le profil, la connexion OAuth et la déconnexion par `Ctrl+D` à la ligne ChatGPT. Déconnecter ce profil ne doit pas interrompre une session API active. Une erreur de clé API ne doit pas déconnecter ChatGPT.
- Conserver le format du [choix mémorisé](../../GUIDE.md#choix-mémorisé). Un ancien `provider: openai` reste associé à ChatGPT sans migration, même si une clé existe. Présélectionner le modèle sur le couple exact fournisseur et identifiant.
- Respecter les [règles de lancement](../../GUIDE.md#lancement). À la reprise, revenir aux fournisseurs si l’accès manque ou au catalogue du même accès si seul le modèle manque. Aucun remplacement automatique. Une annulation, un échec ou une réponse tardive conserve le choix précédent.
- Changer d’accès ne transmet aucun échange avant la prochaine question. Conserver les messages et compteurs, invalider l’estimation de contexte de l’ancien modèle. Expliquer quand utiliser `/clear` avant de transmettre un historique au projet API.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec actions simulées et état temporaire, sans secret réel.

- Simuler deux catalogues avec un modèle commun. Vérifier les libellés, les coches, la présélection, le couple enregistré et le fournisseur sollicité au prochain envoi dans les deux sens. Reprendre un ancien choix `openai` en présence d’une clé factice.
- Couvrir clé absente, profil expiré, déconnexion ChatGPT pendant une session API, catalogue vide, modèle retiré, expiration du délai et résultat après `Échap`. Vérifier l’absence de génération pendant la sélection et de connexion interactive à la reprise.
- Comparer les prompts après changement d’accès avec et sans `/clear`. Vérifier que les parcours des autres fournisseurs restent inchangés.

## Acceptation fonctionnelle — Auteur de Maki

Ces contrôles de sélection ne nécessitent aucune génération.

- Ouvrir `/provider` : les deux accès sont identifiables. Sur la ligne API, `Ctrl+D` ne propose pas de déconnecter ChatGPT.
- Avec une clé autorisée, lancer `maki -provider openai-api` en plein écran, filtrer puis valider un modèle : l’éditeur affiche « OpenAI (API) » sans profil ChatGPT.
- Quitter sans question et relancer sans argument : le même accès et le même modèle sont actifs. `/model` surligne le modèle choisi.
- Relancer sans clé avec ce choix mémorisé : le menu des fournisseurs revient sans navigateur ni bascule vers ChatGPT.
- Avec les deux accès disponibles, choisir un modèle ChatGPT puis ouvrir le catalogue API et annuler : la session reste sur « OpenAI (ChatGPT) ». Relancer sans argument : la présence de la clé ne remplace pas ce choix.
