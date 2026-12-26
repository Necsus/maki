# WI-037 — Choisir et retrouver Gemini (API) dans les menus

## Objectif

Sélectionner un modèle Gemini en sachant avant l’envoi que Maki utilisera le projet associé à la clé API, indépendamment de tout abonnement Google AI.

## Périmètre

Prérequis : WI-036 accepté. Ajouter « Gemini (API) » au sélecteur initial, à `/provider`, à `/model` et au [choix mémorisé](../../GUIDE.md#choix-mémorisé). Ne pas attendre le WI-038.

En plein écran, `maki -provider gemini` ouvre le catalogue. Hors plein écran, `-model` reste obligatoire. Actualiser l’aide, le README et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur), notamment le risque de transmettre à Google un historique local.

## Contraintes

- Ouvrir `/provider` ou déplacer le curseur ne contacte pas Google. Ne pas lancer de sonde locale ni de connexion interactive. Une clé présente ne prouve pas que l’accès fonctionne.
- Respecter les [règles de lancement](../../GUIDE.md#lancement) et les délais, pagination comprise. Filtrer sans requête supplémentaire. N’enregistrer que `provider: gemini` et l’identifiant du modèle validé dans un menu.
- À la reprise, revenir aux fournisseurs si l’accès échoue, au catalogue Gemini si le modèle seul manque. Aucun remplacement automatique par un autre modèle ou une autre offre.
- Une annulation, un échec ou un résultat tardif conserve le choix précédent. Un changement validé conserve les échanges et les compteurs, mais invalide l’estimation de contexte de l’ancien modèle. Aucun échange ne part avant la prochaine question.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec terminal et catalogues simulés, état temporaire et aucune clé réelle.

- Compter les appels à l’ouverture, au filtrage et à la reprise. Couvrir le modèle présélectionné sur une deuxième page, la clé absente ou refusée, le catalogue vide, le modèle disparu et une réponse tardive après `Échap`.
- Comparer le premier prompt Gemini après une conversation locale avec et sans `/clear`. Vérifier l’absence de génération pendant la sélection et la préservation des parcours existants.

## Acceptation fonctionnelle — Auteur de Maki

Ces contrôles de sélection ne nécessitent aucune génération Gemini.

- Avec un accès autorisé, lancer `maki -provider gemini` en plein écran : filtrer puis valider un modèle. L’éditeur affiche « Gemini (API) » et l’identifiant choisi.
- Quitter sans question puis relancer sans argument : le même couple est actif et `/model` surligne le modèle choisi.
- Relancer sans clé avec ce choix mémorisé : le sélecteur de fournisseurs revient sans connexion Google ni changement automatique d’offre.
- Depuis une conversation locale non sensible, annuler la sélection de Gemini : le modèle et `/context` restent inchangés. Valider ensuite le changement : les échanges restent visibles dans `/context` jusqu’à `/clear`, sans envoi à Gemini.
