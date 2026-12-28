# WI-035 — Choisir et retrouver Ollama Cloud dans les menus

## Objectif

Distinguer avant l’envoi le serveur Ollama de la machine et l’accès direct à Ollama Cloud, même quand les deux catalogues contiennent le même identifiant de modèle.

## Périmètre

Prérequis : WI-034 accepté. Ajouter « Ollama Cloud » au sélecteur initial, à `/provider`, à `/model` et au [choix mémorisé](../../GUIDE.md#choix-mémorisé). Conserver l’entrée « Ollama » existante.

En plein écran, `maki -provider ollama-cloud` ouvre le catalogue distant sans exiger de modèle. Hors plein écran, `-model` reste obligatoire. Actualiser l’aide, le README et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur).

## Contraintes

- Ouvrir `/provider` ou déplacer le curseur ne contacte pas Ollama Cloud. Conserver les sondes locales existantes. Ne pas confondre présence de la clé, accès au catalogue et crédit disponible. Ni connexion interactive ni déconnexion ChatGPT sur la ligne Cloud.
- Filtrer et présélectionner les modèles dans le catalogue choisi uniquement. Conserver le format `provider` et `model` : `ollama` et `ollama-cloud` restent distincts. Un ancien choix `ollama` continue de désigner le serveur local.
- Respecter les [règles de lancement](../../GUIDE.md#lancement) et les délais. À la reprise, revenir aux fournisseurs si l’accès Cloud échoue, ou au catalogue Cloud si seul le modèle manque. Ne jamais remplacer automatiquement le fournisseur ou le modèle.
- Un échec, une annulation ou un résultat tardif conserve le choix précédent. Un changement validé conserve les échanges et les compteurs, mais invalide l’estimation de contexte de l’ancien modèle.
- Ne transmettre aucun échange pendant la sélection. Expliquer dans le guide qu’au prochain envoi Ollama Cloud recevra aussi l’historique précédent, sauf après `/clear`. Le libellé « Ollama » indique le serveur contacté par Maki, pas une garantie d’inférence sur la machine.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests), avec actions simulées, état temporaire et aucune clé réelle.

- Compter les appels à l’ouverture du menu, au filtrage et à la reprise. Simuler deux catalogues avec un identifiant commun. Vérifier le libellé, la présélection, le couple mémorisé et la destination du prochain envoi dans les deux sens.
- Couvrir serveur local absent, clé Cloud absente, accès refusé, catalogue vide, modèle retiré, expiration du délai et résultat après `Échap`. Aucun basculement automatique ni génération à la sélection.
- Comparer le premier prompt Cloud après une conversation locale avec et sans `/clear`. Vérifier la préservation des parcours locaux et du mode texte.

## Acceptation fonctionnelle — Auteur de Maki

Ces contrôles de sélection ne nécessitent aucune génération Cloud.

- Sans serveur local et avec une clé autorisée, lancer `maki -provider ollama-cloud` en plein écran : le catalogue distant apparaît. Filtrer puis valider un modèle : l’éditeur affiche « Ollama Cloud » et son identifiant.
- Quitter sans question et relancer sans argument : le même couple est actif et `/model` surligne le modèle choisi.
- Relancer sans clé avec ce choix mémorisé : Maki revient au sélecteur de fournisseurs sans sélectionner Ollama à la place.
- Depuis une conversation locale non sensible, ouvrir `/provider` : « Ollama » et « Ollama Cloud » sont distincts. Choisir le Cloud puis annuler avant validation : le fournisseur actif et `/context` restent inchangés.
- Valider cette fois le passage au Cloud : `/context` contient encore les échanges précédents. Taper `/clear` avant tout envoi : le contexte est vide.
