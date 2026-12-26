# WI-053 — Choisir OpenRouter et Mistral AI dans les menus

## Objectif

Distinguer un appel direct à Mistral AI d’un appel routé par OpenRouter, même quand les deux catalogues proposent le même modèle.

## Périmètre

Prérequis : WI-051 et WI-052 acceptés. Intégrer `openrouter` et `mistral` au sélecteur initial, à `/provider`, à `/model` et au [choix mémorisé](../../GUIDE.md#choix-mémorisé).

En plein écran, `maki -provider openrouter` et `maki -provider mistral` ouvrent le catalogue demandé. Hors plein écran, `-model` reste obligatoire. Actualiser l’aide, le README et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur).

## Contraintes

- Ouvrir le menu ou déplacer le curseur ne contacte aucun de ces services. Ne proposer ni sonde locale ni connexion OAuth pour ces lignes. Une clé présente ne prouve pas l’accès. Ne jamais utiliser la clé d’un service pour l’autre.
- Filtrer localement le catalogue choisi, y compris par fragment d’un identifiant OpenRouter long. Ne pas confondre le nom du fournisseur du modèle avec la destination facturée. La sélection conserve l’identifiant complet, même si l’affichage est abrégé.
- Appliquer les [règles de lancement](../../GUIDE.md#lancement) et les délais. Mémoriser seulement `provider` et `model` après validation dans un menu. À la reprise, revenir aux fournisseurs si l’accès échoue, au catalogue du même service si seul le modèle manque. Aucun remplacement automatique.
- Une annulation, un échec ou un résultat tardif conserve la session et le choix précédents. Un changement validé conserve l’historique et les compteurs, mais invalide l’estimation de contexte de l’ancien modèle.
- N’envoyer aucun échange pendant la sélection. Expliquer qu’au prochain envoi l’historique peut parvenir à un autre prestataire, notamment via OpenRouter. Indiquer comment l’inspecter puis l’effacer avant l’envoi.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests) avec terminal, catalogues et clés simulés, sans requête réelle.

- Compter les appels à l’ouverture, au filtrage et à la reprise. Avec deux catalogues qui se recoupent, vérifier libellé, présélection exacte, état mémorisé, destination et authentification du prochain tour.
- Simuler clé absente ou refusée, catalogue vide, modèle retiré, expiration du délai et résultat après `Échap`. Vérifier l’absence de génération ou de bascule entre services.
- Comparer les envois après changement de protocole avec et sans `/clear`. Vérifier les parcours existants et la navigation dans une petite fenêtre.

## Acceptation fonctionnelle — Auteur de Maki

Avec les accès autorisés, ces contrôles ne nécessitent aucune génération distante.

- Lancer `maki -provider openrouter`, filtrer sur une partie du nom puis valider un modèle : l’éditeur identifie OpenRouter et le modèle choisi. Relancer sans argument : le même couple est actif et `/model` le surligne.
- Ouvrir `/provider`, choisir Mistral AI puis annuler avant validation : OpenRouter reste actif. Valider ensuite un modèle Mistral AI : le fournisseur change et ce choix est restauré après relance.
- Relancer sans la clé du fournisseur mémorisé : le menu des fournisseurs revient sans navigateur ni substitution.
- Depuis une conversation locale non sensible, sélectionner l’un des deux services : `/context` montre encore les échanges. Taper `/clear` avant tout envoi : le contexte est vide.
