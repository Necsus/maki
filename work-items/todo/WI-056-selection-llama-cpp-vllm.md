# WI-056 — Choisir et retrouver llama.cpp et vLLM dans les menus

## Objectif

Choisir explicitement le serveur local à utiliser et retrouver ce choix au lancement suivant, même si plusieurs serveurs exposent un modèle de même nom.

## Périmètre

Prérequis : WI-054 et WI-055 acceptés. Ajouter « llama.cpp » et « vLLM » au sélecteur initial, à `/provider`, à `/model` et au [choix mémorisé](../../GUIDE.md#choix-mémorisé).

En plein écran, `maki -provider llama-cpp` et `maki -provider vllm` ouvrent le catalogue demandé. Hors plein écran, `-model` reste obligatoire. Actualiser l’aide, le README et le [guide de sélection](../../GUIDE.md#changer-de-modèle-ou-de-fournisseur).

## Contraintes

- Respecter le comportement des [lignes locales](../../internal/ui/provider_menu.go) : `F1` propose la documentation du serveur, une coche indique un catalogue accessible et non vide. Une sonde ne doit ni générer du texte, ni ouvrir de navigateur, ni contacter une destination distante.
- Limiter chaque sonde à l’adresse du fournisseur et au délai local existant. Ne pas envoyer de clé lors des sondes de llama.cpp et vLLM à l’ouverture du menu. Si une authentification est requise, réserver la clé dédiée à la sélection explicite, à la reprise du couple mémorisé et à la session correspondante.
- Filtrer sans requête supplémentaire. Présélectionner le modèle sur le couple exact fournisseur et identifiant. Ne mémoriser que `provider` et `model`, sans adresse ni clé. `-model` seul continue d’utiliser Ollama.
- Respecter les [règles de reprise](../../GUIDE.md#lancement) : serveur absent, retour aux fournisseurs ; modèle seul absent, retour au catalogue du même serveur. Aucun autre serveur n’est choisi automatiquement. Une annulation ou un résultat tardif conserve le choix précédent.
- Changer de serveur conserve l’historique et les compteurs, mais invalide l’estimation liée à l’ancien modèle. Aucun échange ne part avant la prochaine question. Ne pas changer le fonctionnement des accès distants.

## Validation technique — Agent

Exécuter `go test ./...` selon le [README](../../README.md#tests) avec actions simulées et état temporaire, sans ouvrir de port ni utiliser de clé réelle.

- Simuler les quatre catalogues locaux, dont deux avec un identifiant commun. Contrôler les destinations, les en-têtes des sondes, les coches, `F1`, l’annulation et les réponses tardives. Vérifier l’absence de sonde distante et de génération.
- Vérifier le filtrage, la navigation dans une fenêtre courte, la sélection mémorisée et sa reprise. Couvrir serveur inaccessible, accès protégé, catalogue vide et modèle retiré.
- Passer d’oMLX à vLLM puis à llama.cpp. Comparer les envois avec et sans `/clear` et vérifier la disparition de l’ancienne estimation. Conserver les parcours existants en mode texte.

## Acceptation fonctionnelle — Auteur de Maki

Utiliser des serveurs déjà disponibles, éventuellement lors de sessions distinctes. Les contrôles de sélection ne nécessitent aucune génération.

- Ouvrir `/provider` : Ollama, oMLX, llama.cpp et vLLM sont distincts. Sur chacune des deux nouvelles lignes, `F1` propose l’aide du bon serveur.
- Lancer `maki -provider llama-cpp`, filtrer et valider un modèle : le fournisseur et le modèle choisis apparaissent. Relancer sans argument : le même couple est restauré et `/model` le surligne.
- Refaire la sélection avec `maki -provider vllm` : la relance conserve vLLM, même si un autre serveur expose le même identifiant.
- Depuis une conversation non sensible, annuler un changement de serveur : le choix actif et `/context` restent inchangés. Valider ensuite le changement : les échanges restent visibles jusqu’à `/clear`.
- Relancer avec le serveur mémorisé indisponible : Maki revient au sélecteur sans valider un autre serveur.
